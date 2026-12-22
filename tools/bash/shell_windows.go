// shell_windows.go: the shell commands run in, on Windows: PowerShell 5.1
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package bash

import (
	"context"
	"crypto/rand"
	_ "embed"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// Windows PowerShell 5.1 is in every Windows since 10: nothing to install.
const (
	shellName   = "PowerShell"
	privateHome = false
	placeable   = false
	proxied     = false
	shellNotes  = "In the sandbox git does not start, nor do programs that open the NUL device, nor another powershell or Start-Job, and programs installed " +
		"in the user's own folders are not seen: those need unsandboxed. In cmd /c leave out >nul, and use PowerShell's commands for dir, xcopy and where. "
)

func platformSandbox() (sandbox.Sandbox, error) { return sandbox.New() }

// noSandbox says why commands cannot run in the sandbox in dir: to grant a
// folder there is to change the permissions of all it holds, never done
// to those of ungrantable, nor to one in AppData, other programs' own.
func noSandbox(dir string) error {
	if ungrantable(dir) || slices.ContainsFunc(envPaths("APPDATA", "LOCALAPPDATA"), func(p string) bool { return within(strings.ToLower(dir), p) }) {
		return errors.New(sandbox.ErrUnavailable, "this folder is not one the sandbox can grant: "+dir)
	}
	return nil
}

// ungrantable: dir is a whole disk, the system's, or one that holds the
// home or its AppData, or one of keys: never shown to the sandbox, not even
// to read. One in AppData can be, when the program names it: ringil keeps
// there what the user sent in a chat.
func ungrantable(dir string) bool {
	low := strings.ToLower(dir)
	in := func(p string) bool { return within(low, p) }
	holds := func(p string) bool { return within(p, low) }
	system := envPaths("SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData")
	var keys []string
	for _, home := range envPaths("USERPROFILE") {
		for _, dot := range []string{".ssh", ".aws", ".gnupg", ".kube", ".azure", ".config"} {
			keys = append(keys, filepath.Join(home, dot))
		}
	}
	return filepath.Dir(dir) == dir || slices.ContainsFunc(append(system, keys...), in) ||
		slices.ContainsFunc(append(system, envPaths("USERPROFILE", "APPDATA", "LOCALAPPDATA")...), holds)
}

// envPaths are the folders these variables name, lowercase, those set.
func envPaths(names ...string) []string {
	var out []string
	for _, n := range names {
		if p := os.Getenv(n); p != "" {
			out = append(out, strings.ToLower(p))
		}
	}
	return out
}

func dangers(command string) []string { return DangerousPowerShell(command) }

//go:embed shell_windows.ps1
var shellScript string

// powershell is the system's own PowerShell, never one the PATH finds.
func powershell() string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = `C:\Windows\System32`
	}
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe")
}

// shellLine is PowerShell running shellScript, which reads the command from
// standard input: whole, whatever its length and quotes. root, in the
// sandbox, is the working directory, and start where in it to begin;
// file is where the script puts the command, in the temporary directory.
func shellLine(root, start, file string) []string {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(shellScript, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			lines = append(lines, l)
		}
	}
	script := strings.NewReplacer("@ROOT@", psQuote(root), "@START@", psQuote(start), "@FILE@", psQuote(file)).Replace(strings.Join(lines, "\n"))
	return []string{powershell(), "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script}
}

// psQuote is s as a PowerShell string: every quote it takes for one doubled.
func psQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if isPSSingle(r) {
			b.WriteRune(r)
		}
		b.WriteRune(r)
	}
	b.WriteByte('\'')
	return b.String()
}

// shellArgv runs command in the sandbox.
func shellArgv(command, dir, start string) ([]string, io.Reader) {
	rel, err := filepath.Rel(dir, start)
	if err != nil || rel == "." {
		rel = ""
	}
	return shellLine(dir, rel, "ringil-command.ps1"), strings.NewReader(command)
}

// systemPath: d is among the system's own programs, which Windows opens to
// every sandbox.
func systemPath(d string) bool {
	return slices.ContainsFunc(envPaths("SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"), func(p string) bool { return within(strings.ToLower(d), p) })
}

// hostShell is command in the user's PowerShell, and what to do once it
// ended: its file goes, even when it was stopped.
func hostShell(ctx context.Context, command string) (*exec.Cmd, func(), error) {
	file := "ringil-" + rand.Text() + ".ps1"
	line := shellLine("", "", file)
	cmd := exec.CommandContext(ctx, line[0], line[1:]...) // #nosec G204 -- the user approved this command
	cmd.Stdin = strings.NewReader(command)
	return cmd, func() { _ = os.Remove(filepath.Join(os.TempDir(), file)) }, nil
}

// runGroup runs the command, with no window, in a job of its own and, on
// cancel, ends the job: a command's children do not outlive it.
func runGroup(cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return agent.ToolError(ErrRun, "The command could not start: "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(job) }()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Cancel = func() error {
		_ = windows.TerminateJobObject(job, 1)
		return cmd.Process.Kill()
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// PowerShell is still starting: it has no children yet. Out of the job
	// (refused by a job it is in already) it is stopped alone.
	_ = cmd.Process.WithHandle(func(h uintptr) { _ = windows.AssignProcessToJobObject(job, windows.Handle(h)) })
	return cmd.Wait()
}

// shellDisk is a disk as shellScript names it.
var shellDisk = regexp.MustCompile(`Ringil([A-Z]):`)

// shellOutput is what a command printed in dir, its lines ended as
// everywhere else, and whole paths where shellScript's drives are.
func shellOutput(s, dir string) string {
	s = strings.NewReplacer("\r\n", "\n", `RingilIn:\`, strings.TrimSuffix(dir, `\`)+`\`, `RingilAt:\`, strings.TrimSuffix(filepath.Dir(dir), `\`)+`\`).Replace(s)
	return shellDisk.ReplaceAllString(s, "$1:")
}

// sandboxHint explains a failure the sandbox caused. PowerShell's error
// categories are the same in every language; the messages are not.
func sandboxHint(out string) string {
	switch {
	case strings.Contains(out, "'/dev/null'"):
		return "git does not start in the Windows sandbox: run it again with unsandboxed"
	case strings.Contains(out, "CommandNotFoundException"):
		return "the sandbox sees only programs of the system and of Program Files: one installed for the user alone needs unsandboxed"
	case strings.Contains(out, "PermissionDenied") || strings.Contains(out, "UnauthorizedAccess") || strings.Contains(out, "Access is denied") || strings.Contains(out, "Accesso negato"):
		return "a protected or secret file, or a path outside the working directory, is closed here (so is the NUL device of cmd's >nul); " +
			"change protected files with edit_file or write_file, which ask the user"
	}
	return ""
}
