// detach_other.go: a background serve in a session of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package procs

import (
	"os/exec"
	"syscall"
)

// StartDetached starts cmd in a session of its own: closing the terminal
// (its hang-up) does not stop it.
func StartDetached(cmd *exec.Cmd) (*exec.Cmd, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, cmd.Start()
}
