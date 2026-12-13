package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashAndScan(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0o644)
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "b.log"), []byte("log!"), 0o644)

	var res map[string]interface{}
	json.Unmarshal([]byte(hashFileOp(filepath.Join(dir, "a.txt"))), &res)
	// SHA256("hello")
	if res["sha256"] !=
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("hash = %v", res)
	}
	json.Unmarshal([]byte(hashFileOp(dir)), &res)
	if res["ok"] == true {
		t.Errorf("hashing a folder must fail")
	}

	req, _ := json.Marshal(scanRequest{
		Roots: []scanRoot{{Path: dir, Depth: 2, Label: "desktop"}}, Cap: 100})
	var scan struct {
		OK        bool        `json:"ok"`
		Entries   []scanEntry `json:"entries"`
		Truncated bool        `json:"truncated"`
	}
	json.Unmarshal([]byte(scanOp(string(req))), &scan)
	if !scan.OK || len(scan.Entries) != 3 {
		t.Fatalf("scan = %+v", scan)
	}
	depths := map[string]int{}
	for _, e := range scan.Entries {
		depths[e.Name] = e.Depth
		if e.Root != "desktop" {
			t.Errorf("root label lost: %+v", e)
		}
	}
	if depths["a.txt"] != 1 || depths["b.log"] != 2 {
		t.Errorf("depths = %v", depths)
	}
	// Cap is honored.
	req, _ = json.Marshal(scanRequest{
		Roots: []scanRoot{{Path: dir, Depth: 2, Label: "x"}}, Cap: 1})
	json.Unmarshal([]byte(scanOp(string(req))), &scan)
	if len(scan.Entries) != 1 || !scan.Truncated {
		t.Errorf("cap not honored: %+v", scan)
	}
}

func TestCreateTreeAndMovePlan(t *testing.T) {
	root := filepath.Join(t.TempDir(), "FileStack倉庫")
	req, _ := json.Marshal(createTreeRequest{
		Root:    root,
		Folders: []string{"01_專案", "02_會議記錄", "05_憑證保險箱"},
		Readme:  "倉庫說明",
	})
	var res map[string]interface{}
	json.Unmarshal([]byte(createTreeOp(string(req))), &res)
	if res["ok"] != true {
		t.Fatalf("createTree failed: %v", res)
	}
	for _, f := range []string{"01_專案", "02_會議記錄", "05_憑證保險箱"} {
		if st, err := os.Stat(filepath.Join(root, f)); err != nil || !st.IsDir() {
			t.Errorf("folder %s missing", f)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "README.txt")); string(b) != "倉庫說明" {
		t.Errorf("README = %q", b)
	}
	// Path traversal must be rejected.
	req, _ = json.Marshal(createTreeRequest{
		Root: root, Folders: []string{"../escape"}})
	json.Unmarshal([]byte(createTreeOp(string(req))), &res)
	if res["ok"] == true {
		t.Errorf("traversal folder must be rejected")
	}

	// Move plan: creates destination, renames, journals exact pairs.
	desktop := t.TempDir()
	src := filepath.Join(desktop, "會議.txt")
	os.WriteFile(src, []byte("notes"), 0o644)
	destDir := filepath.Join(root, "02_會議記錄", "2026", "2026-12")
	mreq, _ := json.Marshal(movePlanRequest{
		Conflict: "rename",
		Items: []movePlanItem{{Src: src, DestDir: destDir,
			FinalName: "2026-12-13_會議_週會.txt"}},
	})
	var mres struct {
		OK   bool `json:"ok"`
		Done []struct {
			Src string `json:"src"`
			Dst string `json:"dst"`
		} `json:"done"`
		Errors []string `json:"errors"`
	}
	json.Unmarshal([]byte(movePlanOp(string(mreq))), &mres)
	if !mres.OK || len(mres.Done) != 1 {
		t.Fatalf("movePlan = %+v", mres)
	}
	if _, err := os.Stat(mres.Done[0].Dst); err != nil {
		t.Errorf("moved file missing at %s", mres.Done[0].Dst)
	}
	if !strings.HasSuffix(mres.Done[0].Dst, "2026-12-13_會議_週會.txt") {
		t.Errorf("rename-on-move not applied: %s", mres.Done[0].Dst)
	}
	// Undo shape: move back to original parent/name.
	ureq, _ := json.Marshal(movePlanRequest{
		Conflict: "rename",
		Items: []movePlanItem{{Src: mres.Done[0].Dst,
			DestDir: desktop, FinalName: "會議.txt"}},
	})
	json.Unmarshal([]byte(movePlanOp(string(ureq))), &mres)
	if !mres.OK {
		t.Fatalf("undo move failed: %+v", mres)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("undo did not restore %s", src)
	}
	// Conflict rename keeps both.
	os.WriteFile(filepath.Join(desktop, "dup.txt"), []byte("new"), 0o644)
	os.MkdirAll(destDir, 0o755)
	os.WriteFile(filepath.Join(destDir, "dup.txt"), []byte("old"), 0o644)
	creq, _ := json.Marshal(movePlanRequest{
		Conflict: "rename",
		Items: []movePlanItem{{Src: filepath.Join(desktop, "dup.txt"),
			DestDir: destDir}},
	})
	json.Unmarshal([]byte(movePlanOp(string(creq))), &mres)
	if b, _ := os.ReadFile(filepath.Join(destDir, "dup.txt")); string(b) != "old" {
		t.Errorf("existing destination overwritten in rename mode")
	}
	if b, _ := os.ReadFile(filepath.Join(destDir, "dup (2).txt")); string(b) != "new" {
		t.Errorf("renamed move content = %q", b)
	}
}
