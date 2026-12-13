package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeShellPref(t *testing.T) {
	for in, want := range map[string]string{
		"auto": "auto", "": "auto", "bogus": "auto",
		"pwsh": "pwsh", "PWSH": "pwsh", " powershell ": "powershell",
		"wt": "wt", "cmd": "cmd",
	} {
		if got := normalizeShellPref(in); got != want {
			t.Errorf("normalizeShellPref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuoteWindowsArg(t *testing.T) {
	cases := map[string]string{
		`C:\Users\yuting`:      `C:\Users\yuting`,
		`C:\My Documents\專案 A`: `"C:\My Documents\專案 A"`,
		`D:\a&b\c[d]`:          `D:\a&b\c[d]`, // no space: no quotes needed
		`D:\a & b\[備份]`:        `"D:\a & b\[備份]"`,
		`C:\it's here`:         `"C:\it's here"`,
		`C:\trailing\`:         `C:\trailing\`,
		`C:\trailing space\`:   `"C:\trailing space\\"`,
		`say "hi"`:             `"say \"hi\""`,
		"":                     `""`,
		`D:\FileStack倉庫\02_會議記錄\2026-12`: `D:\FileStack倉庫\02_會議記錄\2026-12`,
	}
	for in, want := range cases {
		if got := quoteWindowsArg(in); got != want {
			t.Errorf("quoteWindowsArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPsCdCommand(t *testing.T) {
	cases := map[string]string{
		`C:\Users\yuting`:     `cd 'C:\Users\yuting'`,
		`D:\My Documents\專案`:  `cd 'D:\My Documents\專案'`,
		`C:\it's\a & b\[x]`:   `cd 'C:\it''s\a & b\[x]'`,
		`D:\$money` + "`tick": "cd 'D:\\$money`tick'",
	}
	for in, want := range cases {
		if got := psCdCommand(in); got != want {
			t.Errorf("psCdCommand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTerminalArgsAndParams(t *testing.T) {
	dir := `D:\My Documents\it's [專案] & 備份`
	// Non-admin argv: directory only travels via Cmd.Dir, except wt -d.
	if got := terminalArgs(shellPwsh, dir); len(got) != 1 || got[0] != "-NoLogo" {
		t.Errorf("pwsh args = %v", got)
	}
	if got := terminalArgs(shellCmd, dir); got != nil {
		t.Errorf("cmd args = %v, want nil", got)
	}
	wt := terminalArgs(shellWT, dir)
	if strings.Join(wt, "|") != "-w|0|nt|-d|"+dir {
		t.Errorf("wt args = %v", wt)
	}
	// Admin params: explicit quoted cd (lpDirectory ignored when elevated).
	wantPS := `-NoLogo -NoExit -Command "Set-Location -LiteralPath 'D:\My Documents\it''s [專案] & 備份'"`
	if got := terminalParams(shellPwsh, dir, true); got != wantPS {
		t.Errorf("admin pwsh params = %q, want %q", got, wantPS)
	}
	if got := terminalParams(shellPowerShell, dir, true); got != wantPS {
		t.Errorf("admin powershell params = %q, want %q", got, wantPS)
	}
	wantCmd := `/K cd /d "D:\My Documents\it's [專案] & 備份"`
	if got := terminalParams(shellCmd, dir, true); got != wantCmd {
		t.Errorf("admin cmd params = %q, want %q", got, wantCmd)
	}
	wantWT := `-w 0 nt -d "D:\My Documents\it's [專案] & 備份"`
	if got := terminalParams(shellWT, dir, true); got != wantWT {
		t.Errorf("wt params = %q, want %q", got, wantWT)
	}
	if got := terminalParams(shellPwsh, dir, false); got != "-NoLogo" {
		t.Errorf("non-admin pwsh params = %q", got)
	}
}

func TestExpandWinEnv(t *testing.T) {
	env := map[string]string{"ProgramFiles": `C:\Program Files`, "SystemRoot": `C:\Windows`}
	get := func(k string) string { return env[k] }
	if got := expandWinEnv(`%ProgramFiles%\PowerShell\7\pwsh.exe`, get); got != `C:\Program Files\PowerShell\7\pwsh.exe` {
		t.Errorf("expand = %q", got)
	}
	if got := expandWinEnv(`%Nope%\x.exe`, get); got != `%Nope%\x.exe` {
		t.Errorf("unknown var should stay: %q", got)
	}
	if got := expandWinEnv(`C:\plain`, get); got != `C:\plain` {
		t.Errorf("plain = %q", got)
	}
}

// fakeFinder builds lookPath/exists/getenv from a set of "installed" exes.
func fakeFinder(installed map[string]string) (
	func(string) (string, error), func(string) bool, func(string) string) {
	env := map[string]string{
		"ProgramFiles": `C:\Program Files`,
		"SystemRoot":   `C:\Windows`,
		"LOCALAPPDATA": `C:\Users\yuting\AppData\Local`,
	}
	lookPath := func(name string) (string, error) {
		if p, ok := installed[name]; ok {
			return p, nil
		}
		return "", errors.New("not found")
	}
	exists := func(p string) bool {
		for _, v := range installed {
			if v == p {
				return true
			}
		}
		return false
	}
	return lookPath, exists, func(k string) string { return env[k] }
}

func TestResolveShell(t *testing.T) {
	all := map[string]string{
		"pwsh.exe":       `C:\Program Files\PowerShell\7\pwsh.exe`,
		"powershell.exe": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
		"wt.exe":         `C:\Users\yuting\AppData\Local\Microsoft\WindowsApps\wt.exe`,
		"cmd.exe":        `C:\Windows\System32\cmd.exe`,
	}
	lp, ex, ge := fakeFinder(all)
	r, err := resolveShell("auto", lp, ex, ge)
	if err != nil || r.Kind != shellPwsh || r.FellBack {
		t.Fatalf("auto with pwsh = %+v, %v", r, err)
	}
	r, err = resolveShell("wt", lp, ex, ge)
	if err != nil || r.Kind != shellWT || r.FellBack {
		t.Fatalf("wt = %+v, %v", r, err)
	}

	// No PowerShell 7: auto silently uses 5.1 (not a fallback).
	delete(all, "pwsh.exe")
	lp, ex, ge = fakeFinder(all)
	r, err = resolveShell("auto", lp, ex, ge)
	if err != nil || r.Kind != shellPowerShell || r.FellBack {
		t.Fatalf("auto without pwsh = %+v, %v", r, err)
	}
	// Explicit pwsh missing: falls back with a note.
	r, err = resolveShell("pwsh", lp, ex, ge)
	if err != nil || r.Kind != shellPowerShell || !r.FellBack || r.Note == "" {
		t.Fatalf("pwsh fallback = %+v, %v", r, err)
	}
	// wt missing: falls back to PowerShell with a note.
	delete(all, "wt.exe")
	lp, ex, ge = fakeFinder(all)
	r, err = resolveShell("wt", lp, ex, ge)
	if err != nil || r.Kind != shellPowerShell || !r.FellBack {
		t.Fatalf("wt fallback = %+v, %v", r, err)
	}
	// Only cmd left: auto reports fallback; explicit cmd does not.
	delete(all, "powershell.exe")
	lp, ex, ge = fakeFinder(all)
	r, err = resolveShell("auto", lp, ex, ge)
	if err != nil || r.Kind != shellCmd || !r.FellBack {
		t.Fatalf("auto cmd-only = %+v, %v", r, err)
	}
	r, err = resolveShell("cmd", lp, ex, ge)
	if err != nil || r.Kind != shellCmd || r.FellBack {
		t.Fatalf("explicit cmd = %+v, %v", r, err)
	}
	// Nothing installed: friendly error.
	lp, ex, ge = fakeFinder(map[string]string{})
	if _, err = resolveShell("auto", lp, ex, ge); err == nil {
		t.Fatal("expected error when no shell exists")
	}
	// Known-path detection without PATH (pwsh installed but not on PATH).
	knownOnly := map[string]string{
		"__known_pwsh": `C:\Program Files\PowerShell\7\pwsh.exe`,
		"cmd.exe":      `C:\Windows\System32\cmd.exe`,
	}
	lp, ex, ge = fakeFinder(knownOnly)
	r, err = resolveShell("auto", lp, ex, ge)
	if err != nil || r.Kind != shellPwsh ||
		r.Exe != `C:\Program Files\PowerShell\7\pwsh.exe` {
		t.Fatalf("known-path pwsh = %+v, %v", r, err)
	}
}

func TestResolveTerminalDir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "專案 資料夾")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "簡報 v2.pptx")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveTerminalDir(sub); err != nil || got != sub {
		t.Errorf("dir = %q, %v", got, err)
	}
	if got, err := resolveTerminalDir(file); err != nil || got != sub {
		t.Errorf("file -> parent = %q, %v", got, err)
	}
	for _, bad := range []string{"", "  ", thisPCPath, filepath.Join(dir, "不存在")} {
		if _, err := resolveTerminalDir(bad); err == nil {
			t.Errorf("resolveTerminalDir(%q) should fail", bad)
		}
	}
}

func TestOpenTerminalOpValidation(t *testing.T) {
	// Invalid target fails before any launch attempt, on every platform.
	res := decodeOp(t, openTerminalOp(thisPCPath, "auto", false))
	if res["ok"] != false {
		t.Fatalf("::pc should fail: %v", res)
	}
	res = decodeOp(t, openTerminalOp(filepath.Join(t.TempDir(), "nope"), "auto", true))
	if res["ok"] != false {
		t.Fatalf("missing path should fail: %v", res)
	}
}
