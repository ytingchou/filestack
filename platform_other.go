//go:build !windows

package main

// Non-Windows stubs so pure logic and tests run on Linux. The shipped app
// is Windows-only; these never run in the released exe.

import "strings"

func isHidden(path, name string) bool {
	return strings.HasPrefix(name, ".")
}

func drivesList() []dirEntry {
	return []dirEntry{{Name: "/", Path: "/", IsDir: true, Size: -1, Label: "根目錄"}}
}

// getClipboardText stub for non-Windows tests.
func getClipboardText() string {
	return okJSON(map[string]interface{}{"ok": true, "text": ""})
}
