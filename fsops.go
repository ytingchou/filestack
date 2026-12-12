package main

// Cross-platform filesystem operations (pure Go + os). Windows-only pieces
// (Recycle Bin, ShellExecute, drives, hidden attribute) live in win32.go /
// hidden_windows.go so this logic is unit-testable on Linux.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	textPreviewCap  = 512 << 10 // 512 KiB
	imagePreviewCap = 8 << 20   // 8 MiB
	thisPCPath      = "::pc"    // virtual "本機" location
)

type dirEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	IsDir  bool   `json:"isDir"`
	Size   int64  `json:"size"`
	Mtime  int64  `json:"mtime"`
	Ext    string `json:"ext"`
	Hidden bool   `json:"hidden"`
	// Drive-only extras (This PC view)
	Label string `json:"label,omitempty"`
	Free  int64  `json:"free,omitempty"`
	Total int64  `json:"total,omitempty"`
}

type listResult struct {
	OK      bool       `json:"ok"`
	Path    string     `json:"path"`
	Parent  string     `json:"parent"`
	Entries []dirEntry `json:"entries"`
	Error   string     `json:"error,omitempty"`
}

func okJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func errJSON(format string, args ...interface{}) string {
	return okJSON(map[string]interface{}{"ok": false, "error": fmt.Sprintf(format, args...)})
}

// parentPath returns the parent of a Windows-style or POSIX path; "" at root.
func parentPath(p string) string {
	if p == thisPCPath || p == "" {
		return ""
	}
	p = strings.TrimRight(p, `\/`)
	// Drive root "C:" or "C:\" -> This PC
	if len(p) == 2 && p[1] == ':' {
		return thisPCPath
	}
	i := strings.LastIndexAny(p, `\/`)
	if i < 0 {
		return ""
	}
	parent := p[:i]
	if len(parent) == 2 && parent[1] == ':' {
		return parent + `\`
	}
	if parent == "" {
		return `\`
	}
	return parent
}

// normalizePath cleans user-typed paths: trims quotes, expands ~ and %VAR%.
func normalizePath(p string, home string) string {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, `~\`) || strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	p = os.ExpandEnv(p)
	return p
}

func listDir(path string, showHidden bool) string {
	if path == thisPCPath {
		return okJSON(listResult{OK: true, Path: thisPCPath, Parent: "", Entries: drivesList()})
	}
	home, _ := os.UserHomeDir()
	path = normalizePath(path, home)
	info, err := os.Stat(path)
	if err != nil {
		return okJSON(listResult{OK: false, Path: path, Parent: parentPath(path),
			Entries: []dirEntry{}, Error: friendlyErr(err, path)})
	}
	if !info.IsDir() {
		return okJSON(listResult{OK: false, Path: path, Parent: parentPath(path),
			Entries: []dirEntry{}, Error: "這不是資料夾：" + path})
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return okJSON(listResult{OK: false, Path: path, Parent: parentPath(path),
			Entries: []dirEntry{}, Error: friendlyErr(err, path)})
	}
	out := make([]dirEntry, 0, len(ents))
	for _, e := range ents {
		full := filepath.Join(path, e.Name())
		hidden := isHidden(full, e.Name())
		if hidden && !showHidden {
			continue
		}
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
		out = append(out, dirEntry{
			Name: e.Name(), Path: full, IsDir: isDir, Size: size,
			Mtime: mtime, Ext: ext, Hidden: hidden,
		})
	}
	return okJSON(listResult{OK: true, Path: path, Parent: parentPath(path), Entries: out})
}

func friendlyErr(err error, path string) string {
	if os.IsNotExist(err) {
		return "找不到這個位置（可能已被移動或刪除）：" + path
	}
	if os.IsPermission(err) {
		return "沒有權限存取：" + path
	}
	return err.Error()
}

func statPath(path string) string {
	home, _ := os.UserHomeDir()
	path = normalizePath(path, home)
	if path == thisPCPath {
		return okJSON(map[string]interface{}{"ok": true, "exists": true, "isDir": true, "path": path})
	}
	info, err := os.Stat(path)
	if err != nil {
		return okJSON(map[string]interface{}{"ok": true, "exists": false, "isDir": false, "path": path})
	}
	return okJSON(map[string]interface{}{
		"ok": true, "exists": true, "isDir": info.IsDir(), "path": path,
		"size": info.Size(), "mtime": info.ModTime().UnixMilli(),
	})
}

// readTextPreview returns up to 512 KiB of UTF-8 text; binary files are
// reported instead of dumped.
func readTextPreview(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	defer f.Close()
	info, _ := f.Stat()
	var total int64
	if info != nil {
		total = info.Size()
	}
	buf := make([]byte, textPreviewCap+1)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	truncated := total > textPreviewCap || n > textPreviewCap
	if len(buf) > textPreviewCap {
		buf = buf[:textPreviewCap]
	}
	// Binary detection: NUL byte in the first 8 KiB.
	probe := buf
	if len(probe) > 8192 {
		probe = probe[:8192]
	}
	for _, c := range probe {
		if c == 0 {
			return okJSON(map[string]interface{}{"ok": true, "binary": true, "size": total})
		}
	}
	s := string(buf)
	s = strings.TrimPrefix(s, "\ufeff") // BOM
	if !utf8.ValidString(s) {
		// Likely Big5/GBK legacy text: keep printable ASCII, mark the rest.
		s = strings.ToValidUTF8(s, "�")
	}
	return okJSON(map[string]interface{}{
		"ok": true, "binary": false, "content": s,
		"truncated": truncated, "size": total,
	})
}

func readImagePreview(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	if info.Size() > imagePreviewCap {
		return okJSON(map[string]interface{}{
			"ok": true, "tooBig": true, "size": info.Size(),
		})
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	ext := strings.ToLower(filepath.Ext(path))
	mt := mime.TypeByExtension(ext)
	if mt == "" {
		switch ext {
		case ".jpg", ".jpeg":
			mt = "image/jpeg"
		case ".png":
			mt = "image/png"
		case ".gif":
			mt = "image/gif"
		case ".webp":
			mt = "image/webp"
		case ".bmp":
			mt = "image/bmp"
		case ".svg":
			mt = "image/svg+xml"
		case ".ico":
			mt = "image/x-icon"
		default:
			mt = "application/octet-stream"
		}
	}
	return okJSON(map[string]interface{}{
		"ok": true, "tooBig": false, "size": info.Size(), "mime": mt,
		"base64": base64.StdEncoding.EncodeToString(b),
	})
}

// validateName checks a Windows file/folder name.
func validateName(name string) error {
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return fmt.Errorf("名稱不能以句點或空格結尾")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("名稱不能是空的")
	}
	if len(name) > 255 {
		return fmt.Errorf("名稱太長（上限 255 字元）")
	}
	if strings.ContainsAny(name, `<>:"/\|?*`) {
		return fmt.Errorf(`名稱不能包含 < > : " / \ | ? *`)
	}
	for _, r := range name {
		if r < 32 {
			return fmt.Errorf("名稱不能包含控制字元")
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return fmt.Errorf("名稱不能以句點或空格結尾")
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return fmt.Errorf("%s 是 Windows 保留名稱，不能使用", base)
	}
	return nil
}

func mkdirOp(parent, name string) string {
	if err := validateName(name); err != nil {
		return errJSON("%s", err)
	}
	full := filepath.Join(parent, strings.TrimSpace(name))
	if _, err := os.Stat(full); err == nil {
		return errJSON("已存在同名項目：%s", name)
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		return errJSON("%s", friendlyErr(err, full))
	}
	return okJSON(map[string]interface{}{"ok": true, "path": full})
}

func createFileOp(parent, name string) string {
	if err := validateName(name); err != nil {
		return errJSON("%s", err)
	}
	full := filepath.Join(parent, strings.TrimSpace(name))
	f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return errJSON("已存在同名檔案：%s", name)
		}
		return errJSON("%s", friendlyErr(err, full))
	}
	f.Close()
	return okJSON(map[string]interface{}{"ok": true, "path": full})
}

func renameOp(path, newName string) string {
	if err := validateName(newName); err != nil {
		return errJSON("%s", err)
	}
	newName = strings.TrimSpace(newName)
	dst := filepath.Join(filepath.Dir(path), newName)
	if strings.EqualFold(dst, path) && dst != path {
		// Case-only rename: go through a temp name (Windows is case-insensitive).
		tmp := dst + ".filestack-tmp"
		if err := os.Rename(path, tmp); err != nil {
			return errJSON("%s", friendlyErr(err, path))
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Rename(tmp, path)
			return errJSON("%s", friendlyErr(err, path))
		}
		return okJSON(map[string]interface{}{"ok": true, "path": dst})
	}
	if _, err := os.Stat(dst); err == nil {
		return errJSON("已存在同名項目：%s", newName)
	}
	if err := os.Rename(path, dst); err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	return okJSON(map[string]interface{}{"ok": true, "path": dst})
}

// uniqueName returns "name (2).ext", "name (3).ext"... that does not exist.
func uniqueName(dir, name string) string {
	if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 10000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(dir, cand)); os.IsNotExist(err) {
			return cand
		}
	}
	return name
}

type copyMoveRequest struct {
	Sources  []string `json:"sources"`
	DestDir  string   `json:"destDir"`
	Mode     string   `json:"mode"`     // "copy" | "move"
	Conflict string   `json:"conflict"` // "skip" | "overwrite" | "rename"
}

// copyMoveOp copies/moves files and folders (recursive). It never deletes
// the destination silently: conflict mode is chosen by the user in the UI.
// For move across volumes it copies fully, then removes the source.
func copyMoveOp(reqJSON string) string {
	var req copyMoveRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	if req.Mode != "copy" && req.Mode != "move" {
		return errJSON("未知模式：%s", req.Mode)
	}
	if req.Conflict == "" {
		req.Conflict = "rename"
	}
	destInfo, err := os.Stat(req.DestDir)
	if err != nil || !destInfo.IsDir() {
		return errJSON("目的地不是有效的資料夾：%s", req.DestDir)
	}
	done := []string{}
	skipped := []string{}
	errs := []string{}
	for _, src := range req.Sources {
		src = filepath.Clean(src)
		name := filepath.Base(src)
		dst := filepath.Join(req.DestDir, name)
		if strings.EqualFold(src, dst) {
			if req.Mode == "move" {
				skipped = append(skipped, name+"（已在目的地）")
				continue
			}
			// Copy onto itself = duplicate with auto-rename.
			dst = filepath.Join(req.DestDir, uniqueName(req.DestDir, name))
		}
		// Refuse copying a folder into itself.
		if isSubPath(dst, src) {
			errs = append(errs, name+"：不能把資料夾複製到它自己裡面")
			continue
		}
		if _, err := os.Stat(dst); err == nil {
			switch req.Conflict {
			case "skip":
				skipped = append(skipped, name)
				continue
			case "rename":
				dst = filepath.Join(req.DestDir, uniqueName(req.DestDir, name))
			case "overwrite":
				// handled inside copyTree / moveOne
			default:
				errs = append(errs, name+"：未知衝突模式")
				continue
			}
		}
		var opErr error
		if req.Mode == "move" {
			opErr = moveOne(src, dst, req.Conflict == "overwrite")
		} else {
			opErr = copyTree(src, dst, req.Conflict == "overwrite")
		}
		if opErr != nil {
			errs = append(errs, name+"："+opErr.Error())
		} else {
			done = append(done, dst)
		}
	}
	return okJSON(map[string]interface{}{
		"ok": len(errs) == 0, "done": done, "skipped": skipped, "errors": errs,
	})
}

func isSubPath(child, parent string) bool {
	child = strings.ToLower(filepath.Clean(child))
	parent = strings.ToLower(filepath.Clean(parent))
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}

func moveOne(src, dst string, overwrite bool) error {
	if overwrite {
		if _, err := os.Stat(dst); err == nil {
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
		}
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-volume (or locked): copy fully, then remove source.
	if err := copyTree(src, dst, overwrite); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string, overwrite bool) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyOneFile(src, dst, info)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if err := copyTree(s, d, overwrite); err != nil {
			return err
		}
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}

func copyOneFile(src, dst string, info os.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}
