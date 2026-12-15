// appgallerymade_test.go: the media made before, put in the gallery once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Done once, marked: not again; failed or cut short, not marked: again
// at the next start.
func TestKeepMadeOnce(t *testing.T) {
	c := newCLI(nil, io.Discard, io.Discard)
	dir := t.TempDir()
	c.dataDir = func() (string, error) { return dir, nil }
	if err := os.MkdirAll(filepath.Join(dir, "gallery"), 0o700); err != nil {
		t.Fatal(err)
	}
	runs := 0
	keep := func(err error) func(context.Context) error {
		return func(context.Context) error { runs++; return err }
	}
	c.keepMadeOnce(context.Background(), keep(errors.New("full")))()
	c.keepMadeOnce(context.Background(), keep(context.Canceled))()
	c.keepMadeOnce(context.Background(), keep(nil))()
	c.keepMadeOnce(context.Background(), keep(nil))()
	if runs != 3 {
		t.Errorf("ran %d times, want 3 (failed, cut short, done)", runs)
	}
}
