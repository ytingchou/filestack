package main

// Quick terminal launch (v0.3.1): open PowerShell (or the user's preferred
// shell) in a folder, VSCode-style. Pure logic lives here so quoting and
// shell-selection fallback are unit-testable on Linux; the actual process
// launch is in terminal_windows.go / terminal_other.go.
//
// Safety: the working directory is handed to the OS as the process working
// directory (Cmd.Dir / ShellExecute lpDirectory), never interpolated into a
// `cd` command, so spaces, Chinese characters, apostrophes, brackets and
// shell metacharacters in folder names cannot break out. The one exception
// is admin (runas) PowerShell/cmd, where Windows ignores lpDirectory for
// the elevated process — there we pass an explicit Set-Location / cd /d
// with proper quoting for that shell.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Shell preference values stored in settings.terminalShell.
const (
	shellAuto       = "auto"       // PowerShell 7 if present, else 5.1
	shellPwsh       = "pwsh"       // PowerShell 7
	shellPowerShell = "powershell" // Windows PowerShell 5.1
	shellWT         = "wt"         // Windows Terminal, new tab
	shellCmd        = "cmd"        // Command Prompt
)

func normalizeShellPref(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case shellPwsh, shellPowerShell, shellWT, shellCmd:
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return shellAuto
	}
}

func shellLabel(kind string) string {
	switch kind {
	case shellPwsh:
		return "PowerShell 7"
	case shellPowerShell:
		return "Windows PowerShell"
	case shellWT:
		return "Windows Terminal"
	case shellCmd:
		return "命令提示字元"
	default:
		return "PowerShell"
	}
}

// shellCandidate describes how to find one shell executable.
type shellCandidate struct {
	kind       string
	exeName    string   // looked up on PATH
	knownPaths []string // %VAR% templates checked when PATH lookup fails
}

func shellCandidates() []shellCandidate {
	return []shellCandidate{
		{shellPwsh, "pwsh.exe", []string{
			`%ProgramFiles%\PowerShell\7\pwsh.exe`,
			`%ProgramFiles%\PowerShell\7-preview\pwsh.exe`,
			`%LOCALAPPDATA%\Microsoft\WindowsApps\pwsh.exe`,
		}},
		{shellPowerShell, "powershell.exe", []string{
			`%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe`,
		}},
		{shellWT, "wt.exe", []string{
			`%LOCALAPPDATA%\Microsoft\WindowsApps\wt.exe`,
		}},
		{shellCmd, "cmd.exe", []string{
			`%SystemRoot%\System32\cmd.exe`,
		}},
	}
}

// expandWinEnv expands %NAME% references using getenv (os.ExpandEnv only
// understands $NAME). Unknown variables are left as-is.
func expandWinEnv(s string, getenv func(string) string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			b.WriteString(s)
			return b.String()
		}
		name := s[i+1 : i+1+j]
		if v := getenv(name); v != "" {
			b.WriteString(s[:i])
			b.WriteString(v)
		} else {
			b.WriteString(s[:i+1+j+1])
		}
		s = s[i+1+j+1:]
	}
}

// findShell locates one candidate: PATH first, then known install paths.
func findShell(c shellCandidate, lookPath func(string) (string, error),
	exists func(string) bool, getenv func(string) string) (string, bool) {
	if p, err := lookPath(c.exeName); err == nil && p != "" {
		return p, true
	}
	for _, tpl := range c.knownPaths {
		p := expandWinEnv(tpl, getenv)
		if !strings.Contains(p, "%") && exists(p) {
			return p, true
		}
	}
	return "", false
}

// shellFallbackChain lists kinds to try, in order, for a preference.
func shellFallbackChain(pref string) []string {
	switch normalizeShellPref(pref) {
	case shellPwsh:
		return []string{shellPwsh, shellPowerShell, shellCmd}
	case shellWT:
		return []string{shellWT, shellPwsh, shellPowerShell, shellCmd}
	case shellPowerShell:
		return []string{shellPowerShell, shellCmd}
	case shellCmd:
		return []string{shellCmd}
	default: // auto: PowerShell 7, then Windows PowerShell, then cmd
		return []string{shellPwsh, shellPowerShell, shellCmd}
	}
}

type resolvedShell struct {
	Kind     string
	Exe      string
	FellBack bool   // resolved kind differs from what the user asked for
	Note     string // user-facing explanation when FellBack
}

// resolveShell picks the shell to launch. For "auto", either PowerShell
// counts as success; falling through to cmd is reported as a fallback.
func resolveShell(pref string, lookPath func(string) (string, error),
	exists func(string) bool, getenv func(string) string) (resolvedShell, error) {
	pref = normalizeShellPref(pref)
	byKind := map[string]shellCandidate{}
	for _, c := range shellCandidates() {
		byKind[c.kind] = c
	}
	for _, kind := range shellFallbackChain(pref) {
		if exe, ok := findShell(byKind[kind], lookPath, exists, getenv); ok {
			r := resolvedShell{Kind: kind, Exe: exe}
			switch {
			case pref == shellAuto && kind == shellCmd:
				r.FellBack = true
				r.Note = "找不到 PowerShell，改用命令提示字元開啟"
			case pref != shellAuto && kind != pref:
				r.FellBack = true
				r.Note = fmt.Sprintf("找不到 %s，改用 %s 開啟",
					shellLabel(pref), shellLabel(kind))
			}
			return r, nil
		}
	}
	return resolvedShell{}, fmt.Errorf("找不到可用的終端機程式（PowerShell / cmd 都不在）")
}

// quoteWindowsArg quotes one argument for a Windows command line using the
// standard CommandLineToArgvW rules.
func quoteWindowsArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			backslashes++
		case '"':
			b.WriteString(strings.Repeat("\\", backslashes*2+1))
			b.WriteByte('"')
			backslashes = 0
		default:
			b.WriteString(strings.Repeat("\\", backslashes))
			backslashes = 0
			b.WriteByte(s[i])
		}
	}
	b.WriteString(strings.Repeat("\\", backslashes*2))
	b.WriteByte('"')
	return b.String()
}

// psSingleQuote wraps s in PowerShell single quotes (” escapes a quote).
// Inside single quotes PowerShell treats $, `, &, ; etc. literally.
func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// psCdCommand is the copyable `cd '<path>'` command for an existing
// PowerShell session.
func psCdCommand(dir string) string {
	return "cd " + psSingleQuote(dir)
}

// terminalArgs returns argv (without exe) for a non-admin launch via
// exec.Command, where the working directory is set via Cmd.Dir. Only
// Windows Terminal needs the directory as an argument (-d), and argv
// slices need no quoting.
func terminalArgs(kind, dir string) []string {
	switch kind {
	case shellPwsh, shellPowerShell:
		return []string{"-NoLogo"}
	case shellWT:
		return []string{"-w", "0", "nt", "-d", dir}
	default: // cmd
		return nil
	}
}

// terminalParams builds the lpParameters string for ShellExecute (admin
// launch). Windows ignores lpDirectory for elevated console processes, so
// PowerShell/cmd get an explicit, properly quoted cd; Windows Terminal
// takes -d. Non-admin launches never use this (Cmd.Dir instead).
func terminalParams(kind, dir string, admin bool) string {
	switch kind {
	case shellWT:
		return "-w 0 nt -d " + quoteWindowsArg(dir)
	case shellPwsh, shellPowerShell:
		if admin {
			cmd := "Set-Location -LiteralPath " + psSingleQuote(dir)
			return "-NoLogo -NoExit -Command " + quoteWindowsArg(cmd)
		}
		return "-NoLogo"
	case shellCmd:
		if admin {
			// cmd.exe parses its own command line; a quoted path keeps
			// spaces and & literal. Windows filenames cannot contain ".
			return "/K cd /d " + quoteWindowsArg(dir)
		}
		return ""
	default:
		return ""
	}
}

// resolveTerminalDir validates the target: a file opens in its parent
// folder, a folder opens in itself, anything else is a friendly error.
func resolveTerminalDir(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || path == thisPCPath {
		return "", fmt.Errorf("請先進入一個資料夾，再開啟 PowerShell")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("找不到這個位置，可能已被移動或刪除：%s", path)
	}
	if !info.IsDir() {
		return filepath.Dir(path), nil
	}
	return path, nil
}

// openTerminalOp is the fsOpenTerminal binding: validate, resolve the
// shell (with fallback), then launch detached via the platform launcher.
func openTerminalOp(path, pref string, admin bool) string {
	dir, err := resolveTerminalDir(path)
	if err != nil {
		return errJSON("%s", err.Error())
	}
	shell, err := resolveShell(pref, exec.LookPath,
		func(p string) bool {
			st, err := os.Stat(p)
			return err == nil && !st.IsDir()
		}, os.Getenv)
	if err != nil {
		return errJSON("%s", err.Error())
	}
	res := launchTerminal(shell, dir, admin)
	if !res.ok {
		out := map[string]interface{}{"ok": false, "error": res.err}
		if res.cancelled {
			out["cancelled"] = true
		}
		return okJSON(out)
	}
	return okJSON(map[string]interface{}{
		"ok": true, "shell": shell.Kind, "shellLabel": shellLabel(shell.Kind),
		"exe": shell.Exe, "dir": dir, "admin": admin,
		"fallback": shell.FellBack, "note": shell.Note,
	})
}

type launchResult struct {
	ok        bool
	cancelled bool // user dismissed the UAC prompt — not an error
	err       string
}
