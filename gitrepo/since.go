// since.go: what changed in a folder since a commit, read only
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gitrepo

import (
	stderrors "errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/diff"
	"github.com/go-git/go-git/v5/utils/merkletrie"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// Logged is a commit, as a log tells it.
type Logged struct {
	Hash    string
	Author  string
	When    time.Time
	Subject string
	Changes []Change
}

// Since is what changed in a repository since a commit: the commits
// after it, newest first, and the files changed and not committed.
type Since struct {
	Commits []Logged
	// More is how many commits after it were left out (past max).
	More int
	// Worktree are the files changed in the folder and not committed (as
	// git status says them, the .gitignore kept), by path.
	Worktree []Change
}

// Head is the hash of the repository's last commit; "" with none yet.
func Head(dir string) (string, error) {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "git open "+dir)
	}
	ref, err := repo.Head()
	if stderrors.Is(err, plumbing.ErrReferenceNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "git head "+dir)
	}
	return ref.Hash().String(), nil
}

// Changed is what changed in dir since the commit since: the commits
// after it (at most max, newest first) and the files not committed. A
// since that is not in the history (none, or rewritten) gives no commits:
// only the files not committed.
func Changed(dir, since string, max int) (Since, error) {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return Since{}, errors.Wrap(err, ErrRepo, "git open "+dir)
	}
	var out Since
	if since != "" {
		if out.Commits, out.More, err = after(repo, plumbing.NewHash(since), max); err != nil {
			return Since{}, err
		}
	}
	wt, err := repo.Worktree()
	if err != nil {
		return Since{}, errors.Wrap(err, ErrRepo, "git worktree "+dir)
	}
	wt.Excludes = personal(dir) // what the person keeps out of git is not told
	st, err := wt.Status()
	if err != nil {
		return Since{}, errors.Wrap(err, ErrRepo, "git status "+dir)
	}
	for path, s := range st {
		if op, ok := worktreeOp(s); ok {
			out.Worktree = append(out.Worktree, Change{Op: op, Path: path})
		}
	}
	sort.Slice(out.Worktree, func(i, j int) bool { return out.Worktree[i].Path < out.Worktree[j].Path })
	return out, nil
}

// worktreeOp is what a file's status says it went through since the last
// commit, staged or not.
func worktreeOp(s *git.FileStatus) (Op, bool) {
	switch {
	case s.Worktree == git.Untracked || s.Staging == git.Added:
		return Added, true
	case s.Worktree == git.Deleted || s.Staging == git.Deleted:
		return Deleted, true
	case s.Worktree == git.Modified || s.Staging == git.Modified || s.Worktree == git.Renamed || s.Staging == git.Renamed:
		return Modified, true
	}
	return 0, false
}

// errFound stops a log at the commit looked for.
var errFound = stderrors.New("found")

// after are the commits from the head back to since (left out), at most
// max, and how many more; none when since is not an ancestor.
func after(repo *git.Repository, since plumbing.Hash, max int) ([]Logged, int, error) {
	head, err := repo.Head()
	if err != nil {
		return nil, 0, nil //nolint:nilerr // no commit yet: nothing after
	}
	if _, err := repo.CommitObject(since); err != nil {
		return nil, 0, nil //nolint:nilerr // not in the history: nothing known after it
	}
	iter, err := repo.Log(&git.LogOptions{From: head.Hash()})
	if err != nil {
		return nil, 0, errors.Wrap(err, ErrRepo, "git log")
	}
	var out []Logged
	more, found := 0, false
	err = iter.ForEach(func(c *object.Commit) error {
		if c.Hash == since {
			found = true
			return errFound
		}
		if len(out) >= max {
			more++
			return nil
		}
		out = append(out, logged(c))
		return nil
	})
	if err != nil && !stderrors.Is(err, errFound) {
		return nil, 0, errors.Wrap(err, ErrRepo, "git log")
	}
	if !found {
		return nil, 0, nil // since is on no path from the head
	}
	return out, more, nil
}

// logged is c as a log tells it, its files against its first parent's.
func logged(c *object.Commit) Logged {
	l := Logged{Hash: c.Hash.String(), Author: c.Author.Name, When: c.Author.When, Subject: strings.SplitN(strings.TrimSpace(c.Message), "\n", 2)[0]}
	tree, err := c.Tree()
	if err != nil {
		return l
	}
	var parent *object.Tree
	if p, err := c.Parent(0); err == nil {
		if parent, err = p.Tree(); err != nil {
			return l
		}
	}
	changes, err := object.DiffTree(parent, tree)
	if err != nil {
		return l
	}
	for _, ch := range changes {
		l.Changes = append(l.Changes, changeOf(ch))
	}
	return l
}

// changeOf is a tree's change as a Change.
func changeOf(ch *object.Change) Change {
	action, _ := ch.Action()
	switch action {
	case merkletrie.Insert:
		return Change{Op: Added, Path: ch.To.Name}
	case merkletrie.Delete:
		return Change{Op: Deleted, Path: ch.From.Name}
	}
	return Change{Op: Modified, Path: ch.To.Name}
}

// diffRead bounds each side of a file's diff, and diffTime its working
// out: a document rewritten whole is not worth a run's start.
const (
	diffRead = 1 << 20
	diffTime = 2 * time.Second
)

// FileDiff is path's changed lines (- before, + now), from the commit
// since (the head when "") to the folder as it is, at most max bytes; ""
// when it did not change. A side over 1 MiB is not read.
func FileDiff(dir, since, path string, max int) (string, error) {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "git open "+dir)
	}
	before, err := blobAt(repo, since, path)
	if err != nil {
		return "", err
	}
	now, err := readNow(dir, path)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, d := range diff.DoWithTimeout(before, now, diffTime) {
		mark := ""
		switch d.Type {
		case diffmatchpatch.DiffInsert:
			mark = "+"
		case diffmatchpatch.DiffDelete:
			mark = "-"
		default:
			continue
		}
		for _, l := range strings.SplitAfter(strings.TrimSuffix(d.Text, "\n"), "\n") {
			if b.Len()+len(l)+2 > max {
				b.WriteString("…\n")
				return b.String(), nil
			}
			b.WriteString(mark)
			b.WriteString(strings.TrimSuffix(l, "\n"))
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

// blobAt is path's text in the commit since (the head when ""); "" when
// it was not there.
func blobAt(repo *git.Repository, since, path string) (string, error) {
	hash := plumbing.NewHash(since)
	if since == "" {
		ref, err := repo.Head()
		if err != nil {
			return "", nil //nolint:nilerr // no commit yet: nothing before
		}
		hash = ref.Hash()
	}
	c, err := repo.CommitObject(hash)
	if err != nil {
		return "", nil //nolint:nilerr // not in the history: nothing known before
	}
	f, err := c.File(path)
	if err != nil || f.Size > diffRead {
		return "", nil //nolint:nilerr // not there then
	}
	text, err := f.Contents()
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "git read "+path)
	}
	return text, nil
}

// readNow is path's text in the folder now; "" when it is gone. Only a
// regular file in the folder is read, at most MaxFile.
func readNow(dir, path string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "open "+dir)
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return "", nil //nolint:nilerr // gone, or out of the folder: nothing now
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > diffRead {
		return "", nil //nolint:nilerr // not a file to read
	}
	data, err := io.ReadAll(io.LimitReader(f, diffRead))
	if err != nil {
		return "", errors.Wrap(err, ErrRepo, "read "+path)
	}
	return string(data), nil
}
