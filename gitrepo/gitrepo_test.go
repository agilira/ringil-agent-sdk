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

// A commit of paths takes only those: another run's work in the folder
// stays out; a path removed is staged as removed, an ignored one is not
// taken, a folder brings what is in it, and a path out of the folder is
// refused.
func TestCommitPaths(t *testing.T) {
	dir := made(t)
	write(t, dir, "mine/a.md", "a")
	write(t, dir, "mine/b.md", "b")
	write(t, dir, "gone.md", "g")
	write(t, dir, "theirs.md", "half done")
	commitsOf(t, dir, []string{"gone.md"}, []gitrepo.Change{{Op: gitrepo.Added, Path: "gone.md"}})
	if err := os.Remove(filepath.Join(dir, "gone.md")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "mine/c.png", "ignored")
	commitsOf(t, dir, []string{"mine", "gone.md", "mine/c.png"}, []gitrepo.Change{{Op: gitrepo.Deleted, Path: "gone.md"}, {Op: gitrepo.Added, Path: "mine/a.md"}, {Op: gitrepo.Added, Path: "mine/b.md"}})
	commitsOf(t, dir, []string{"theirs.md"}, []gitrepo.Change{{Op: gitrepo.Added, Path: "theirs.md"}})
	// written and gone in one run, never committed: no change; a folder
	// gone: all its files; what another hand staged: not this commit's
	write(t, dir, "other.md", "staged by hand")
	stageByHand(t, dir, "other.md")
	if err := os.RemoveAll(filepath.Join(dir, "mine")); err != nil {
		t.Fatal(err)
	}
	commitsOf(t, dir, []string{"tmp.md", "mine"}, []gitrepo.Change{{Op: gitrepo.Deleted, Path: "mine/a.md"}, {Op: gitrepo.Deleted, Path: "mine/b.md"}})
	for _, bad := range []string{"../x", "/etc/passwd", "."} {
		if _, err := gitrepo.Commit(context.Background(), dir, ringil, []string{bad}, said(new([]gitrepo.Change))); err == nil {
			t.Fatalf("%q committed", bad)
		}
	}
}

func commitsOf(t *testing.T, dir string, paths []string, want []gitrepo.Change) {
	t.Helper()
	before, _ := gitrepo.Head(dir)
	c, err := gitrepo.Commit(context.Background(), dir, ringil, paths, said(new([]gitrepo.Change)))
	if got := c.Changes; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("commit of %v: %v %v, want %v", paths, got, err, want)
	}
	if now, _ := gitrepo.Head(dir); len(want) > 0 && (c.Hash != now || c.Parent != before) {
		t.Fatalf("commit %s on %s, want %s on %s", c.Hash, c.Parent, now, before)
	}
}

// commits commits dir as who and checks the changes, and that the message
// was written from them.
func commits(t *testing.T, dir string, who gitrepo.Signature, want []gitrepo.Change) {
	t.Helper()
	var msg []gitrepo.Change
	c, err := gitrepo.Commit(context.Background(), dir, who, nil, said(&msg))
	got := c.Changes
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
	if _, err := gitrepo.Commit(ctx, dir, ringil, nil, func([]gitrepo.Change) string { return "x" }); err == nil {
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

// What changed since a commit: the commits after it, newest first, with
// their files; the files not committed; a file's changed lines, bounded.
// A commit not in the history gives only the files not committed.
func TestChanged(t *testing.T) {
	dir := made(t)
	write(t, dir, "AGENTS.md", "one\ntwo\n")
	commits(t, dir, ringil, []gitrepo.Change{{Op: gitrepo.Added, Path: ".gitignore"}, {Op: gitrepo.Added, Path: "AGENTS.md"}})
	seen, err := gitrepo.Head(dir)
	if err != nil || seen == "" {
		t.Fatal(seen, err)
	}
	write(t, dir, "AGENTS.md", "one\nthree\n")
	write(t, dir, "doc.md", "new")
	user := gitrepo.Signature{Name: "Utente", Email: "user@localhost"}
	commits(t, dir, user, []gitrepo.Change{{Op: gitrepo.Modified, Path: "AGENTS.md"}, {Op: gitrepo.Added, Path: "doc.md"}})
	write(t, dir, "doc.md", "newer")
	write(t, dir, "loose.txt", "x")
	write(t, dir, "photo.png", "ignored")
	got, err := gitrepo.Changed(dir, seen, 10)
	if err != nil || len(got.Commits) != 1 || got.Commits[0].Author != "Utente" {
		t.Fatalf("%+v %v", got, err)
	}
	same(t, got.Commits[0].Changes, []gitrepo.Change{{Op: gitrepo.Modified, Path: "AGENTS.md"}, {Op: gitrepo.Added, Path: "doc.md"}})
	same(t, got.Worktree, []gitrepo.Change{{Op: gitrepo.Modified, Path: "doc.md"}, {Op: gitrepo.Added, Path: "loose.txt"}})
	wantDiffs(t, dir, seen)
	other, err := gitrepo.Changed(dir, "0123456789012345678901234567890123456789", 10)
	if err != nil || len(other.Commits) != 0 || len(other.Worktree) != 2 {
		t.Fatalf("%+v %v", other, err)
	}
}

// wantDiffs: the changed lines of TestChanged's files, bounded.
func wantDiffs(t *testing.T, dir, seen string) {
	t.Helper()
	for _, c := range []struct {
		since, path string
		max         int
		want        string
	}{{seen, "AGENTS.md", 100, "-two\n+three\n"}, {"", "loose.txt", 100, "+x\n"}, {seen, "AGENTS.md", 8, "-two\n…\n"}} {
		if d, err := gitrepo.FileDiff(dir, c.since, c.path, c.max); err != nil || d != c.want {
			t.Fatalf("%s (max %d): %q %v", c.path, c.max, d, err)
		}
	}
}

func same(t *testing.T, got, want []gitrepo.Change) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func stageByHand(t *testing.T, dir, name string) {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add(name); err != nil {
		t.Fatal(err)
	}
}

// What the person keeps out of git in private (.git/info/exclude) is not
// told as changed, nor committed.
func TestPersonalExcludes(t *testing.T) {
	dir := made(t)
	write(t, dir, ".git/info/exclude", "secret.txt\n")
	write(t, dir, "secret.txt", "mine only")
	write(t, dir, "a.md", "a")
	got, err := gitrepo.Changed(dir, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	same(t, got.Worktree, []gitrepo.Change{{Op: gitrepo.Added, Path: ".gitignore"}, {Op: gitrepo.Added, Path: "a.md"}})
	commitsOf(t, dir, []string{"secret.txt", "a.md"}, []gitrepo.Change{{Op: gitrepo.Added, Path: "a.md"}})
	commits(t, dir, ringil, []gitrepo.Change{{Op: gitrepo.Added, Path: ".gitignore"}})
}
