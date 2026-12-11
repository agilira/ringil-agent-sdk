// audit_unix_test.go: FIFO regression, Unix only
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package files

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Finding 2: grep on a FIFO blocked forever.
func TestFifoDoesNotHang(t *testing.T) {
	dir := tree(t, map[string]string{})
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	symlink(t, "pipe", filepath.Join(dir, "lnk"))
	r := open(t, Config{Dirs: []string{dir}})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, p := range []string{"pipe", "lnk"} {
			failCall(t, r, "grep", map[string]any{"pattern": "x", "path": p}, ErrInput)
			failCall(t, r, "read_file", map[string]any{"path": p}, ErrInput)
		}
		mustCall(t, r, "grep", map[string]any{"pattern": "x"})
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a tool blocked on a FIFO")
	}
}

// 11/12: an own folder made after the tools start, under a link, is
// still theirs (the backups, made at the first import).
func TestOwnFolderMadeLaterUnderALink(t *testing.T) {
	home := t.TempDir()
	real := filepath.Join(home, "real")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "data")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	ws, err := New(Config{Dirs: []string{home}, Own: []string{filepath.Join(link, "backups")}})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(real, "backups", "state.tar.gz")
	if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.ReadFile(context.Background(), backup, 10); err == nil {
		t.Error("an own folder made later read by its real path")
	}
}
