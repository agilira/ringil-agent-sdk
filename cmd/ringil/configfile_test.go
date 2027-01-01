// configfile_test.go: the user's settings files, read and written safely
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agilira/argus"
)

// fileOf is a file of body and mode in a folder of its own.
func fileOf(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadPrivate(t *testing.T) {
	full := strings.Repeat("x", maxPrivate)
	for _, body := range []string{"", "a: 1\n", full} {
		if got, err := readPrivate(fileOf(t, body, 0o600)); err != nil || string(got) != body {
			t.Errorf("%d bytes: %d, %v", len(body), len(got), err)
		}
	}
	if got, err := readPrivate(fileOf(t, full+"x", 0o600)); err == nil || got != nil {
		t.Errorf("too long: %d bytes, %v", len(got), err)
	}
	if _, err := readPrivate(filepath.Join(t.TempDir(), "none")); !os.IsNotExist(err) {
		t.Errorf("none: %v", err)
	}
	if _, err := readPrivate(filepath.Join(t.TempDir(), "none", "none")); !os.IsNotExist(err) {
		t.Errorf("no folder: %v", err)
	}
	if _, err := readPrivate(t.TempDir()); err == nil {
		t.Error("a folder was read")
	}
}

// A file others can write, or a link, is not read.
func TestSecurityReadPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such mode bits on Windows")
	}
	if _, err := readPrivate(fileOf(t, "a: 1\n", 0o602)); err == nil {
		t.Error("a file others can write was read")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(fileOf(t, "a: 1\n", 0o600), link); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(link); err == nil {
		t.Error("a link was followed")
	}
}

// What was there comes back, and what was not goes.
func TestReplaceFileComesBack(t *testing.T) {
	path := fileOf(t, "old", 0o600)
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
	long := strings.Repeat("x", maxPrivate+1)
	path := fileOf(t, long, 0o600)
	if _, err := replaceFile(path, []byte("new")); err == nil {
		t.Error("replaced")
	}
	if got, _ := os.ReadFile(path); string(got) != long {
		t.Errorf("%d bytes left", len(got))
	}
}

// edited applies change to a file of body, and is the file after it.
func edited(t *testing.T, body string, change func(*edit)) (string, error) {
	t.Helper()
	path := fileOf(t, body, 0o600)
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := &edit{w: w}
	change(e)
	if e.err != nil {
		return "", e.err
	}
	if err := w.WriteConfig(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got), nil
}

func TestEdit(t *testing.T) {
	got, err := edited(t, "# mine\na: 1\nb: 2\ns:\n  old: x\n  stays: y\n", func(e *edit) {
		e.set("a", 3)
		e.set("b", nil)
		e.set("none", "")
		e.merge("s", "old", "", "new", "z")
	})
	if err != nil || got != "# mine\na: 3\ns:\n  stays: y\n  new: z\n" {
		t.Errorf("%q, %v", got, err)
	}
}

// A value argus cannot take out is an error, and the first one stays.
func TestEditSaysWhatItCannotRemove(t *testing.T) {
	_, err := edited(t, "base: &b {k: 1}\ns:\n  <<: *b\n", func(e *edit) {
		e.set("s.k", nil)
		e.set("other", 1)
	})
	if err == nil || !strings.Contains(err.Error(), "s.k is an alias or merged") {
		t.Errorf("%v", err)
	}
}

// No file has no backup, and a folder is an error.
func TestKeepBackupOfNothing(t *testing.T) {
	dir := t.TempDir()
	if err := keepBackup(filepath.Join(dir, "none")); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	if err := keepBackup(dir); err == nil {
		t.Error("a folder was kept")
	}
}
