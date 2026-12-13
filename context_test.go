package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decodeOp(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return m
}

func TestWriteTextFileOp(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "檔棧備份-20261213.json")
	res := decodeOp(t, writeTextFileOp(dst, `{"ok":true}`))
	if res["ok"] != true {
		t.Fatalf("write failed: %v", res)
	}
	b, err := os.ReadFile(dst)
	if err != nil || string(b) != `{"ok":true}` {
		t.Fatalf("content mismatch: %q %v", b, err)
	}
	// Overwrite (UI confirms first) replaces atomically, no tmp left behind.
	res = decodeOp(t, writeTextFileOp(dst, "second"))
	if res["ok"] != true {
		t.Fatalf("overwrite failed: %v", res)
	}
	if _, err := os.Stat(dst + ".filestack-tmp"); !os.IsNotExist(err) {
		t.Fatal("tmp file left behind")
	}
	// Refuses vault / state targets and missing folders.
	for _, p := range []string{
		filepath.Join(dir, "vault.fsvault"),
		filepath.Join(dir, "state.json"),
		filepath.Join(dir, "backup.fsvault"),
		filepath.Join(dir, "nope", "x.txt"),
		"",
	} {
		if decodeOp(t, writeTextFileOp(p, "x"))["ok"] == true {
			t.Fatalf("should refuse %q", p)
		}
	}
}

func TestReadLogPreview(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "app.log")
	content := "2026-12-13 10:00:00 INFO start\n2026-12-13 10:01:00 ERROR boom\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	res := decodeOp(t, readLogPreview(p))
	if res["ok"] != true || res["binary"] != false ||
		!strings.Contains(res["content"].(string), "ERROR boom") {
		t.Fatalf("unexpected log read: %v", res)
	}
	if res["truncated"] != false {
		t.Fatal("small log must not be truncated")
	}
	// Binary detection.
	bp := filepath.Join(dir, "bin.log")
	_ = os.WriteFile(bp, []byte{'a', 0, 'b'}, 0o644)
	if decodeOp(t, readLogPreview(bp))["binary"] != true {
		t.Fatal("binary log not detected")
	}
	// Missing file is an error, directory is an error.
	if decodeOp(t, readLogPreview(filepath.Join(dir, "nope.log")))["ok"] == true {
		t.Fatal("missing log should error")
	}
	if decodeOp(t, readLogPreview(dir))["ok"] == true {
		t.Fatal("directory should error")
	}
}
