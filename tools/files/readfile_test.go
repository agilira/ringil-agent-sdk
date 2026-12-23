// readfile_test.go: a whole file for a host's tools, under read_file's rules
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
)

func TestReadFileForHost(t *testing.T) {
	dir := tree(t, map[string]string{"out/sheet.xlsx": "PK\x03\x04data", ".env": "SECRET=1", "out/blob": "\x89PNG\r\n\x1a\nxx"})
	outside := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := New(Config{Dirs: []string{dir}, Own: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for name, want := range map[string]string{"out/sheet.xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "out/blob": "image/png"} {
		if c, err := w.ReadFile(ctx, filepath.Join(dir, name), 1<<20); err != nil || len(c.Data) == 0 || c.MediaType != want || !filepath.IsAbs(c.Path) {
			t.Fatalf("%s: %+v %v", name, c.MediaType, err)
		}
	}
	checkReadFileRefusals(t, w, dir, outside)
}

func checkReadFileRefusals(t *testing.T, w Workspace, dir, outside string) {
	t.Helper()
	ctx := context.Background()
	for name, p := range map[string]string{"excluded": filepath.Join(dir, ".env"), "outside": outside, "directory": filepath.Join(dir, "out")} {
		if _, err := w.ReadFile(ctx, p, 1<<20); err == nil {
			t.Errorf("%s read", name)
		}
	}
	if _, err := w.ReadFile(ctx, filepath.Join(dir, "out/sheet.xlsx"), 4); !errors.HasCode(err, ErrInput) || !strings.Contains(err.Error(), "4 bytes") {
		t.Fatalf("over the bound: %v", err)
	}
	if _, err := w.ReadFile(ctx, filepath.Join(dir, "out/sheet.xlsx"), 0); !errors.HasCode(err, ErrInput) {
		t.Fatalf("non-positive max: %v", err)
	}
	checkReadFileLink(t, w, dir)
}

// A link reads its target, typed by the link's name, at the target's
// real path.
func checkReadFileLink(t *testing.T, w Workspace, dir string) {
	t.Helper()
	ctx := context.Background()
	if err := os.Symlink(filepath.Join("out", "blob"), filepath.Join(dir, "link.xlsx")); err != nil {
		t.Skip(err)
	}
	if c, err := w.ReadFile(ctx, "link.xlsx", 1<<20); err != nil || c.MediaType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" || filepath.Base(c.Path) == "link.xlsx" {
		t.Fatalf("symlink: %q %q %v", c.MediaType, c.Path, err)
	}
}

// A file's size is said under read_file's rules, never another's.
func TestFileSizeForHost(t *testing.T) {
	dir := tree(t, map[string]string{"clip.mp4": "12345", ".env": "SECRET=1", "out/x": "x"})
	outside := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := New(Config{Dirs: []string{dir}, Own: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if n, err := w.Stat(ctx, "clip.mp4"); err != nil || n.Size != 5 || filepath.Base(n.Path) != "clip.mp4" || !filepath.IsAbs(n.Path) {
		t.Fatalf("%+v %v", n, err)
	}
	for name, p := range map[string]string{"excluded": filepath.Join(dir, ".env"), "outside": outside, "directory": filepath.Join(dir, "out"), "missing": "none.mp4"} {
		if _, err := w.Stat(ctx, p); err == nil {
			t.Errorf("%s sized", name)
		}
	}
}
