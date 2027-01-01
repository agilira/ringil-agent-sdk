// configfile_test.go: the user's settings files, read and written safely
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package configfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	full := strings.Repeat("x", MaxSize)
	for _, body := range []string{"", "a: 1\n", full} {
		if got, err := ReadPrivate(fileOf(t, body, 0o600)); err != nil || string(got) != body {
			t.Errorf("%d bytes: %d, %v", len(body), len(got), err)
		}
	}
	if got, err := ReadPrivate(fileOf(t, full+"x", 0o600)); err == nil || got != nil {
		t.Errorf("too long: %d bytes, %v", len(got), err)
	}
	if _, err := ReadPrivate(filepath.Join(t.TempDir(), "none")); !os.IsNotExist(err) {
		t.Errorf("none: %v", err)
	}
	if _, err := ReadPrivate(filepath.Join(t.TempDir(), "none", "none")); !os.IsNotExist(err) {
		t.Errorf("no folder: %v", err)
	}
	if _, err := ReadPrivate(t.TempDir()); err == nil {
		t.Error("a folder was read")
	}
}

// A file others can write is not read, nor a link out of its folder.
func TestSecurityReadPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such mode bits on Windows")
	}
	if _, err := ReadPrivate(fileOf(t, "a: 1\n", 0o602)); err == nil {
		t.Error("a file others can write was read")
	}
	path := fileOf(t, "a: 1\n", 0o600)
	for to, read := range map[string]bool{fileOf(t, "a: 1\n", 0o600): false, filepath.Base(path): true} {
		link := filepath.Join(filepath.Dir(path), "link")
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadPrivate(link); (err == nil) != read {
			t.Errorf("a link to %s: %v", to, err)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// edited applies change to a file of body, and is the file after it.
func edited(t *testing.T, body string, change func(*Edit)) (string, error) {
	t.Helper()
	path := fileOf(t, body, 0o600)
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := &Edit{W: w}
	change(e)
	if e.Err != nil {
		return "", e.Err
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
	got, err := edited(t, "# mine\na: 1\nb: 2\ns:\n  old: x\n  stays: y\n", func(e *Edit) {
		e.Set("a", 3)
		e.Set("b", nil)
		e.Set("none", "")
		e.Merge("s", "old", "", "new", "z")
	})
	if err != nil || got != "# mine\na: 3\ns:\n  stays: y\n  new: z\n" {
		t.Errorf("%q, %v", got, err)
	}
}

// A section goes when nothing is left in it, and only then.
func TestDropEmpty(t *testing.T) {
	got, err := edited(t, "s: {a: 1}\nfull: {a: 1}\nx: 1\n", func(e *Edit) {
		e.Set("s.a", nil)
		for _, k := range []string{"s", "full", "x", "none"} {
			e.DropEmpty(k)
		}
	})
	if err != nil || got != "full: {a: 1}\nx: 1\n" {
		t.Errorf("%q, %v", got, err)
	}
}

// A value argus cannot take out is an error, and the first one stays.
func TestEditSaysWhatItCannotRemove(t *testing.T) {
	_, err := edited(t, "base: &b {k: 1}\ns:\n  <<: *b\n", func(e *Edit) {
		e.Set("s.k", nil)
		e.Set("other", 1)
	})
	if err == nil || !strings.Contains(err.Error(), "s.k is an alias or merged") {
		t.Errorf("%v", err)
	}
}

// No file has no backup, and a folder is an error.
func TestKeepBackupOfNothing(t *testing.T) {
	dir := t.TempDir()
	if err := KeepBackup(filepath.Join(dir, "none")); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	if err := KeepBackup(dir); err == nil {
		t.Error("a folder was kept")
	}
}

// Audit 27/11: the backup's name was the second's, written through
// whatever was there. Each is new, of its own name, private, and a link
// planted under the old name is left alone.
func TestKeepBackupIsNewEachTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ringil.yaml")
	if err := os.WriteFile(path, []byte("model: m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "elsewhere")
	if err := os.Symlink(target, path+".bak-"+time.Now().Format("20060102-150405")); err != nil {
		t.Skip("no links here:", err)
	}
	for range 3 {
		if err := KeepBackup(path); err != nil {
			t.Fatal(err)
		}
	}
	checkBackups(t, path, 3)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("written through the link: %v", err)
	}
}

// checkBackups: n backups of path, private regular files of its text.
func checkBackups(t *testing.T, path string, n int) {
	t.Helper()
	baks, _ := filepath.Glob(path + ".bak-*-*-*")
	if len(baks) != n {
		t.Fatalf("backups %v", baks)
	}
	for _, b := range baks {
		info, err := os.Lstat(b)
		if data, _ := os.ReadFile(b); err != nil || !info.Mode().IsRegular() || string(data) != "model: m\n" {
			t.Fatalf("%s: %v %q", b, info.Mode(), data)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v", b, info.Mode())
		}
	}
}
