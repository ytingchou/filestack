package main

// Encrypted credential vault （憑證保險箱）.
//
// Why this exists: Yuting keeps many account/password text files on her
// Desktop because she had nowhere safe to put them. The vault gives those
// credentials a real home instead of moving plaintext to another folder.
//
// Crypto (all Go standard library, no external dependency):
//   - Key derivation: PBKDF2-SHA256, 600,000 iterations, 32-byte random salt
//   - Encryption: AES-256-GCM, fresh random nonce per save
//   - A verifier ciphertext lets us reject a wrong master password (or a
//     tampered file) before touching the real payload; GCM authentication
//     also rejects any tampering with the payload itself.
//   - The master password is never stored anywhere. Plaintext entries are
//     never written to state.json, exports, backups, or logs. Exports are
//     always the encrypted envelope file itself.
//
// The vault file lives at FileStackData\vault.fsvault (atomic write + .bak,
// same pattern as state.json). The D: warehouse folder 05_憑證保險箱 is
// only a place to keep an extra encrypted backup copy.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	vaultIterations = 600000
	vaultVerifier   = "FileStackVaultVerifier/v1"
	vaultFileName   = "vault.fsvault"
)

type vaultEnvelope struct {
	App           string `json:"app"`
	Version       int    `json:"version"`
	KDF           string `json:"kdf"`
	Iterations    int    `json:"iterations"`
	Salt          string `json:"salt"` // base64
	Cipher        string `json:"cipher"`
	Nonce         string `json:"nonce"` // base64, payload nonce
	VerifierNonce string `json:"verifierNonce"`
	Verifier      string `json:"verifier"`   // base64 ciphertext of vaultVerifier
	Ciphertext    string `json:"ciphertext"` // base64
	UpdatedAt     string `json:"updatedAt"`
}

func vaultPath() string { return filepath.Join(dataDir, vaultFileName) }

func deriveVaultKey(password string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iterations, 32)
}

func vaultGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// encryptVault seals plaintext entries JSON under the master password.
// A fresh salt and nonces are generated on every save.
func encryptVault(plaintext, password string) (*vaultEnvelope, error) {
	if password == "" {
		return nil, fmt.Errorf("主密碼不能是空的")
	}
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := deriveVaultKey(password, salt, vaultIterations)
	if err != nil {
		return nil, err
	}
	gcm, err := vaultGCM(key)
	if err != nil {
		return nil, err
	}
	seal := func(data string) (nonce, ct []byte, err error) {
		nonce = make([]byte, gcm.NonceSize())
		if _, err = rand.Read(nonce); err != nil {
			return nil, nil, err
		}
		return nonce, gcm.Seal(nil, nonce, []byte(data), nil), nil
	}
	vNonce, vCT, err := seal(vaultVerifier)
	if err != nil {
		return nil, err
	}
	nonce, ct, err := seal(plaintext)
	if err != nil {
		return nil, err
	}
	b64 := base64.StdEncoding.EncodeToString
	return &vaultEnvelope{
		App: "FileStackVault", Version: 1,
		KDF: "PBKDF2-SHA256", Iterations: vaultIterations,
		Salt: b64(salt), Cipher: "AES-256-GCM",
		Nonce: b64(nonce), VerifierNonce: b64(vNonce), Verifier: b64(vCT),
		Ciphertext: b64(ct), UpdatedAt: time.Now().Format(time.RFC3339),
	}, nil
}

var errVaultAuth = fmt.Errorf("主密碼不正確，或保險箱檔案已損壞／被竄改")

// decryptVault verifies the master password against the verifier, then
// decrypts the payload. Wrong password and tampering both fail closed
// with the same generic error (no oracle about which one it was).
func decryptVault(env *vaultEnvelope, password string) (string, error) {
	if env.App != "FileStackVault" || env.Version != 1 {
		return "", fmt.Errorf("這不是檔棧保險箱檔案")
	}
	if env.Iterations < 100000 || env.Iterations > 5000000 {
		return "", errVaultAuth
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) < 16 {
		return "", errVaultAuth
	}
	key, err := deriveVaultKey(password, salt, env.Iterations)
	if err != nil {
		return "", errVaultAuth
	}
	gcm, err := vaultGCM(key)
	if err != nil {
		return "", errVaultAuth
	}
	open := func(nonceB64, ctB64 string) ([]byte, error) {
		nonce, err := base64.StdEncoding.DecodeString(nonceB64)
		if err != nil || len(nonce) != gcm.NonceSize() {
			return nil, errVaultAuth
		}
		ct, err := base64.StdEncoding.DecodeString(ctB64)
		if err != nil {
			return nil, errVaultAuth
		}
		pt, err := gcm.Open(nil, nonce, ct, nil)
		if err != nil {
			return nil, errVaultAuth
		}
		return pt, nil
	}
	verifier, err := open(env.VerifierNonce, env.Verifier)
	if err != nil || string(verifier) != vaultVerifier {
		return "", errVaultAuth
	}
	pt, err := open(env.Nonce, env.Ciphertext)
	if err != nil {
		return "", errVaultAuth
	}
	return string(pt), nil
}

func readVaultEnvelope(path string) (*vaultEnvelope, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var env vaultEnvelope
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, fmt.Errorf("保險箱檔案格式錯誤")
	}
	return &env, nil
}

// writeVaultAtomic writes the envelope with tmp + fsync + rename, keeping
// the previous file as .bak (same crash-safety pattern as state.json).
func writeVaultAtomic(env *vaultEnvelope) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	tmp := vaultPath() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(vaultPath()); err == nil {
		_ = copyFileBytes(vaultPath(), vaultPath()+".bak")
	}
	return os.Rename(tmp, vaultPath())
}

// --- JS bridge operations (all return JSON strings) ---

func vaultStatusOp() string {
	info, err := os.Stat(vaultPath())
	if err != nil {
		return okJSON(map[string]interface{}{"ok": true, "exists": false})
	}
	updated := ""
	if env, err := readVaultEnvelope(vaultPath()); err == nil {
		updated = env.UpdatedAt
	}
	return okJSON(map[string]interface{}{
		"ok": true, "exists": true, "size": info.Size(),
		"mtime": info.ModTime().UnixMilli(), "updatedAt": updated,
		"path": vaultPath(),
	})
}

// vaultLoadOp unlocks: returns plaintext entries JSON to the UI memory only.
func vaultLoadOp(password string) string {
	env, err := readVaultEnvelope(vaultPath())
	if err != nil {
		if os.IsNotExist(err) {
			return errJSON("保險箱尚未建立")
		}
		return errJSON("%s", err)
	}
	pt, err := decryptVault(env, password)
	if err != nil {
		return errJSON("%s", err)
	}
	return okJSON(map[string]interface{}{"ok": true, "content": pt})
}

// vaultSaveOp re-encrypts the whole entries JSON and saves atomically.
// Used for first-time setup and every entry change while unlocked.
func vaultSaveOp(password, plaintext string) string {
	env, err := encryptVault(plaintext, password)
	if err != nil {
		return errJSON("%s", err)
	}
	if err := writeVaultAtomic(env); err != nil {
		return errJSON("保險箱保存失敗：%s", err)
	}
	return okJSON(map[string]interface{}{"ok": true, "updatedAt": env.UpdatedAt})
}

// vaultExportOp copies the ENCRYPTED envelope to a destination folder
// (e.g. D:\FileStack倉庫\05_憑證保險箱）. Never exports plaintext.
func vaultExportOp(destDir string) string {
	home, _ := os.UserHomeDir()
	destDir = normalizePath(strings.TrimSpace(destDir), home)
	if destDir == "" {
		dir := filepath.Join(dataDir, "exports")
		destDir = dir
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return errJSON("%s", friendlyErr(err, destDir))
	}
	b, err := os.ReadFile(vaultPath())
	if err != nil {
		return errJSON("保險箱尚未建立，無法匯出")
	}
	name := fmt.Sprintf("FileStackVault-%s.fsvault",
		time.Now().Format("20060102-150405"))
	dst := filepath.Join(destDir, name)
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		return errJSON("%s", friendlyErr(err, dst))
	}
	return okJSON(map[string]interface{}{"ok": true, "path": dst})
}

// vaultImportOp validates an encrypted backup by decrypting it with the
// supplied password; only then does it replace the current vault (the old
// one is kept as vault.fsvault.pre-import). Returns the plaintext so the
// UI can show the imported entries immediately.
func vaultImportOp(path, password string) string {
	home, _ := os.UserHomeDir()
	path = normalizePath(strings.TrimSpace(path), home)
	env, err := readVaultEnvelope(path)
	if err != nil {
		return errJSON("讀取失敗：%s", friendlyErr(err, path))
	}
	pt, err := decryptVault(env, password)
	if err != nil {
		return errJSON("%s（未匯入，目前的保險箱未被更動）", err)
	}
	if _, err := os.Stat(vaultPath()); err == nil {
		_ = copyFileBytes(vaultPath(), vaultPath()+".pre-import")
	}
	if err := writeVaultAtomic(env); err != nil {
		return errJSON("匯入保存失敗：%s", err)
	}
	return okJSON(map[string]interface{}{"ok": true, "content": pt})
}

// secureDeleteOp overwrites a file with random data, fsyncs, renames it to
// a random name, then deletes it. Honest limitation (also stated in UI):
// on SSDs wear-leveling means overwrite cannot guarantee physical erasure.
func secureDeleteOp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	if info.IsDir() {
		return errJSON("覆寫刪除只支援檔案，不支援資料夾")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	size := info.Size()
	buf := make([]byte, 64<<10)
	var written int64
	for written < size {
		if _, err := rand.Read(buf); err != nil {
			f.Close()
			return errJSON("隨機覆寫失敗：%s", err)
		}
		n := int64(len(buf))
		if size-written < n {
			n = size - written
		}
		if _, err := f.Write(buf[:n]); err != nil {
			f.Close()
			return errJSON("%s", friendlyErr(err, path))
		}
		written += n
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return errJSON("%s", err)
	}
	f.Close()
	// Rename to a random name first so the original filename is gone too.
	rnd := make([]byte, 8)
	_, _ = rand.Read(rnd)
	tmpName := filepath.Join(filepath.Dir(path),
		fmt.Sprintf(".filestack-wipe-%x", rnd))
	if err := os.Rename(path, tmpName); err == nil {
		path = tmpName
	}
	if err := os.Remove(path); err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	return okJSON(map[string]interface{}{"ok": true})
}
