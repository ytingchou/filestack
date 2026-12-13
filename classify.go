package main

// Backend support for the v0.2 classification system （桌面健檢 / 分類收件匣 /
// D槽倉庫）. Cross-platform pure Go so it is unit-testable on Linux; the
// Recycle Bin step itself stays in win32.go. Nothing here moves or deletes
// files except movePlanOp, which only runs after the UI shows a preview
// plan and the user confirms it.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const hashCap = 200 << 20 // 200 MiB: never hash huge files for duplicates

// hashFileOp returns the SHA256 of a file (duplicate verification only).
func hashFileOp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	if info.IsDir() {
		return errJSON("這是資料夾，無法計算雜湊：%s", path)
	}
	if info.Size() > hashCap {
		return okJSON(map[string]interface{}{
			"ok": true, "tooBig": true, "size": info.Size(),
		})
	}
	f, err := os.Open(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	return okJSON(map[string]interface{}{
		"ok": true, "tooBig": false, "size": info.Size(),
		"sha256": hex.EncodeToString(h.Sum(nil)),
	})
}

type scanRoot struct {
	Path  string `json:"path"`
	Depth int    `json:"depth"` // 1 = children only, 2 = + grandchildren, ...
	Label string `json:"label"`
}

type scanRequest struct {
	Roots []scanRoot `json:"roots"`
	Cap   int        `json:"cap"`
}

type scanEntry struct {
	dirEntry
	Root  string `json:"root"`  // label of the root it was found under
	Depth int    `json:"depth"` // 1 = direct child of root
}

// scanOp walks each root to a bounded depth and returns flat metadata.
// Bounded by request cap (default 5000, max 20000) so a huge D: drive can
// never hang the UI. Unreadable folders are skipped, not fatal.
func scanOp(reqJSON string) string {
	var req scanRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	capN := req.Cap
	if capN <= 0 {
		capN = 5000
	}
	if capN > 20000 {
		capN = 20000
	}
	home, _ := os.UserHomeDir()
	out := []scanEntry{}
	truncated := false
	for _, root := range req.Roots {
		if len(out) >= capN {
			truncated = true
			break
		}
		rootPath := normalizePath(root.Path, home)
		depth := root.Depth
		if depth < 1 {
			depth = 1
		}
		if depth > 5 {
			depth = 5
		}
		label := root.Label
		if label == "" {
			label = rootPath
		}
		var walk func(dir string, d int)
		walk = func(dir string, d int) {
			if d > depth || len(out) >= capN {
				if len(out) >= capN {
					truncated = true
				}
				return
			}
			ents, err := os.ReadDir(dir)
			if err != nil {
				return
			}
			for _, e := range ents {
				if len(out) >= capN {
					truncated = true
					return
				}
				full := filepath.Join(dir, e.Name())
				fi, ierr := e.Info()
				var size, mtime int64
				isDir := e.IsDir()
				if ierr == nil {
					size = fi.Size()
					mtime = fi.ModTime().UnixMilli()
					isDir = fi.IsDir()
				}
				if isDir {
					size = -1
				}
				ext := ""
				if !isDir {
					ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(e.Name()), "."))
				}
				out = append(out, scanEntry{
					dirEntry: dirEntry{
						Name: e.Name(), Path: full, IsDir: isDir, Size: size,
						Mtime: mtime, Ext: ext, Hidden: isHidden(full, e.Name()),
					},
					Root: label, Depth: d,
				})
				if isDir && d < depth {
					walk(full, d+1)
				}
			}
		}
		walk(rootPath, 1)
	}
	return okJSON(map[string]interface{}{
		"ok": true, "entries": out, "truncated": truncated,
	})
}

type createTreeRequest struct {
	Root    string   `json:"root"`
	Folders []string `json:"folders"` // relative folder names under root
	Readme  string   `json:"readme"`  // optional README.txt content
}

// createTreeOp creates the warehouse folder structure. Called only after
// the UI shows the exact folder list and the user confirms. Existing
// folders and an existing README.txt are left untouched.
func createTreeOp(reqJSON string) string {
	var req createTreeRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	home, _ := os.UserHomeDir()
	root := normalizePath(strings.TrimSpace(req.Root), home)
	if root == "" || root == thisPCPath {
		return errJSON("倉庫根目錄不能是空的")
	}
	created := []string{}
	for _, rel := range req.Folders {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		// Folders must stay inside the root: no absolute paths, no "..".
		clean := filepath.Clean(rel)
		if filepath.IsAbs(clean) || clean == ".." ||
			strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return errJSON("不合法的資料夾名稱：%s", rel)
		}
		full := filepath.Join(root, clean)
		if _, err := os.Stat(full); err == nil {
			continue
		}
		if err := os.MkdirAll(full, 0o755); err != nil {
			return errJSON("%s", friendlyErr(err, full))
		}
		created = append(created, full)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return errJSON("%s", friendlyErr(err, root))
	}
	readmePath := ""
	if strings.TrimSpace(req.Readme) != "" {
		readmePath = filepath.Join(root, "README.txt")
		if _, err := os.Stat(readmePath); os.IsNotExist(err) {
			_ = os.WriteFile(readmePath, []byte(req.Readme), 0o644)
		}
	}
	return okJSON(map[string]interface{}{
		"ok": true, "root": root, "created": created, "readme": readmePath,
	})
}

type movePlanItem struct {
	Src       string `json:"src"`
	DestDir   string `json:"destDir"`
	FinalName string `json:"finalName"` // optional rename-on-move
}

type movePlanRequest struct {
	Items    []movePlanItem `json:"items"`
	Conflict string         `json:"conflict"` // skip | overwrite | rename
}

// movePlanOp executes a confirmed triage/undo plan: creates destination
// folders as needed, moves each item (optionally renaming), and reports
// the exact source -> destination pairs so the UI can journal them for
// one-click undo. Conflict mode is chosen by the user in the preview.
func movePlanOp(reqJSON string) string {
	var req movePlanRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	if req.Conflict == "" {
		req.Conflict = "rename"
	}
	type donePair struct {
		Src string `json:"src"`
		Dst string `json:"dst"`
	}
	done := []donePair{}
	skipped := []string{}
	errs := []string{}
	for _, it := range req.Items {
		src := filepath.Clean(it.Src)
		name := strings.TrimSpace(it.FinalName)
		if name == "" {
			name = filepath.Base(src)
		}
		if err := validateName(name); err != nil {
			errs = append(errs, filepath.Base(src)+"："+err.Error())
			continue
		}
		if _, err := os.Stat(src); err != nil {
			errs = append(errs, filepath.Base(src)+"：來源不存在（可能已被移動）")
			continue
		}
		if err := os.MkdirAll(it.DestDir, 0o755); err != nil {
			errs = append(errs, filepath.Base(src)+"："+friendlyErr(err, it.DestDir))
			continue
		}
		dst := filepath.Join(it.DestDir, name)
		if strings.EqualFold(src, dst) {
			skipped = append(skipped, name+"（已在目的地）")
			continue
		}
		if isSubPath(dst, src) {
			errs = append(errs, name+"：不能把資料夾移動到它自己裡面")
			continue
		}
		overwrite := false
		if _, err := os.Stat(dst); err == nil {
			switch req.Conflict {
			case "skip":
				skipped = append(skipped, name)
				continue
			case "rename":
				dst = filepath.Join(it.DestDir, uniqueName(it.DestDir, name))
			case "overwrite":
				overwrite = true
			default:
				errs = append(errs, fmt.Sprintf("%s：未知衝突模式", name))
				continue
			}
		}
		if err := moveOne(src, dst, overwrite); err != nil {
			errs = append(errs, name+"："+err.Error())
		} else {
			done = append(done, donePair{Src: src, Dst: dst})
		}
	}
	return okJSON(map[string]interface{}{
		"ok": len(errs) == 0, "done": done, "skipped": skipped, "errors": errs,
	})
}
