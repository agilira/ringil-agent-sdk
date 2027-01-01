// procs_unix_test.go: what a program started ends with it, or outlives us
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package procs

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

// What a shell does here: start a program and wait for it, or leave it.
var (
	shell  = []string{"sh", "-c"}
	waits  = "sleep 30 & echo started; wait"
	leaves = "sleep 30 & echo started"
)

// Detached is a session of its own: closing the terminal does not end it.
func TestStartDetached(t *testing.T) {
	cmd, err := StartDetached(exec.Command("sleep", "60"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if sid, err := unix.Getsid(cmd.Process.Pid); err != nil || sid != cmd.Process.Pid {
		t.Errorf("session %d of %d: %v", sid, cmd.Process.Pid, err)
	}
	if _, err := StartDetached(exec.Command("/none/of/this")); err == nil {
		t.Error("a program that is not there started")
	}
}
