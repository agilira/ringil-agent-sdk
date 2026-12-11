// security_test.go: what gitrepo refuses
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gitrepo_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/gitrepo"
)

// A mark becomes a config option: only letters and digits, so no other
// section or option can be written through it.
func FuzzMark(f *testing.F) {
	for _, s := range []string{"project", "", "a.b", "a\nb", "x]\n[core", strings.Repeat("a", 65)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, mark string) {
		dir := t.TempDir()
		ok, err := gitrepo.Init(dir, mark, "")
		if err != nil {
			if !errors.HasCode(err, gitrepo.ErrInput) {
				t.Fatalf("%q: %v", mark, err)
			}
			if _, statErr := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(statErr) {
				t.Fatalf("%q refused after a repository was made", mark)
			}
			return
		}
		if !ok {
			t.Fatalf("%q: not made", mark)
		}
		if ours, err := gitrepo.Ours(dir, mark); !ours || err != nil {
			t.Fatalf("%q: %v %v", mark, ours, err)
		}
	})
}

// A signature that would forge a header of the commit is refused.
func TestSignatureRefused(t *testing.T) {
	dir := t.TempDir()
	if _, err := gitrepo.Init(dir, "project", ""); err != nil {
		t.Fatal(err)
	}
	for _, who := range []gitrepo.Signature{{}, {Name: "a"}, {Name: "a <x@y>", Email: "e"}, {Name: "a\ncommitter b", Email: "e"}, {Name: "a", Email: "e>"}} {
		if _, err := gitrepo.Commit(context.Background(), dir, who, nil, func([]gitrepo.Change) string { return "x" }); !errors.HasCode(err, gitrepo.ErrInput) {
			t.Errorf("%+v: %v", who, err)
		}
	}
}

// Ringil commits only in its own repositories: an unmarked one, a .git
// that is a file (a worktree's, a submodule's) or a link, is not ours.
func TestOnlyOurs(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ours, err := gitrepo.Ours(dir, "project"); ours || err != nil {
		t.Fatalf("a .git file: %v %v", ours, err)
	}
	other := t.TempDir()
	if _, err := gitrepo.Init(other, "project", ""); err != nil {
		t.Fatal(err)
	}
	linked := t.TempDir()
	if err := os.Symlink(filepath.Join(other, ".git"), filepath.Join(linked, ".git")); err != nil {
		t.Skip("no links here")
	}
	if ours, err := gitrepo.Ours(linked, "project"); ours || err != nil {
		t.Fatalf("a .git link: %v %v", ours, err)
	}
}

// A file's diff reads nothing out of the folder: a path leading out of
// it, a link to a file outside.
func TestFileDiffStaysIn(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "folder")
	if ok, err := gitrepo.Init(mkdir(t, dir), "project", ""); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := os.WriteFile(filepath.Join(base, "secret.md"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "secret.md"), filepath.Join(dir, "link.md")); err != nil {
		t.Skip("no links here:", err)
	}
	for _, p := range []string{"../secret.md", "link.md"} {
		if d, _ := gitrepo.FileDiff(dir, "", p, 1000); strings.Contains(d, "secret") {
			t.Fatalf("%s read: %q", p, d)
		}
	}
}

func mkdir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return dir
}
