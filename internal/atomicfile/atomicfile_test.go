// atomicfile_test.go: writes in place and in subdirectories
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

// Audit 18/11: the temporary name of "dir/x" was ".dir/x-...", in a
// directory that does not exist, so nested files could not be written.
// Audit 19/12: the temporary name was the file's own and 18 bytes more,
// so a file of a name near the systems' bound (255 bytes) could not be
// written: the temporary name is short, whatever the file's.
func TestWriteALongName(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	name := strings.Repeat("c", 252) + ".md"
	if err := Write(root, name, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile(name); err != nil || string(got) != "x" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestWriteInSubdirectory(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Log(err)
		}
	}()
	if err := root.MkdirAll("a/b", 0o700); err != nil {
		t.Fatal(err)
	}
	// A name joined with filepath has \ on Windows (found 27/11: every
	// project.json failed there).
	for _, name := range []string{"top.md", "a/b/deep.md", filepath.Join("a", "b", "joined.md")} {
		writeRead(t, root, name)
	}
	entries, err := os.ReadDir(root.Name() + "/a/b")
	if err != nil || len(entries) != 2 {
		t.Fatalf("leftovers %v %v", entries, err)
	}
}

func writeRead(t *testing.T, root *os.Root, name string) {
	t.Helper()
	if err := Write(root, name, []byte("x")); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got, err := Read(root, name, 10); err != nil || string(got) != "x" {
		t.Fatalf("%s: %q %v", name, got, err)
	}
}

// OpenRegular opens a regular file, never a folder nor a link out of
// its root.
func TestOpenRegular(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(out, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(out, filepath.Join(dir, "l"))
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	f, err := OpenRegular(root, "a")
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	for _, name := range []string{"d", "l", "none"} {
		if f, err := OpenRegular(root, name); err == nil {
			_ = f.Close()
			t.Fatalf("%s opened", name)
		}
	}
}

// 11/12: a file written from a reader (a video kept in the gallery) is
// whole once there, and a reader that fails leaves nothing, not even its
// temporary file.
func TestWriteFrom(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := WriteFrom(root, "v.mp4", strings.NewReader("frames")); err != nil {
		t.Fatal(err)
	}
	if got, err := Read(root, "v.mp4", 10); err != nil || string(got) != "frames" {
		t.Fatalf("%q %v", got, err)
	}
	broken := io.MultiReader(strings.NewReader("half"), iotest.ErrReader(errors.New("cut")))
	if err := WriteFrom(root, "w.mp4", broken); err == nil {
		t.Fatal("a reader that failed was kept")
	}
	entries, err := os.ReadDir(root.Name())
	if err != nil || len(entries) != 1 {
		t.Fatalf("leftovers %v %v", entries, err)
	}
}
