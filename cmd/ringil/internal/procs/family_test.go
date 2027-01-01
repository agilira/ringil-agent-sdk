// family_test.go: what a program started ends with it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// familyOf starts a shell doing what, and answers what tells its end: all
// of its family hold what they write to. (A pid would not tell: in a
// container with no init, what ended stays listed.)
func familyOf(t *testing.T, ctx context.Context, what string) (cmd *exec.Cmd, f *Family, ended func(time.Duration) bool) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(ctx, shell[0], append(shell[1:], what)...) // #nosec G204 -- the test's own
	cmd.Stdout = w
	f = NewFamily(cmd)
	err = f.Start()
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	started, over := heard(r)
	if !within(started, 10*time.Second) {
		f.End()
		t.Fatal("not started")
	}
	ended = func(wait time.Duration) bool { return within(over, wait) }
	if ended(100 * time.Millisecond) {
		t.Fatal("ended by itself: nothing is tried here")
	}
	return cmd, f, ended
}

// heard tells when r says it started, and when nobody writes to it any more.
func heard(r *os.File) (started, over chan struct{}) {
	started, over = make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		defer func() { _ = r.Close() }()
		for out := bufio.NewScanner(r); out.Scan(); {
			if strings.Contains(out.Text(), "started") {
				close(started)
			}
		}
	}()
	return started, over
}

func within(done chan struct{}, wait time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

func TestFamilyEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd, f, ended := familyOf(t, ctx, waits)
	defer f.End()
	cancel()
	if !ended(10 * time.Second) {
		t.Error("what it started is still there")
	}
	if err := cmd.Wait(); err == nil {
		t.Error("it ended well")
	}
}

func TestFamilyEnded(t *testing.T) {
	cmd, f, ended := familyOf(t, t.Context(), waits)
	f.End()
	if !ended(10 * time.Second) {
		t.Error("what it started is still there")
	}
	_ = cmd.Wait()
}

// A program that ended leaves nobody behind.
func TestFamilyLeftBehind(t *testing.T) {
	cmd, f, ended := familyOf(t, t.Context(), leaves)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if ended(100 * time.Millisecond) {
		t.Fatal("ended with it: nothing is tried here")
	}
	f.End()
	if !ended(10 * time.Second) {
		t.Error("what it left is still there")
	}
}

// What is not there does not start, and its end is no harm.
func TestFamilyNotStarted(t *testing.T) {
	f := NewFamily(exec.CommandContext(t.Context(), "/none/of/this"))
	if f.Start() == nil {
		t.Error("started")
	}
	f.End()
}
