//go:build !windows

package main

// Non-Windows stub so pure logic and tests run on Linux. The shipped app
// is Windows-only; this never runs in the released exe.

func launchTerminal(shell resolvedShell, dir string, admin bool) launchResult {
	return launchResult{err: "快速開啟 PowerShell 僅支援 Windows"}
}
