// procs_unix_test.go: what a program started ends with it, or outlives us
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package procs

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// parent starts a program that starts another and waits for it, and
// answers what ends once both have: they hold what they write to. (A pid
// would not tell: in a container with no init, what ended stays listed.)
func parent(t *testing.T, cmd *exec.Cmd) (ended func() bool) {
	t.Helper()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(out)
	if line, err := r.ReadString('\n'); err != nil || line != "started\n" {
		t.Fatal(line, err)
	}
	over := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, r); close(over) }()
	return func() bool {
		select {
		case <-over:
			return true
		case <-time.After(10 * time.Second):
			return false
		}
	}
}

const starts = "sleep 30 & echo started; wait"

func TestGroupEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", starts)
	Group(cmd)
	ended := parent(t, cmd)
	cancel()
	if !ended() {
		t.Error("what it started is still there")
	}
	_ = cmd.Wait()
}

func TestEndGroup(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", starts)
	Group(cmd)
	EndGroup(cmd) // not started: nothing to end
	ended := parent(t, cmd)
	EndGroup(cmd)
	if !ended() {
		t.Error("what it started is still there")
	}
	_ = cmd.Wait()
}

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
