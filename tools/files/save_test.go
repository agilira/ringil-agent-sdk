// save_test.go: a new file made by a tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/go-errors"
)

// A file saved never replaces another: the second of a name is -2; one
// outside the grant, or excluded, is refused.
func TestSaveNew(t *testing.T) {
	dir := t.TempDir()
	w, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, err := w.SaveNew(ctx, "menu/cover.png", []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.SaveNew(ctx, "menu/cover.png", []byte("two"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first) != "cover.png" || filepath.Base(second) != "cover-2.png" {
		t.Fatalf("%s %s", first, second)
	}
	takenByDir(t, w, dir)
	if data, _ := os.ReadFile(first); string(data) != "one" {
		t.Fatalf("the first was replaced: %q", data)
	}
	refusedSaves(t, w)
}

// takenByDir: a directory of the name takes it, the next is used.
func takenByDir(t *testing.T, w Workspace, dir string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, "menu", "cover-3.png"), 0o750); err != nil {
		t.Fatal(err)
	}
	third, err := w.SaveNew(context.Background(), "menu/cover.png", []byte("three"))
	if err != nil || filepath.Base(third) != "cover-4.png" {
		t.Fatalf("%s %v", third, err)
	}
}

// refusedSaves: outside the grant, excluded, empty.
func refusedSaves(t *testing.T, w Workspace) {
	t.Helper()
	ctx := context.Background()
	outside := filepath.Join(t.TempDir(), "x.png")
	if _, err := w.SaveNew(ctx, outside, []byte("x")); !errors.HasCode(err, ErrOutside) {
		t.Errorf("outside: %v", err)
	}
	if _, err := w.SaveNew(ctx, ".env", []byte("x")); err == nil {
		t.Error("an excluded file saved")
	}
	if _, err := w.SaveNew(ctx, "empty.png", nil); !errors.HasCode(err, ErrInput) {
		t.Errorf("empty: %v", err)
	}
	if err := w.CanSave(ctx, "notmade/cover.png"); err != nil {
		t.Errorf("CanSave valid: %v", err)
	}
	if err := w.CanSave(ctx, outside); !errors.HasCode(err, ErrOutside) {
		t.Errorf("CanSave outside: %v", err)
	}
	if err := w.CanSave(ctx, ".env"); err == nil {
		t.Error("CanSave excluded should fail")
	}
}

// CanSave validates without creating missing directories.
func TestCanSaveLeavesNoDirs(t *testing.T) {
	dir := t.TempDir()
	w, err := New(Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.CanSave(context.Background(), "notmade/cover.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notmade")); !os.IsNotExist(err) {
		t.Fatalf("CanSave created directory: %v", err)
	}
}
