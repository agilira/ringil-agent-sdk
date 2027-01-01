// first_test.go: the programs a host puts first, before the computer's own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Each way is said as the sandbox takes it, on Windows with slashes, and those
// it does not see, or that are no folder's path, are left out: one alone would
// stop every command (CI 1/1: none ran on Windows).
func TestFirstPrograms(t *testing.T) {
	dir, own, other := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+"relative"+string(os.PathListSeparator)+other)
	tl := &tool{cfg: Config{Dir: dir, Read: []string{own}, First: []string{filepath.Join(own, "bin"), other}}}
	if err := tl.settle(); err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.ToSlash(filepath.Join(own, "bin")), filepath.ToSlash(filepath.Join(dir, "bin"))}; !slices.Equal(tl.path, want) {
		t.Errorf("%q, not %q", tl.path, want)
	}
}
