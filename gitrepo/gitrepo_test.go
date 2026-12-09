// gitrepo_test.go: a folder's history without git on the computer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gitrepo_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	git "github.com/go-git/go-git/v5"

	"github.com/agilira/ringil-agent-sdk/gitrepo"
)

var ringil = gitrepo.Signature{Name: "Ringil", Email: "ringil@localhost"}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func made(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if ok, err := gitrepo.Init(dir, "project", "*.png\n"); !ok || err != nil {
		t.Fatalf("init %v %v", ok, err)
	}
	return dir
}

// said keeps the changes a message was written from.
func said(got *[]gitrepo.Change) func([]gitrepo.Change) string {
	return func(c []gitrepo.Change) string {
		*got = c
		return "a commit"
	}
}

func TestInitMarksAndCommits(t *testing.T) {
	dir := made(t)
	if ours, err := gitrepo.Ours(dir, "project"); !ours || err != nil {
		t.Fatalf("ours %v %v", ours, err)
	}
	if ours, _ := gitrepo.Ours(dir, "artifact"); ours {
		t.Fatal("another mark taken for this one")
	}
	write(t, dir, "AGENTS.md", "one")
	write(t, dir, ".ringil/cards/a.md", "card")
	write(t, dir, "photo.png", "media")
	commits(t, dir, ringil, []gitrepo.Change{{Op: gitrepo.Added, Path: ".gitignore"}, {Op: gitrepo.Added, Path: ".ringil/cards/a.md"}, {Op: gitrepo.Added, Path: "AGENTS.md"}})
	write(t, dir, "AGENTS.md", "two")
	if err := os.Remove(filepath.Join(dir, ".ringil", "cards", "a.md")); err != nil {
		t.Fatal(err)
	}
	user := gitrepo.Signature{Name: "Utente", Email: "user@localhost"}
	commits(t, dir, user, []gitrepo.Change{{Op: gitrepo.Deleted, Path: ".ringil/cards/a.md"}, {Op: gitrepo.Modified, Path: "AGENTS.md"}})
	head(t, dir, "Utente")
	commits(t, dir, ringil, nil) // nothing changed: no commit
	head(t, dir, "Utente")
}

// commits commits dir as who and checks the changes, and that the message
// was written from them.
func commits(t *testing.T, dir string, who gitrepo.Signature, want []gitrepo.Change) {
	t.Helper()
	var msg []gitrepo.Change
	got, err := gitrepo.Commit(context.Background(), dir, who, said(&msg))
	if err != nil || !reflect.DeepEqual(got, want) || len(want) > 0 && !reflect.DeepEqual(msg, want) {
		t.Fatalf("commit %v %v (message from %v), want %v", got, err, msg, want)
	}
}

// head: the last commit, on main, is author's, with its message, after
// the first.
func head(t *testing.T, dir, author string) {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := repo.Head()
	if err != nil || ref.Name().Short() != "main" {
		t.Fatalf("head %v %v", ref, err)
	}
	c, err := repo.CommitObject(ref.Hash())
	if err != nil || c.Author.Name != author || c.Message != "a commit" || c.NumParents() != 1 {
		t.Fatalf("commit %+v %v", c, err)
	}
}

// A folder that is a repository already is the person's: not made again,
// not marked.
func TestInitLeavesARepository(t *testing.T) {
	dir := t.TempDir()
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}
	if ok, err := gitrepo.Init(dir, "project", ""); ok || err != nil {
		t.Fatalf("init %v %v", ok, err)
	}
	if ours, err := gitrepo.Ours(dir, "project"); ours || err != nil {
		t.Fatalf("ours %v %v", ours, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("ignore written: %v", err)
	}
}

// A .gitignore there is kept.
func TestInitKeepsAnIgnore(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".gitignore", "mine\n")
	if _, err := gitrepo.Init(dir, "project", "theirs\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); string(b) != "mine\n" {
		t.Fatalf("ignore %q", b)
	}
}

// Half an operation of the person's, or their commit in the making: not
// ours to commit in.
func TestBusyIsNotOurs(t *testing.T) {
	for _, busy := range []string{"MERGE_HEAD", "rebase-merge", "index.lock"} {
		dir := made(t)
		write(t, dir, ".git/"+busy, "")
		if ours, err := gitrepo.Ours(dir, "project"); ours || err != nil {
			t.Errorf("%s: ours %v %v", busy, ours, err)
		}
	}
}

func TestNotARepository(t *testing.T) {
	dir := t.TempDir()
	if ours, err := gitrepo.Ours(dir, "project"); ours || err != nil {
		t.Fatalf("ours %v %v", ours, err)
	}
	if gitrepo.Inside(dir) {
		t.Fatal("inside")
	}
	repo := made(t)
	if !gitrepo.Inside(filepath.Join(repo, "a", "b")) {
		t.Fatal("a folder in a repository is not inside")
	}
}

func TestCommitAfterCancel(t *testing.T) {
	dir := made(t)
	write(t, dir, "a.md", "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gitrepo.Commit(ctx, dir, ringil, func([]gitrepo.Change) string { return "x" }); err == nil {
		t.Fatal("committed after the cancel")
	}
}

// A commit leaves out a file over MaxFile, a folder that is a repository
// of its own and a link to an absolute path, with the .gitignore's
// (audit 09/12); a name with a wildcard in it is left out as itself.
func TestCommitLeavesOut(t *testing.T) {
	dir := made(t)
	write(t, dir, "a.md", "kept")
	write(t, dir, "[x].md", "kept too")
	big, err := os.Create(filepath.Join(dir, "video.raw"))
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(gitrepo.MaxFile + 1); err != nil { // sparse: no disk
		t.Fatal(err)
	}
	_ = big.Close()
	write(t, dir, "clone/.git/HEAD", "ref: refs/heads/main\n")
	write(t, dir, "clone/code.go", "package x")
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "abs")); err != nil {
		t.Skip("no links here")
	}
	if err := os.Symlink("a.md", filepath.Join(dir, "rel")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "secret"), filepath.Join(dir, "up")); err != nil {
		t.Fatal(err)
	}
	commits(t, dir, ringil, []gitrepo.Change{
		{Op: gitrepo.Added, Path: ".gitignore"}, {Op: gitrepo.Added, Path: "[x].md"},
		{Op: gitrepo.Added, Path: "a.md"}, {Op: gitrepo.Added, Path: "rel"},
	})
}

// An index cut short by a run killed mid-write is made again: the
// commits go on (audit 09/12).
func TestCutIndexIsMadeAgain(t *testing.T) {
	dir := made(t)
	write(t, dir, "a.md", "one")
	commits(t, dir, ringil, []gitrepo.Change{{Op: gitrepo.Added, Path: ".gitignore"}, {Op: gitrepo.Added, Path: "a.md"}})
	index := filepath.Join(dir, ".git", "index")
	b, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, b[:len(b)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.md", "two")
	commits(t, dir, ringil, []gitrepo.Change{{Op: gitrepo.Modified, Path: "a.md"}})
}

// An index.lock left long ago by a git is cleared; a fresh one is a git
// at work, and the repository is busy.
func TestStaleLockIsCleared(t *testing.T) {
	dir := made(t)
	lock := filepath.Join(dir, ".git", "index.lock")
	write(t, dir, ".git/index.lock", "")
	if ours, _ := gitrepo.Ours(dir, "project"); ours {
		t.Fatal("a fresh lock is not busy")
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if ours, err := gitrepo.Ours(dir, "project"); !ours || err != nil {
		t.Fatalf("a stale lock kept: %v %v", ours, err)
	}
}
