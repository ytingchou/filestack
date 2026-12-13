package main

// v0.3 工作脈絡版 backend helpers: bounded log reading for Log 透鏡 and
// guarded text-file writing for shutdown backups / redacted log copies.
// Cross-platform (pure Go + os) so it is unit-testable on Linux.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	logPreviewCap  = 5 << 20  // 5 MiB analysis cap for Log 透鏡
	writeTextCap   = 16 << 20 // 16 MiB cap for backup / redacted copies
)

// readLogPreview returns up to 5 MiB of log text with truncation marked.
// Binary content is reported, never dumped.
func readLogPreview(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	defer f.Close()
	info, _ := f.Stat()
	var total int64
	if info != nil {
		total = info.Size()
		if info.IsDir() {
			return errJSON("這是資料夾，不是 log 檔案：%s", path)
		}
	}
	buf := make([]byte, logPreviewCap+1)
	n, _ := io.ReadFull(f, buf)
	buf = buf[:n]
	truncated := total > logPreviewCap || n > logPreviewCap
	if len(buf) > logPreviewCap {
		buf = buf[:logPreviewCap]
	}
	probe := buf
	if len(probe) > 8192 {
		probe = probe[:8192]
	}
	for _, c := range probe {
		if c == 0 {
			return okJSON(map[string]interface{}{
				"ok": true, "binary": true, "size": total,
				"truncated": truncated, "cap": logPreviewCap})
		}
	}
	s := strings.TrimPrefix(string(buf), "\ufeff")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	return okJSON(map[string]interface{}{
		"ok": true, "binary": false, "content": s,
		"truncated": truncated, "size": total, "cap": logPreviewCap})
}

// writeTextFileOp writes content atomically (tmp + fsync + rename) to a
// user-chosen path. It refuses to overwrite the encrypted vault or the
// live state file, and caps content size. The UI confirms overwrites.
func writeTextFileOp(path, content string) string {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if path == "" {
		return errJSON("請輸入目的地路徑")
	}
	if len(content) > writeTextCap {
		return errJSON("內容太大（上限 16 MB）")
	}
	base := strings.ToLower(filepath.Base(path))
	if base == "vault.fsvault" || base == "state.json" ||
		strings.HasSuffix(base, ".fsvault") {
		return errJSON("拒絕覆寫保險箱或狀態檔：%s", path)
	}
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return errJSON("目的地資料夾不存在：%s", dir)
	}
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return errJSON("目的地是資料夾，不是檔案：%s", path)
	}
	tmp := path + ".filestack-tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return errJSON("%s", friendlyErr(err, path))
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return errJSON("%s", friendlyErr(err, path))
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return errJSON("%s", friendlyErr(err, path))
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return errJSON("%s", friendlyErr(err, path))
	}
	return okJSON(map[string]interface{}{"ok": true, "path": path})
}
