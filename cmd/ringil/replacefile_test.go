// replacefile_test.go: a file written anew, and put back
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
)

// What was there comes back, and what was not goes.
func TestReplaceFileComesBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mine.md")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	undo, err := replaceFile(path, []byte("new"))
	if got, _ := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Fatalf("%q, %v", got, err)
	}
	undo()
	if got, _ := os.ReadFile(path); string(got) != "old" {
		t.Errorf("put back %q", got)
	}
	fresh := filepath.Join(t.TempDir(), "fresh")
	if undo, err = replaceFile(fresh, []byte("new")); err != nil {
		t.Fatal(err)
	}
	undo()
	if _, err := os.Lstat(fresh); !os.IsNotExist(err) {
		t.Errorf("left: %v", err)
	}
}

// 1/1: one that could not be read was replaced, and putting it back
// removed it: it is left as it is.
func TestReplaceFileLeavesWhatItCannotPutBack(t *testing.T) {
	long := strings.Repeat("x", configfile.MaxSize+1)
	path := filepath.Join(t.TempDir(), "mine.md")
	if err := os.WriteFile(path, []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceFile(path, []byte("new")); err == nil {
		t.Error("replaced")
	}
	if got, _ := os.ReadFile(path); string(got) != long {
		t.Errorf("%d bytes left", len(got))
	}
}
