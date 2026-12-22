// shell_unix.go: the shell commands run in, on Unix: bash
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package bash

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"syscall"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

const (
	shellName = "bash"
	// privateHome: the sandbox can place a home of its own.
	privateHome = true
	// placeable: the sandbox can show a path without touching it, and
	// elsewhere than where it is.
	placeable = true
	// proxied: the sandbox can reach the network through a proxy.
	proxied = true
	// shellNotes is what the model must know of the shell in the sandbox.
	shellNotes = ""
)

func platformSandbox() (sandbox.Sandbox, error) { return sandbox.Posix() }

// noSandbox says why commands cannot run in the sandbox in dir.
func noSandbox(string) error { return nil }

// ungrantable: the sandbox cannot show dir, not even to read.
func ungrantable(string) bool { return false }

func dangers(command string) []string { return Dangerous(command) }

// shellArgv runs command in the sandbox.
func shellArgv(command, _, _ string) ([]string, io.Reader) {
	return []string{"/bin/bash", "-c", command}, nil
}

// systemPath: d is among the system's own programs, which every sandbox sees.
func systemPath(d string) bool { return within(d, "/usr") || d == "/bin" || d == "/sbin" }

// hostShell is command in the user's shell, and what to do once it ended.
func hostShell(ctx context.Context, command string) (*exec.Cmd, func(), error) {
	shell, err := exec.LookPath("bash")
	if err != nil {
		return nil, nil, agent.ToolError(ErrRun, "There is no bash on this machine.")
	}
	return exec.CommandContext(ctx, shell, "-c", command), func() {}, nil // #nosec G204 -- the user approved this command
}

// runGroup runs the command in its own process group and, on cancel, kills
// the group: a command's background children do not outlive it.
func runGroup(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return cmd.Run()
}

func shellOutput(s, _ string) string { return s }

// sandboxHint explains a failure the sandbox caused.
func sandboxHint(out string) string {
	if strings.Contains(out, "Read-only file system") || strings.Contains(out, "Operation not permitted") {
		return "a protected file or a path outside the working directory is read-only here; " +
			"change protected files with edit_file or write_file, which ask the user"
	}
	return ""
}
