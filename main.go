//go:build windows

// 檔棧 FileStack v0.1 — Windows 11 portable single-exe file explorer.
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
const version = "0.1.0"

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
	_ = w.Bind("fsClipboard", func(text string) (string, error) { return setClipboardText(text), nil })
	_ = w.Bind("fsSetAutostart", func(on bool) (string, error) { return setAutostart(on) })
	_ = w.Bind("fsSetCloseToTray", func(on bool) (string, error) {
		closeToTray.Store(on)
		return "ok", nil
	})
	_ = w.Bind("fsNotify", func(title, body string) (string, error) { return notify(title, body) })

	w.SetHtml(indexHTML)

	if startHidden {
		procShowWindow.Call(uintptr(w.Window()), swHide)
	}

	w.Run()
}
