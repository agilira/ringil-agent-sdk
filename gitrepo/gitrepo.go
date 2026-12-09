// gitrepo.go: the history of a folder Ringil keeps, in git, without git
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package gitrepo keeps the history of a folder in a git repository with
// no git program on the computer (go-git): a work's, a project's. It
// makes a repository with a mark of its own, and commits only in the
// repositories that carry the mark: a person's own clone is theirs.
//
// A commit stages everything the folder's .gitignore keeps, as git add -A,
// and is made by the signature given: no hooks, no signing, nothing of the
// person's git settings. One commit at a time in a repository, in this
// process.
package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Error codes.
const (
	// ErrRepo is git failing on a repository: unreadable, not written.
	ErrRepo errors.ErrorCode = "GITREPO"
	// ErrInput is a mark or a signature that cannot be used.
	ErrInput errors.ErrorCode = "GITREPO_INPUT"
)

// markSection holds the marks, as ringil.<name> in the repository's
// config.
const markSection = "ringil"

// Op is what a commit did to a file.
type Op byte

// The ops, as git's name-status says them.
const (
	Added    Op = 'A'
	Modified Op = 'M'
	Deleted  Op = 'D'
)

// Change is a file a commit added, changed or removed: its path in the
// repository, with / between folders.
type Change struct {
	Op   Op
	Path string
}

// Signature is who makes a commit.
type Signature struct {
	Name  string
	Email string
}

// Init makes dir (which must be there) a repository on main, with the
// mark set and the ignore file written when it has none. A folder that is
// a repository already is left as it is: false, nil.
func Init(dir, mark, ignore string) (bool, error) {
	if err := checkMark(mark); err != nil {
		return false, err
	}
	if _, err := os.Lstat(filepath.Join(dir, git.GitDirName)); err == nil {
		return false, nil
	}
	repo, err := git.PlainInitWithOptions(dir, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")},
	})
	if err != nil {
		return false, errors.Wrap(err, ErrRepo, "git init "+dir)
	}
	cfg, err := repo.Config()
	if err != nil {
		return false, errors.Wrap(err, ErrRepo, "git config "+dir)
	}
	cfg.Raw.Section(markSection).SetOption(mark, "true")
	if err := repo.SetConfig(cfg); err != nil {
		return false, errors.Wrap(err, ErrRepo, "git config "+dir)
	}
	if ignore != "" {
		path := filepath.Join(dir, ".gitignore")
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			// #nosec G306 -- a repository's .gitignore, no secret
			if err := os.WriteFile(path, []byte(ignore), 0o644); err != nil {
				return true, errors.Wrap(err, ErrRepo, "write "+path)
			}
		}
	}
	return true, nil
}

// Inside: dir is in a repository, its own or a folder's around it.
func Inside(dir string) bool {
	for d := filepath.Clean(dir); ; {
		if _, err := os.Lstat(filepath.Join(d, git.GitDirName)); err == nil {
			return true
		}
		next := filepath.Dir(d)
		if next == d {
			return false
		}
		d = next
	}
}

// busyStates are what git keeps while an operation of the person's is
// half done, or a commit of theirs is being made: a commit then would
// close it for them, or break it.
var busyStates = []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "sequencer", "BISECT_LOG", "index.lock"}

// Ours: dir is a repository of its own with the mark, and no operation of
// a git's is half done in it. An error is the repository unreadable, not
// a no.
func Ours(dir, mark string) (bool, error) {
	if err := checkMark(mark); err != nil {
		return false, err
	}
	gitDir := filepath.Join(dir, git.GitDirName)
	if info, err := os.Lstat(gitDir); err != nil || !info.IsDir() {
		return false, nil
	}
	clearStaleLock(gitDir)
	for _, busy := range busyStates {
		if _, err := os.Lstat(filepath.Join(gitDir, busy)); err == nil {
			return false, nil
		}
	}
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return false, errors.Wrap(err, ErrRepo, "git open "+dir)
	}
	cfg, err := repo.Config()
	if err != nil {
		return false, errors.Wrap(err, ErrRepo, "git config "+dir)
	}
	return cfg.Raw.Section(markSection).Option(mark) == "true", nil
}

// Commit stages everything in dir that its .gitignore keeps and commits
// it as who, with the message message writes from the changes. Nothing
// changed, no commit: nil, nil. The caller checks Ours first.
func Commit(ctx context.Context, dir string, who Signature, message func([]Change) string) ([]Change, error) {
	if who.Name == "" || who.Email == "" || strings.ContainsAny(who.Name+who.Email, "<>\n\r") {
		return nil, errors.New(ErrInput, "a commit needs a name and an email, without <, > or new lines")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	unlock := lock(dir)
	defer unlock()
	wt, changes, err := stage(dir)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sig := &object.Signature{Name: who.Name, Email: who.Email, When: time.Now()}
	if _, err := wt.Commit(message(changes), &git.CommitOptions{Author: sig, Committer: sig}); err != nil {
		return nil, errors.Wrap(err, ErrRepo, "git commit "+dir)
	}
	return changes, nil
}

// stage adds everything in dir to its index, as git add -A: the worktree,
// and what is staged.
func stage(dir string) (*git.Worktree, []Change, error) {
	repo, err := git.PlainOpen(dir)
	if err != nil {
		return nil, nil, errors.Wrap(err, ErrRepo, "git open "+dir)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return nil, nil, errors.Wrap(err, ErrRepo, "git worktree "+dir)
	}
	if wt.Excludes, err = excludes(dir); err != nil {
		return nil, nil, errors.Wrap(err, ErrRepo, "read "+dir)
	}
	if err := wt.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		// an index cut short (go-git writes it in place, and a run can be
		// killed meanwhile) would stop every commit for ever: it is made
		// again from the last commit, and the folder added once more
		if rmErr := os.Remove(filepath.Join(dir, git.GitDirName, "index")); rmErr != nil {
			return nil, nil, errors.Wrap(err, ErrRepo, "git add "+dir)
		}
		if err := wt.AddWithOptions(&git.AddOptions{All: true}); err != nil {
			return nil, nil, errors.Wrap(err, ErrRepo, "git add "+dir)
		}
	}
	changes, err := staged(wt)
	return wt, changes, err
}

// staged are the changes in the index, by path.
func staged(wt *git.Worktree) ([]Change, error) {
	st, err := wt.Status()
	if err != nil {
		return nil, errors.Wrap(err, ErrRepo, "git status")
	}
	var out []Change
	for path, s := range st {
		switch s.Staging {
		case git.Added, git.Copied:
			out = append(out, Change{Added, path})
		case git.Deleted:
			out = append(out, Change{Deleted, path})
		case git.Modified, git.Renamed:
			out = append(out, Change{Modified, path})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// checkMark: a mark is a git option name, a letter then letters and
// digits (git reads no other).
func checkMark(mark string) error {
	bad := mark == "" || len(mark) > 64 || !letter(rune(mark[0]))
	for _, r := range mark {
		bad = bad || !letter(r) && (r < '0' || r > '9')
	}
	if bad {
		return errors.New(ErrInput, "a mark is a letter then up to 63 letters and digits")
	}
	return nil
}

func letter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

// locks: one commit at a time in a repository, whichever run makes it.
var locks sync.Map // dir → *sync.Mutex

func lock(dir string) func() {
	m, _ := locks.LoadOrStore(filepath.Clean(dir), &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
