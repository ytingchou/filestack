package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	good := []string{"報告.md", "my folder", "a-b_c (2).txt", "檔棧"}
	for _, n := range good {
		if err := validateName(n); err != nil {
			t.Errorf("validateName(%q) unexpected error: %v", n, err)
		}
	}
	bad := []string{"", "  ", "a/b", `a\b`, "a:b", "a*b", "CON", "con.txt", "name.", "name "}
	for _, n := range bad {
		if err := validateName(n); err == nil {
			t.Errorf("validateName(%q) expected error", n)
		}
	}
}

func TestParentPath(t *testing.T) {
	cases := map[string]string{
		`C:\Users\yuting\Documents`: `C:\Users\yuting`,
		`C:\Users`:                  `C:\`,
		`C:\`:                       thisPCPath,
		`C:`:                        thisPCPath,
		thisPCPath:                  "",
		`/home/yuting/docs`:         `/home/yuting`,
	}
	for in, want := range cases {
		if got := parentPath(in); got != want {
			t.Errorf("parentPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUniqueNameAndCopyMove(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	os.MkdirAll(dst, 0o755)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(src, "sub", "b.md"), []byte("# hi"), 0o644)
	os.WriteFile(filepath.Join(dst, "a.txt"), []byte("old"), 0o644)

	if got := uniqueName(dst, "a.txt"); got != "a (2).txt" {
		t.Errorf("uniqueName = %q, want a (2).txt", got)
	}

	// Copy with rename conflict.
	req, _ := json.Marshal(copyMoveRequest{
		Sources: []string{filepath.Join(src, "a.txt"), filepath.Join(src, "sub")},
		DestDir: dst, Mode: "copy", Conflict: "rename",
	})
	var res map[string]interface{}
	json.Unmarshal([]byte(copyMoveOp(string(req))), &res)
	if res["ok"] != true {
		t.Fatalf("copy failed: %v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a (2).txt")); string(b) != "hello" {
		t.Errorf("renamed copy content = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "sub", "b.md")); string(b) != "# hi" {
		t.Errorf("recursive copy content = %q", b)
	}
	// Original untouched.
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "old" {
		t.Errorf("existing file overwritten in rename mode: %q", b)
	}

	// Skip conflict.
	req, _ = json.Marshal(copyMoveRequest{
		Sources: []string{filepath.Join(src, "a.txt")},
		DestDir: dst, Mode: "copy", Conflict: "skip",
	})
	json.Unmarshal([]byte(copyMoveOp(string(req))), &res)
	if skipped := res["skipped"].([]interface{}); len(skipped) != 1 {
		t.Errorf("expected 1 skipped, got %v", res)
	}

	// Move.
	moved := filepath.Join(src, "a.txt")
	req, _ = json.Marshal(copyMoveRequest{
		Sources: []string{moved}, DestDir: dst, Mode: "move", Conflict: "overwrite",
	})
	json.Unmarshal([]byte(copyMoveOp(string(req))), &res)
	if res["ok"] != true {
		t.Fatalf("move failed: %v", res)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Errorf("source still exists after move")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "hello" {
		t.Errorf("overwrite move content = %q", b)
	}

	// Refuse copy folder into itself.
	req, _ = json.Marshal(copyMoveRequest{
		Sources: []string{src}, DestDir: filepath.Join(src, "sub"),
		Mode: "copy", Conflict: "rename",
	})
	json.Unmarshal([]byte(copyMoveOp(string(req))), &res)
	if res["ok"] == true {
		t.Errorf("copy into itself should fail: %v", res)
	}
}

func TestStateRoundTripAndBak(t *testing.T) {
	dataDir = t.TempDir()
	if s, _ := loadState(); s != "" {
		t.Errorf("first run should be empty, got %q", s)
	}
	if _, err := saveState(`{"v":1}`); err != nil {
		t.Fatal(err)
	}
	if _, err := saveState(`{"v":2}`); err != nil {
		t.Fatal(err)
	}
	if s, _ := loadState(); s != `{"v":2}` {
		t.Errorf("loadState = %q", s)
	}
	// Simulate corruption of main file: .bak holds previous version.
	os.Remove(statePath())
	if s, _ := loadState(); s != `{"v":1}` {
		t.Errorf("bak fallback = %q, want {\"v\":1}", s)
	}
}

func TestExportAndImport(t *testing.T) {
	dataDir = t.TempDir()
	p, err := exportFile("bookmarks", `{"kind":"bookmarks"}`, "檔棧-書籤")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, ".json") {
		t.Errorf("export path %q", p)
	}
	content, err := readImportFile(p)
	if err != nil || content != `{"kind":"bookmarks"}` {
		t.Errorf("readImportFile = %q, %v", content, err)
	}
	if list := listExports(); len(list) != 1 {
		t.Errorf("listExports len = %d", len(list))
	}
}

func TestListDirAndPreview(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Title\n"), 0o644)
	os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)

	var res listResult
	json.Unmarshal([]byte(listDir(dir, false)), &res)
	if !res.OK || len(res.Entries) != 2 {
		t.Errorf("listDir hidden filtered: %+v", res)
	}
	json.Unmarshal([]byte(listDir(dir, true)), &res)
	if len(res.Entries) != 3 {
		t.Errorf("listDir show hidden: %+v", res)
	}
	json.Unmarshal([]byte(listDir(filepath.Join(dir, "nope"), false)), &res)
	if res.OK || res.Error == "" {
		t.Errorf("missing folder should error gracefully: %+v", res)
	}

	var prev map[string]interface{}
	json.Unmarshal([]byte(readTextPreview(filepath.Join(dir, "note.md"))), &prev)
	if prev["content"] != "# Title\n" || prev["binary"] != false {
		t.Errorf("preview: %v", prev)
	}
}
