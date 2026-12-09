// freedesktop_test.go: the freedesktop.org trash
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix && !darwin

package trash

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// trashHere keeps a test's trash in a folder of its own.
func trashHere(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	return filepath.Join(data, "Trash")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The file goes to files/, with what it was in info/, so that a file
// manager puts it back; a second of the same name takes the next one.
func TestMoveKeepsWhereItWas(t *testing.T) {
	trash, dir := trashHere(t), t.TempDir()
	for _, content := range []string{"one", "two"} {
		file := filepath.Join(dir, "menu di natale.html")
		write(t, file, content)
		if err := Move(file); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{"menu di natale.html": "one", "menu di natale.2.html": "two"} {
		got, err := os.ReadFile(filepath.Join(trash, "files", name))
		if err != nil || string(got) != content {
			t.Fatalf("%s: %q %v", name, got, err)
		}
		info, err := os.ReadFile(filepath.Join(trash, "info", name+".trashinfo"))
		want := "Path=" + strings.ReplaceAll(filepath.Join(dir, "menu di natale.html"), " ", "%20") + "\n"
		if err != nil || !strings.HasPrefix(string(info), "[Trash Info]\n") || !strings.Contains(string(info), want) {
			t.Fatalf("%s info: %q %v", name, info, err)
		}
	}
}

// A dotfile is all name: the second is ".env.2", not ".2.env".
func TestMoveDotfile(t *testing.T) {
	trash, dir := trashHere(t), t.TempDir()
	for range 2 {
		write(t, filepath.Join(dir, ".env"), "x")
		if err := Move(filepath.Join(dir, ".env")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(trash, "files", ".env.2")); err != nil {
		t.Fatal(err)
	}
}

// A link goes itself; what it leads to stays.
func TestMoveLink(t *testing.T) {
	trash, dir := trashHere(t), t.TempDir()
	target := filepath.Join(dir, "real.txt")
	write(t, target, "kept")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Move(link); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("the target went with the link")
	}
	if fi, err := os.Lstat(filepath.Join(trash, "files", "link.txt")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%v %v", fi, err)
	}
}

// A file that cannot move leaves no info behind.
func TestMoveFailedLeavesNoInfo(t *testing.T) {
	trash := trashHere(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x")
	if err := os.Chmod(dir, 0o500); err != nil { // the file cannot leave
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if os.Getuid() == 0 {
		t.Skip("root moves it anyway")
	}
	if err := Move(filepath.Join(dir, "a.txt")); err == nil {
		t.Fatal("moved")
	}
	left, _ := os.ReadDir(filepath.Join(trash, "info"))
	if len(left) != 0 {
		t.Fatalf("info left: %v", left)
	}
}

// A trash folder is taken only when it is the user's own: not a link,
// written by no one else.
func TestOwnDir(t *testing.T) {
	dir := t.TempDir()
	if err := ownDir(filepath.Join(dir, "new")); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(dir, "shared")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shared, 0o777); err != nil {
		t.Fatal(err)
	}
	if ownDir(shared) == nil {
		t.Fatal("a folder others write taken")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "new"), link); err != nil {
		t.Fatal(err)
	}
	if ownDir(link) == nil {
		t.Fatal("a link taken")
	}
}

// The info is three lines in its format, the date in local time.
func TestTrashInfo(t *testing.T) {
	at := time.Date(2026, 12, 9, 18, 30, 5, 0, time.Local)
	got := trashInfo("/home/a/b c/ü.md", at)
	want := "[Trash Info]\nPath=/home/a/b%20c/%C3%BC.md\nDeletionDate=2026-12-09T18:30:05\n"
	if got != want {
		t.Fatalf("%q", got)
	}
}

// topDir stops at the disk's top: here, the root, all on one disk or
// not, is never passed.
func TestTopDir(t *testing.T) {
	top, err := topDir(filepath.Join(t.TempDir(), "x"))
	if err != nil || !filepath.IsAbs(top) {
		t.Fatalf("%q %v", top, err)
	}
}
