// detach_windows.go: a background process with no console of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"os/exec"
	"syscall"
)

const (
	createNoWindow         = 0x08000000
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
)

// StartDetached starts cmd with a console of its own that has no window
// (CREATE_NO_WINDOW: what it starts, an MCP server, a bash command,
// inherits it, so no window opens for them either), in a group of its
// own, out of the terminal's job when the job allows it: closing the
// terminal does not stop it. It returns the command that started.
func StartDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	flags := uint32(createNoWindow | createNewProcessGroup)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags | createBreakawayFromJob}
	if err := cmd.Start(); err == nil {
		return cmd, nil
	}
	// a job that forbids breaking away refuses that start: a new one without
	again := exec.Command(cmd.Path, cmd.Args[1:]...) // #nosec G204 G702 -- the same command, started again without breaking away
	again.Dir, again.Env = cmd.Dir, cmd.Env
	again.Stdin, again.Stdout, again.Stderr = cmd.Stdin, cmd.Stdout, cmd.Stderr
	again.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
	return again, again.Start()
}

// hasConsole: this process has a console window (started from a terminal).
func hasConsole() bool {
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	return r != 0
}
