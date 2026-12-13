//go:build windows

package main

// Windows integration via direct Win32 syscalls (no cgo, cross-compiles
// from Linux), adapted from ReturnStack: single instance, system tray,
// global hotkey Ctrl+Alt+E, optional close-to-tray, autostart, clipboard,
// ShellExecute open/reveal, Recycle Bin delete, drive enumeration.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCreateMutexW        = kernel32.NewProc("CreateMutexW")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procGetLogicalDriveStrW = kernel32.NewProc("GetLogicalDriveStringsW")
	procGetVolumeInfoW      = kernel32.NewProc("GetVolumeInformationW")
	procGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetFileAttributesW  = kernel32.NewProc("GetFileAttributesW")
	procGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	procGlobalLock          = kernel32.NewProc("GlobalLock")
	procGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory       = kernel32.NewProc("RtlMoveMemory")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procRegisterHotKey      = user32.NewProc("RegisterHotKey")
	procShowWindow          = user32.NewProc("ShowWindow")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procLoadIconW           = user32.NewProc("LoadIconW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW     = user32.NewProc("CallWindowProcW")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procOpenClipboard       = user32.NewProc("OpenClipboard")
	procEmptyClipboard      = user32.NewProc("EmptyClipboard")
	procSetClipboardData    = user32.NewProc("SetClipboardData")
	procCloseClipboard      = user32.NewProc("CloseClipboard")
	procGetClipboardData    = user32.NewProc("GetClipboardData")
	procGlobalSize          = kernel32.NewProc("GlobalSize")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	procExtractIconExW      = shell32.NewProc("ExtractIconExW")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procSHFileOperationW    = shell32.NewProc("SHFileOperationW")
)

const (
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmCommand       = 0x0111
	wmHotkey        = 0x0312
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmAppTray       = 0x8001

	swHide = 0
	swShow = 5

	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000
	vkE         = 0x45

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	menuToggleID = 1001
	menuQuitID   = 1002

	fileAttrHidden = 0x00000002
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutVersion  uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

var (
	mainHWND    uintptr
	trayHWND    uintptr
	origWndProc uintptr
	quitting    bool
	hotkeyOK    bool
	nid         notifyIconData
	onQuit      func()
	trayReady   = make(chan struct{})
	mainWndCb   uintptr
	trayWndCb   uintptr

	// closeToTray is set from JS settings. Default false: closing the
	// window quits (state is saved continuously, so nothing is lost).
	// When true, close hides to tray and Ctrl+Alt+E summons instantly.
	closeToTray atomic.Bool
)

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	runes := []rune(s)
	if len(runes) > len(dst)-1 {
		runes = runes[:len(dst)-1]
	}
	for i, r := range runes {
		dst[i] = uint16(r)
	}
	dst[len(runes)] = 0
}

func checkSingleInstance() bool {
	_, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16("Local\\FileStack_SingleInstance"))))
	if err != nil && err.(syscall.Errno) == 183 { // ERROR_ALREADY_EXISTS
		hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(utf16(windowTitle))))
		if hwnd != 0 {
			procShowWindow.Call(hwnd, swShow)
			procSetForegroundWindow.Call(hwnd)
		}
		return true
	}
	return false
}

func toggleMainWindow() {
	if mainHWND == 0 {
		return
	}
	visible, _, _ := procIsWindowVisible.Call(mainHWND)
	if visible != 0 {
		procShowWindow.Call(mainHWND, swHide)
	} else {
		procShowWindow.Call(mainHWND, swShow)
		procSetForegroundWindow.Call(mainHWND)
	}
}

func showMainWindow() {
	if mainHWND == 0 {
		return
	}
	procShowWindow.Call(mainHWND, swShow)
	procSetForegroundWindow.Call(mainHWND)
}

func subclassMainWindow(hwnd uintptr) {
	mainHWND = hwnd
	mainWndCb = syscall.NewCallback(func(h uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		if msg == wmClose && !quitting && closeToTray.Load() {
			procShowWindow.Call(h, swHide)
			return 0
		}
		if msg == wmClose {
			quitting = true
			if trayHWND != 0 {
				nid.uFlags = 0
				procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
			}
		}
		ret, _, _ := procCallWindowProcW.Call(origWndProc, h, uintptr(msg), wParam, lParam)
		return ret
	})
	gwlpWndProc := ^uintptr(3) // -4
	orig, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, mainWndCb)
	origWndProc = orig
}

func trayWndProc(h uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmHotkey:
		toggleMainWindow()
		return 0
	case wmAppTray:
		switch uint32(lParam) {
		case wmLButtonDblClk:
			toggleMainWindow()
		case wmRButtonUp:
			showTrayMenu(h)
		}
		return 0
	case wmCommand:
		switch uint32(wParam & 0xffff) {
		case menuToggleID:
			toggleMainWindow()
		case menuQuitID:
			quitApp()
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(h, uintptr(msg), wParam, lParam)
	return ret
}

func showTrayMenu(h uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	procAppendMenuW.Call(menu, 0, menuToggleID, uintptr(unsafe.Pointer(utf16("顯示 / 隱藏檔棧"))))
	procAppendMenuW.Call(menu, 0, menuQuitID, uintptr(unsafe.Pointer(utf16("結束 FileStack"))))
	var pt struct{ x, y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(h)
	procTrackPopupMenu.Call(menu, 0x0002|0x0020, uintptr(pt.x), uintptr(pt.y), 0, h, 0)
	procPostMessageW.Call(h, 0, 0, 0)
}

func quitApp() {
	quitting = true
	if trayHWND != 0 {
		nid.uFlags = 0
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}
	if onQuit != nil {
		onQuit()
	}
}

func startTray() {
	go func() {
		runtime.LockOSThread()
		hInst, _, _ := procGetModuleHandleW.Call(0)
		trayWndCb = syscall.NewCallback(trayWndProc)
		className := utf16("FileStackMsgWindow")
		wc := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			lpfnWndProc:   trayWndCb,
			hInstance:     hInst,
			lpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(utf16("FileStackMsg"))), 0,
			0, 0, 0, 0, 0, 0, hInst, 0)
		trayHWND = hwnd

		icon, _, _ := procLoadIconW.Call(0, 32512)
		if exePath != "" {
			var large, small uintptr
			n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(utf16(exePath))), 0,
				uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
			if n > 0 && small != 0 {
				icon = small
			}
		}
		nid = notifyIconData{
			cbSize:           uint32(unsafe.Sizeof(notifyIconData{})),
			hWnd:             hwnd,
			uID:              1,
			uFlags:           nifMessage | nifIcon | nifTip,
			uCallbackMessage: wmAppTray,
			hIcon:            icon,
		}
		copyUTF16(nid.szTip[:], "檔棧 FileStack（Ctrl+Alt+E）")
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

		r, _, _ := procRegisterHotKey.Call(hwnd, 1, modControl|modAlt|modNoRepeat, vkE)
		hotkeyOK = r != 0

		close(trayReady)

		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	<-trayReady
}

func notify(title, body string) (string, error) {
	if trayHWND == 0 {
		return "", fmt.Errorf("tray not ready")
	}
	nid.uFlags = nifInfo
	nid.dwInfoFlags = 0x00000001 // NIIF_INFO
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], body)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	nid.uFlags = nifMessage | nifIcon | nifTip
	return "ok", nil
}

// --- Autostart (Startup folder .cmd, no admin) ---

func autostartCmdPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		home, _ := os.UserHomeDir()
		appData = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "FileStack.cmd")
}

func autostartEnabled() bool {
	_, err := os.Stat(autostartCmdPath())
	return err == nil
}

func setAutostart(on bool) (string, error) {
	path := autostartCmdPath()
	if !on {
		_ = os.Remove(path)
		return "off", nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	content := fmt.Sprintf("@echo off\r\nstart \"\" \"%s\" --tray\r\n", exePath)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return "on", nil
}

// --- File operations that need the shell ---

func isHidden(path, name string) bool {
	attrs, _, _ := procGetFileAttributesW.Call(uintptr(unsafe.Pointer(utf16(path))))
	if attrs == 0xFFFFFFFF {
		return strings.HasPrefix(name, ".")
	}
	return attrs&fileAttrHidden != 0
}

func drivesList() []dirEntry {
	buf := make([]uint16, 512)
	n, _, _ := procGetLogicalDriveStrW.Call(uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	out := []dirEntry{}
	if n == 0 {
		return out
	}
	// Double-null terminated list of "C:\\" strings.
	var drives []string
	start := 0
	for i := 0; i < int(n); i++ {
		if buf[i] == 0 {
			if i > start {
				drives = append(drives, syscall.UTF16ToString(buf[start:i]))
			}
			start = i + 1
		}
	}
	for _, d := range drives {
		labelBuf := make([]uint16, 261)
		procGetVolumeInfoW.Call(
			uintptr(unsafe.Pointer(utf16(d))),
			uintptr(unsafe.Pointer(&labelBuf[0])), uintptr(len(labelBuf)),
			0, 0, 0, 0, 0)
		label := syscall.UTF16ToString(labelBuf)
		var freeAvail, total, totalFree uint64
		procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(utf16(d))),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&total)),
			uintptr(unsafe.Pointer(&totalFree)))
		name := strings.TrimRight(d, `\`)
		display := name
		if label != "" {
			display = fmt.Sprintf("%s (%s)", label, name)
		}
		out = append(out, dirEntry{
			Name: display, Path: d, IsDir: true, Size: -1,
			Label: label, Free: int64(freeAvail), Total: int64(total),
		})
	}
	return out
}

// openPath opens a file with its default app (or a folder in Explorer).
func openPath(path string) string {
	r, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(utf16("open"))),
		uintptr(unsafe.Pointer(utf16(path))),
		0, 0, swShow)
	if r <= 32 {
		return errJSON("無法開啟（錯誤碼 %d）：%s", r, path)
	}
	return okJSON(map[string]interface{}{"ok": true})
}

// revealPath shows the item selected in Windows Explorer.
func revealPath(path string) string {
	params := fmt.Sprintf(`/select,"%s"`, path)
	r, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(utf16("open"))),
		uintptr(unsafe.Pointer(utf16("explorer.exe"))),
		uintptr(unsafe.Pointer(utf16(params))),
		0, swShow)
	if r <= 32 {
		return errJSON("無法在檔案總管中顯示（錯誤碼 %d）", r)
	}
	return okJSON(map[string]interface{}{"ok": true})
}

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// recyclePaths deletes to the Recycle Bin (FOF_ALLOWUNDO). Never permanent.
func recyclePaths(pathsJSON string) string {
	var paths []string
	if err := json.Unmarshal([]byte(pathsJSON), &paths); err != nil {
		return errJSON("請求格式錯誤：%s", err)
	}
	if len(paths) == 0 {
		return errJSON("沒有選取任何項目")
	}
	// pFrom: double-null terminated UTF-16 list.
	var buf []uint16
	for _, p := range paths {
		u, err := syscall.UTF16FromString(filepath.Clean(p))
		if err != nil {
			return errJSON("路徑無效：%s", p)
		}
		buf = append(buf, u...) // includes its own NUL
	}
	buf = append(buf, 0)
	op := shFileOpStruct{
		hwnd:   mainHWND,
		wFunc:  0x0003, // FO_DELETE
		pFrom:  &buf[0],
		fFlags: 0x0040 | 0x0010 | 0x0004, // ALLOWUNDO | NOCONFIRMATION | SILENT
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return errJSON("移到資源回收筒失敗（錯誤碼 %d），可能有檔案正在使用中", r)
	}
	if op.fAnyOperationsAborted != 0 {
		return errJSON("操作已取消")
	}
	return okJSON(map[string]interface{}{"ok": true, "count": len(paths)})
}

// setClipboardText writes Unicode text via Win32 (WebView2's
// navigator.clipboard needs a secure context and is unreliable for file://
// style embedded pages, so the backend owns the clipboard).
func setClipboardText(text string) string {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return errJSON("文字無效")
	}
	const gmemMoveable = 0x0002
	const cfUnicodeText = 13
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return errJSON("剪貼簿記憶體配置失敗")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return errJSON("剪貼簿鎖定失敗")
	}
	procRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	procGlobalUnlock.Call(h)
	r, _, _ := procOpenClipboard.Call(mainHWND)
	if r == 0 {
		return errJSON("剪貼簿被其他程式占用，請再試一次")
	}
	procEmptyClipboard.Call()
	procSetClipboardData.Call(cfUnicodeText, h)
	procCloseClipboard.Call()
	return okJSON(map[string]interface{}{"ok": true})
}

// getClipboardText reads Unicode text from the clipboard. Used by the vault
// to clear a copied password after 30s ONLY if the clipboard still holds
// that exact password (never clobber something the user copied later).
func getClipboardText() string {
	const cfUnicodeText = 13
	r, _, _ := procOpenClipboard.Call(mainHWND)
	if r == 0 {
		return errJSON("剪貼簿被其他程式占用")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return okJSON(map[string]interface{}{"ok": true, "text": ""})
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return errJSON("剪貼簿鎖定失敗")
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	n := int(size) / 2
	if n > 1<<20 {
		n = 1 << 20
	}
	u := make([]uint16, n)
	if n > 0 {
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&u[0])), p, uintptr(n*2))
	}
	// Trim at first NUL.
	end := 0
	for end < len(u) && u[end] != 0 {
		end++
	}
	return okJSON(map[string]interface{}{
		"ok": true, "text": syscall.UTF16ToString(u[:end]),
	})
}
