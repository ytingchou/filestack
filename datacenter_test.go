package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func parseOp(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("op result not JSON: %v (%s)", err, s)
	}
	return m
}

func TestVaultBlobRoundTrip(t *testing.T) {
	dataDir = t.TempDir()
	// No vault yet: exists=false, no error.
	r := parseOp(t, vaultBlobOp())
	if r["ok"] != true || r["exists"] != false {
		t.Fatalf("empty vault blob: %v", r)
	}
	// Create a vault with a secret, export blob, ensure no plaintext leaks.
	secret := `{"entries":[{"title":"範例","password":"hunter2-secret"}]}`
	if r := parseOp(t, vaultSaveOp("master-pass-123", secret)); r["ok"] != true {
		t.Fatalf("save vault: %v", r)
	}
	r = parseOp(t, vaultBlobOp())
	if r["exists"] != true {
		t.Fatalf("blob should exist: %v", r)
	}
	b64, _ := r["base64"].(string)
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("blob not base64: %v", err)
	}
	if strings.Contains(string(raw), "hunter2-secret") ||
		strings.Contains(b64, "hunter2") {
		t.Fatal("vault blob leaks plaintext")
	}
	// Wrong password: refused, current vault untouched.
	before, _ := os.ReadFile(vaultPath())
	r = parseOp(t, vaultImportBlobOp(b64, "wrong-password"))
	if r["ok"] == true {
		t.Fatalf("wrong password must be refused: %v", r)
	}
	after, _ := os.ReadFile(vaultPath())
	if string(before) != string(after) {
		t.Fatal("vault changed after refused import")
	}
	// Garbage base64 / oversized refused.
	if r := parseOp(t, vaultImportBlobOp("!!!not-base64!!!", "x")); r["ok"] == true {
		t.Fatal("garbage blob must be refused")
	}
	// Correct password imports and returns plaintext to UI memory only.
	r = parseOp(t, vaultImportBlobOp(b64, "master-pass-123"))
	if r["ok"] != true || !strings.Contains(r["content"].(string), "hunter2-secret") {
		t.Fatalf("blob import: %v", r)
	}
	if _, err := os.Stat(vaultPath() + ".pre-import"); err != nil {
		t.Fatal("pre-import copy should be kept")
	}
}

func TestBackupRotate(t *testing.T) {
	dir := t.TempDir()
	// Seed old backups (incl. legacy shutdown naming) + unrelated file.
	for _, name := range []string{
		"檔棧備份-20261201-090000.json",
		"檔棧備份-20261202-090000.filestack.json",
		"檔棧備份-20261203-090000.filestack.json",
		"不要刪我.txt",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := json.Marshal(backupRotateRequest{
		Dir: dir, Content: `{"app":"FileStack"}`, Keep: 2})
	r := parseOp(t, backupRotateOp(string(req)))
	if r["ok"] != true || r["skipped"] == true {
		t.Fatalf("rotate: %v", r)
	}
	files := listBackupFiles(dir)
	if len(files) != 2 {
		t.Fatalf("keep=2 should leave 2 backups, got %v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "不要刪我.txt")); err != nil {
		t.Fatal("unrelated file must not be pruned")
	}
	// SkipIfToday: a backup written today already exists -> no-op.
	req, _ = json.Marshal(backupRotateRequest{
		Dir: dir, Content: `{}`, Keep: 10, SkipIfToday: true})
	r = parseOp(t, backupRotateOp(string(req)))
	if r["skipped"] != true {
		t.Fatalf("skipIfToday should skip: %v", r)
	}
	if got := listBackupFiles(dir); len(got) != 2 {
		t.Fatalf("skip must not write: %v", got)
	}
	// Naming + family detection.
	name := backupFileName(time.Date(2026, 12, 13, 18, 30, 5, 0, time.Local))
	if name != "檔棧備份-20261213-183005.filestack.json" {
		t.Fatalf("backup name: %s", name)
	}
	if !isBackupFileName("檔棧備份-20261213-1830.json") ||
		isBackupFileName("其他.json") {
		t.Fatal("backup family detection wrong")
	}
	// Empty dir refused.
	req, _ = json.Marshal(backupRotateRequest{Dir: "", Content: "{}"})
	if r := parseOp(t, backupRotateOp(string(req))); r["ok"] == true {
		t.Fatal("empty backup dir must be refused")
	}
}

func TestExportFileFilestackSuffix(t *testing.T) {
	dataDir = t.TempDir()
	p, err := exportFile("datacenter", "{}", "檔棧-完整備份.filestack")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, ".filestack.json") {
		t.Fatalf("unified export should end .filestack.json: %s", p)
	}
}
