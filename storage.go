package main

// Portable storage, same proven pattern as ReturnStack: state lives next to
// the exe in FileStackData\state.json, written atomically (tmp + fsync +
// rename, previous file kept as .bak) so a forced Windows Update reboot or
// sudden shutdown restores the exact previous work state.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var dataDir string
var exePath string

func resolveDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		exePath = exe
		candidate := filepath.Join(filepath.Dir(exe), "FileStackData")
		if probeWritable(candidate) {
			return candidate
		}
	}
	home, _ := os.UserHomeDir()
	fallback := filepath.Join(home, "Documents", "FileStackData")
	_ = os.MkdirAll(fallback, 0o755)
	return fallback
}

func probeWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return false
	}
	_, werr := f.WriteString("ok")
	cerr := f.Close()
	_ = os.Remove(probe)
	return werr == nil && cerr == nil
}

func statePath() string { return filepath.Join(dataDir, "state.json") }

// loadState returns the saved JSON, falling back to .bak. "" = first run.
func loadState() (string, error) {
	for _, p := range []string{statePath(), statePath() + ".bak"} {
		b, err := os.ReadFile(p)
		if err == nil && len(b) > 0 {
			return string(b), nil
		}
	}
	return "", nil
}

// saveState writes atomically; a reboot mid-write leaves old or new whole.
func saveState(content string) (string, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	tmp := statePath() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if _, err := os.Stat(statePath()); err == nil {
		_ = copyFileBytes(statePath(), statePath()+".bak")
	}
	if err := os.Rename(tmp, statePath()); err != nil {
		return "", err
	}
	return time.Now().Format("15:04:05"), nil
}

func copyFileBytes(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// sanitizeExportName keeps only safe filename characters.
func sanitizeExportName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r > 127:
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-. ")
	if out == "" {
		out = "export"
	}
	return out
}

// exportFile writes content into FileStackData\exports\<suggested>-<ts>.json
// and returns the full path.
func exportFile(kind, content, suggested string) (string, error) {
	dir := filepath.Join(dataDir, "exports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := sanitizeExportName(suggested)
	if base == "export" {
		base = "FileStack-" + sanitizeExportName(kind)
	}
	// Unified Data Center exports end in .filestack.json so they are
	// recognizable (and double-click-safe) next to legacy .json exports.
	ext := ".json"
	if strings.HasSuffix(base, ".filestack") {
		base = strings.TrimSuffix(base, ".filestack")
		ext = ".filestack.json"
	}
	name := fmt.Sprintf("%s-%s%s", base, time.Now().Format("20060102-150405"), ext)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

type exportEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
}

func listExports() []exportEntry {
	dir := filepath.Join(dataDir, "exports")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return []exportEntry{}
	}
	out := []exportEntry{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, exportEntry{
			Name: e.Name(), Path: filepath.Join(dir, e.Name()),
			Size: info.Size(), Mtime: info.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mtime > out[j].Mtime })
	return out
}

// readImportFile reads a user-specified JSON file (import by path), capped.
func readImportFile(path string) (string, error) {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("這是資料夾，不是檔案：%s", path)
	}
	if info.Size() > 16<<20 {
		return "", fmt.Errorf("檔案太大（上限 16 MB）")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
