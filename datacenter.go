package main

// v0.4 資料中心 backend helpers: encrypted-vault blob export/import for the
// unified backup format, and rotating auto-backups. The vault blob is the
// ENCRYPTED envelope only — plaintext never leaves the vault code path.
// Cross-platform so it is unit-testable on Linux.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const vaultBlobCap = 4 << 20 // 4 MiB cap for the encrypted vault blob

// vaultBlobOp returns the encrypted vault envelope as base64 so the unified
// backup can embed it (still requires the master password to use).
func vaultBlobOp() string {
	env, err := readVaultEnvelope(vaultPath())
	if err != nil {
		if os.IsNotExist(err) {
			return okJSON(map[string]interface{}{"ok": true, "exists": false})
		}
		return errJSON("%s", err)
	}
	b, err := json.Marshal(env)
	if err != nil {
		return errJSON("%s", err)
	}
	if len(b) > vaultBlobCap {
		return errJSON("保險箱加密檔太大（上限 4 MB），請改用保險箱畫面的加密備份匯出")
	}
	return okJSON(map[string]interface{}{
		"ok": true, "exists": true, "size": len(b),
		"base64": base64.StdEncoding.EncodeToString(b),
	})
}

// vaultImportBlobOp imports an encrypted vault blob from a unified backup.
// It validates by decrypting with the supplied master password first; only
// then does it replace the current vault (old kept as .pre-import).
func vaultImportBlobOp(b64, password string) string {
	if len(b64) > vaultBlobCap*2 {
		return errJSON("保險箱區塊太大，已拒絕匯入")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return errJSON("保險箱區塊不是有效的 base64，未匯入")
	}
	if len(raw) > vaultBlobCap {
		return errJSON("保險箱區塊太大（上限 4 MB），未匯入")
	}
	var env vaultEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return errJSON("保險箱區塊格式錯誤，未匯入")
	}
	pt, err := decryptVault(&env, password)
	if err != nil {
		return errJSON("%s（未匯入，目前的保險箱未被更動）", err)
	}
	if _, err := os.Stat(vaultPath()); err == nil {
		_ = copyFileBytes(vaultPath(), vaultPath()+".pre-import")
	}
	if err := writeVaultAtomic(&env); err != nil {
		return errJSON("匯入保存失敗：%s", err)
	}
	return okJSON(map[string]interface{}{"ok": true, "content": pt})
}

type backupRotateRequest struct {
	Dir         string `json:"dir"`
	Content     string `json:"content"`
	Keep        int    `json:"keep"`
	SkipIfToday bool   `json:"skipIfToday"`
}

// backupFileName is the unified auto/shutdown backup naming. The shutdown
// ritual and the periodic auto-backup share it so they never duplicate.
func backupFileName(t time.Time) string {
	return "檔棧備份-" + t.Format("20060102-150405") + ".filestack.json"
}

func isBackupFileName(name string) bool {
	return strings.HasPrefix(name, "檔棧備份-") &&
		(strings.HasSuffix(name, ".filestack.json") ||
			strings.HasSuffix(name, ".json"))
}

// backupRotateOp writes a unified backup into dir and prunes older backups
// (same naming family, incl. legacy shutdown .json) keeping the newest N.
// With SkipIfToday, an existing backup from today makes it a no-op.
func backupRotateOp(reqJSON string) string {
	var req backupRotateRequest
	if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	home, _ := os.UserHomeDir()
	dir := normalizePath(strings.TrimSpace(req.Dir), home)
	if dir == "" || dir == thisPCPath {
		return errJSON("備份目的地不能是空的")
	}
	if len(req.Content) > writeTextCap {
		return errJSON("備份內容太大（上限 16 MB）")
	}
	keep := req.Keep
	if keep <= 0 {
		keep = 10
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errJSON("%s", friendlyErr(err, dir))
	}
	now := time.Now()
	existing := listBackupFiles(dir)
	if req.SkipIfToday {
		today := "檔棧備份-" + now.Format("20060102") + "-"
		for _, f := range existing {
			if strings.HasPrefix(filepath.Base(f), today) {
				return okJSON(map[string]interface{}{
					"ok": true, "skipped": true, "path": f,
					"reason": "今天已有備份",
				})
			}
		}
	}
	dst := filepath.Join(dir, backupFileName(now))
	// Same-second collision: wait-free unique suffix.
	for i := 1; ; i++ {
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			break
		}
		dst = filepath.Join(dir, fmt.Sprintf("檔棧備份-%s-%d.filestack.json",
			now.Format("20060102-150405"), i))
	}
	tmp := dst + ".filestack-tmp"
	if err := os.WriteFile(tmp, []byte(req.Content), 0o644); err != nil {
		return errJSON("%s", friendlyErr(err, dst))
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return errJSON("%s", friendlyErr(err, dst))
	}
	// Rotate: newest first (name sorts by timestamp), delete beyond keep.
	all := listBackupFiles(dir)
	pruned := 0
	if len(all) > keep {
		for _, f := range all[keep:] {
			if os.Remove(f) == nil {
				pruned++
			}
		}
	}
	return okJSON(map[string]interface{}{
		"ok": true, "skipped": false, "path": dst, "pruned": pruned,
		"kept": minInt(len(all), keep),
	})
}

func listBackupFiles(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, e := range ents {
		if e.IsDir() || !isBackupFileName(e.Name()) {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
