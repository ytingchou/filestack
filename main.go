//go:build windows

// 檔棧 FileStack v0.4 — Windows 11 portable single-exe file explorer.
// No installer, no account, no network, no paywall: every feature is
// unlocked. State lives next to the exe in FileStackData\state.json
// (atomic writes), UI is embedded HTML rendered by WebView2.
package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/jchv/go-webview2"
)

//go:embed web/index.html
var indexHTML string

const windowTitle = "檔棧 FileStack"
const version = "0.5.0"

func main() {
	if checkSingleInstance() {
		return
	}
	dataDir = resolveDataDir()

	startHidden := false
	for _, a := range os.Args[1:] {
		if a == "--tray" {
			startHidden = true
			closeToTray.Store(true) // autostart implies tray residence
		}
	}

	startTray()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:    false,
		DataPath: dataDir + `\webview2`,
		WindowOptions: webview2.WindowOptions{
			Title:  windowTitle,
			Width:  1440,
			Height: 900,
			Center: true,
		},
	})
	if w == nil {
		notify("檔棧 FileStack", "找不到 WebView2 runtime，請確認 Microsoft Edge 已安裝。")
		return
	}
	defer w.Destroy()

	onQuit = func() { w.Terminate() }
	subclassMainWindow(uintptr(w.Window()))

	// --- JS bridge: every binding returns a JSON string ---
	_ = w.Bind("fsLoad", func() (string, error) { return loadState() })
	_ = w.Bind("fsSave", func(content string) (string, error) { return saveState(content) })
	_ = w.Bind("fsInfo", func() (string, error) {
		home, _ := os.UserHomeDir()
		info := map[string]interface{}{
			"dataDir":   dataDir,
			"exePath":   exePath,
			"home":      home,
			"desktop":   filepath.Join(home, "Desktop"),
			"documents": filepath.Join(home, "Documents"),
			"downloads": filepath.Join(home, "Downloads"),
			"pictures":  filepath.Join(home, "Pictures"),
			"music":     filepath.Join(home, "Music"),
			"videos":    filepath.Join(home, "Videos"),
			"autostart": autostartEnabled(),
			"hotkeyOK":  hotkeyOK,
			"version":   version,
			"drives":    drivesList(),
		}
		b, err := json.Marshal(info)
		return string(b), err
	})
	_ = w.Bind("fsList", func(path string, showHidden bool) (string, error) {
		return listDir(path, showHidden), nil
	})
	_ = w.Bind("fsStat", func(path string) (string, error) { return statPath(path), nil })
	_ = w.Bind("fsReadText", func(path string) (string, error) { return readTextPreview(path), nil })
	_ = w.Bind("fsReadImage", func(path string) (string, error) { return readImagePreview(path), nil })
	_ = w.Bind("fsOpen", func(path string) (string, error) { return openPath(path), nil })
	_ = w.Bind("fsReveal", func(path string) (string, error) { return revealPath(path), nil })
	_ = w.Bind("fsMkdir", func(parent, name string) (string, error) { return mkdirOp(parent, name), nil })
	_ = w.Bind("fsCreateFile", func(parent, name string) (string, error) {
		return createFileOp(parent, name), nil
	})
	_ = w.Bind("fsRename", func(path, newName string) (string, error) {
		return renameOp(path, newName), nil
	})
	_ = w.Bind("fsRecycle", func(pathsJSON string) (string, error) { return recyclePaths(pathsJSON), nil })
	_ = w.Bind("fsCopyMove", func(reqJSON string) (string, error) { return copyMoveOp(reqJSON), nil })
	_ = w.Bind("fsExport", func(kind, content, suggested string) (string, error) {
		p, err := exportFile(kind, content, suggested)
		if err != nil {
			return errJSON("匯出失敗：%s", err), nil
		}
		return okJSON(map[string]interface{}{"ok": true, "path": p}), nil
	})
	_ = w.Bind("fsListExports", func() (string, error) {
		return okJSON(map[string]interface{}{"ok": true, "exports": listExports()}), nil
	})
	_ = w.Bind("fsReadFile", func(path string) (string, error) {
		s, err := readImportFile(path)
		if err != nil {
			return errJSON("讀取失敗：%s", err), nil
		}
		return okJSON(map[string]interface{}{"ok": true, "content": s}), nil
	})
	_ = w.Bind("fsHash", func(path string) (string, error) { return hashFileOp(path), nil })
	_ = w.Bind("fsScan", func(reqJSON string) (string, error) { return scanOp(reqJSON), nil })
	_ = w.Bind("fsCreateTree", func(reqJSON string) (string, error) {
		return createTreeOp(reqJSON), nil
	})
	_ = w.Bind("fsMovePlan", func(reqJSON string) (string, error) {
		return movePlanOp(reqJSON), nil
	})
	_ = w.Bind("fsVaultStatus", func() (string, error) { return vaultStatusOp(), nil })
	_ = w.Bind("fsVaultLoad", func(password string) (string, error) {
		return vaultLoadOp(password), nil
	})
	_ = w.Bind("fsVaultSave", func(password, plaintext string) (string, error) {
		return vaultSaveOp(password, plaintext), nil
	})
	_ = w.Bind("fsVaultExport", func(destDir string) (string, error) {
		return vaultExportOp(destDir), nil
	})
	_ = w.Bind("fsVaultImport", func(path, password string) (string, error) {
		return vaultImportOp(path, password), nil
	})
	_ = w.Bind("fsSecureDelete", func(path string) (string, error) {
		return secureDeleteOp(path), nil
	})
	_ = w.Bind("fsClipboardGet", func() (string, error) { return getClipboardText(), nil })
	_ = w.Bind("fsClipboard", func(text string) (string, error) { return setClipboardText(text), nil })
	_ = w.Bind("fsSetAutostart", func(on bool) (string, error) { return setAutostart(on) })
	_ = w.Bind("fsSetCloseToTray", func(on bool) (string, error) {
		closeToTray.Store(on)
		return "ok", nil
	})
	_ = w.Bind("fsNotify", func(title, body string) (string, error) { return notify(title, body) })
	_ = w.Bind("fsPptxInfo", func(path string) (string, error) {
		return pptxInfoOp(path), nil
	})
	_ = w.Bind("fsReadLog", func(path string) (string, error) {
		return readLogPreview(path), nil
	})
	_ = w.Bind("fsWriteTextFile", func(path, content string) (string, error) {
		return writeTextFileOp(path, content), nil
	})
	_ = w.Bind("fsHideWindow", func() (string, error) {
		if mainHWND != 0 {
			procShowWindow.Call(mainHWND, swHide)
		}
		return "ok", nil
	})
	_ = w.Bind("fsOpenTerminal", func(path, shell string, admin bool) (string, error) {
		return openTerminalOp(path, shell, admin), nil
	})
	_ = w.Bind("fsVaultBlob", func() (string, error) { return vaultBlobOp(), nil })
	_ = w.Bind("fsVaultImportBlob", func(b64, password string) (string, error) {
		return vaultImportBlobOp(b64, password), nil
	})
	_ = w.Bind("fsBackupRotate", func(reqJSON string) (string, error) {
		return backupRotateOp(reqJSON), nil
	})
	_ = w.Bind("fsQuit", func() (string, error) {
		if onQuit != nil {
			onQuit()
		}
		return "ok", nil
	})

	w.SetHtml(indexHTML)

	if startHidden {
		procShowWindow.Call(uintptr(w.Window()), swHide)
	}

	w.Run()
}
