// family_unix.go: a program and what it starts, ended together, on Unix
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package procs

import (
	"os/exec"
	"syscall"
)

// Family is a program and whatever it starts: a process group.
type Family struct{ cmd *exec.Cmd }

// NewFamily is cmd, not started yet, made with exec.CommandContext: when
// its context ends, all of its family does.
func NewFamily(cmd *exec.Cmd) *Family {
	f := &Family{cmd}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return f
}

// Start starts the program.
func (f *Family) Start() error { return f.cmd.Start() }

// End ends what is left of the family, the program too if it still runs.
// Once: later its number may be another's.
func (f *Family) End() {
	if f.cmd.Process != nil {
		_ = syscall.Kill(-f.cmd.Process.Pid, syscall.SIGKILL)
	}
}
