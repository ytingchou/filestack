//go:build windows

package main

// Windows terminal launch. Non-admin: detached child process with Cmd.Dir
// as the working directory (no cd command, no quoting hazards). Admin:
// ShellExecuteW with the "runas" verb (UAC prompt); lpDirectory is set and
// terminalParams adds an explicit quoted cd because Windows ignores
// lpDirectory for elevated console processes.

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

const createNewConsole = 0x00000010

func launchTerminal(shell resolvedShell, dir string, admin bool) launchResult {
	if admin {
		return launchTerminalAdmin(shell, dir)
	}
	cmd := exec.Command(shell.Exe, terminalArgs(shell.Kind, dir)...)
	cmd.Dir = dir
	if shell.Kind != shellWT {
		// FileStack is a GUI process with no console; give the shell
		// its own console window. wt manages its own window.
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
	}
	if err := cmd.Start(); err != nil {
		return launchResult{err: fmt.Sprintf("無法開啟 %s：%s",
			shellLabel(shell.Kind), err)}
	}
	// Reap the child handle when it eventually exits; the terminal
	// itself is independent and survives FileStack closing.
	go func() { _ = cmd.Wait() }()
	return launchResult{ok: true}
}

func launchTerminalAdmin(shell resolvedShell, dir string) launchResult {
	params := terminalParams(shell.Kind, dir, true)
	r, _, callErr := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(utf16("runas"))),
		uintptr(unsafe.Pointer(utf16(shell.Exe))),
		uintptr(unsafe.Pointer(utf16(params))),
		uintptr(unsafe.Pointer(utf16(dir))),
		swShow)
	if r > 32 {
		return launchResult{ok: true}
	}
	// User dismissed the UAC prompt: ERROR_CANCELLED (1223), surfaced by
	// ShellExecute as SE_ERR_ACCESSDENIED (5). Friendly toast, no crash.
	if errno, ok := callErr.(syscall.Errno); ok && errno == 1223 {
		return launchResult{cancelled: true,
			err: "已取消系統管理員授權，沒有開啟終端機"}
	}
	if r == 5 {
		return launchResult{cancelled: true,
			err: "已取消系統管理員授權，沒有開啟終端機"}
	}
	return launchResult{err: fmt.Sprintf(
		"無法以系統管理員開啟 %s（錯誤碼 %d）", shellLabel(shell.Kind), r)}
}
