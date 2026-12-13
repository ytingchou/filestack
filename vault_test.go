package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultEncryptDecryptRoundTrip(t *testing.T) {
	plain := `{"entries":[{"id":"x","title":"公司VPN","password":"s3cret!"}]}`
	env, err := encryptVault(plain, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if env.KDF != "PBKDF2-SHA256" || env.Iterations < 600000 ||
		env.Cipher != "AES-256-GCM" {
		t.Errorf("weak params: %+v", env)
	}
	// Ciphertext must not contain plaintext secrets.
	blob, _ := json.Marshal(env)
	if strings.Contains(string(blob), "s3cret") ||
		strings.Contains(string(blob), "公司VPN") {
		t.Errorf("plaintext leaked into envelope")
	}
	got, err := decryptVault(env, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Errorf("round-trip = %q", got)
	}
}

func TestVaultWrongPasswordRejected(t *testing.T) {
	env, err := encryptVault(`{"entries":[]}`, "right-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decryptVault(env, "wrong-password"); err == nil {
		t.Errorf("wrong password must be rejected")
	}
	if _, err := encryptVault("x", ""); err == nil {
		t.Errorf("empty master password must be rejected")
	}
}

func TestVaultTamperRejected(t *testing.T) {
	env, err := encryptVault(`{"entries":[{"password":"abc"}]}`, "pw123456")
	if err != nil {
		t.Fatal(err)
	}
	// Tamper with ciphertext.
	tampered := *env
	b := []byte(tampered.Ciphertext)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	tampered.Ciphertext = string(b)
	if _, err := decryptVault(&tampered, "pw123456"); err == nil {
		t.Errorf("tampered ciphertext must be rejected (GCM auth)")
	}
	// Tamper with verifier.
	tampered2 := *env
	v := []byte(tampered2.Verifier)
	if v[0] == 'A' {
		v[0] = 'B'
	} else {
		v[0] = 'A'
	}
	tampered2.Verifier = string(v)
	if _, err := decryptVault(&tampered2, "pw123456"); err == nil {
		t.Errorf("tampered verifier must be rejected")
	}
	// Downgrade iterations must be rejected.
	tampered3 := *env
	tampered3.Iterations = 1000
	if _, err := decryptVault(&tampered3, "pw123456"); err == nil {
		t.Errorf("iteration downgrade must be rejected")
	}
}

func TestVaultFileOpsAndSecureDelete(t *testing.T) {
	dataDir = t.TempDir()
	var res map[string]interface{}
	json.Unmarshal([]byte(vaultStatusOp()), &res)
	if res["exists"] != false {
		t.Errorf("vault should not exist yet: %v", res)
	}
	json.Unmarshal([]byte(vaultSaveOp("master-pw-1",
		`{"entries":[{"id":"a","title":"t"}]}`)), &res)
	if res["ok"] != true {
		t.Fatalf("vaultSave failed: %v", res)
	}
	json.Unmarshal([]byte(vaultLoadOp("wrong")), &res)
	if res["ok"] == true {
		t.Errorf("wrong password load must fail")
	}
	json.Unmarshal([]byte(vaultLoadOp("master-pw-1")), &res)
	if res["ok"] != true ||
		!strings.Contains(res["content"].(string), `"id":"a"`) {
		t.Errorf("vaultLoad = %v", res)
	}
	// Export is encrypted, import validates password first.
	exportDir := filepath.Join(t.TempDir(), "05_憑證保險箱")
	json.Unmarshal([]byte(vaultExportOp(exportDir)), &res)
	if res["ok"] != true {
		t.Fatalf("export failed: %v", res)
	}
	exported := res["path"].(string)
	raw, _ := os.ReadFile(exported)
	if strings.Contains(string(raw), `"title"`) {
		t.Errorf("exported backup contains plaintext")
	}
	json.Unmarshal([]byte(vaultImportOp(exported, "wrong")), &res)
	if res["ok"] == true {
		t.Errorf("import with wrong password must fail")
	}
	json.Unmarshal([]byte(vaultImportOp(exported, "master-pw-1")), &res)
	if res["ok"] != true {
		t.Errorf("import failed: %v", res)
	}
	// Secure delete removes the file.
	victim := filepath.Join(t.TempDir(), "credentials.txt")
	os.WriteFile(victim, []byte("user: yuting\npass: hunter2\n"), 0o644)
	json.Unmarshal([]byte(secureDeleteOp(victim)), &res)
	if res["ok"] != true {
		t.Fatalf("secureDelete failed: %v", res)
	}
	if _, err := os.Stat(victim); !os.IsNotExist(err) {
		t.Errorf("secure-deleted file still exists")
	}
}
