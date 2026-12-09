// exclude.go: what a commit leaves out besides the .gitignore
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gitrepo

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-billy/v5/osfs"
	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// MaxFile is the largest file a commit keeps: go-git holds a file whole
// in memory to store it, and a video the .gitignore does not name would
// take gigabytes and minutes (audit 09/12). One larger stays in the
// folder, out of the history.
const MaxFile = 50 << 20

// excludes are the paths a commit leaves out besides the .gitignore
// (audit 09/12): files over MaxFile; a folder that is a repository of
// its own (a clone the agent made), which git would keep as a link to
// it, not file by file; a link to an absolute path, which go-git would
// keep wrong.
func excludes(dir string) ([]gitignore.Pattern, error) {
	ps, err := gitignore.ReadPatterns(osfs.New(dir), nil)
	if err != nil {
		return nil, err
	}
	w := walker{root: dir, ignored: gitignore.NewMatcher(ps)}
	err = filepath.WalkDir(dir, w.visit)
	return w.out, err
}

type walker struct {
	root    string
	ignored gitignore.Matcher
	out     []gitignore.Pattern
}

func (w *walker) visit(path string, d fs.DirEntry, err error) error {
	if err != nil || path == w.root {
		return err
	}
	rel, err := filepath.Rel(w.root, path)
	if err != nil {
		return err
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if d.IsDir() {
		return w.folder(path, parts)
	}
	if !w.ignored.Match(parts, false) && w.leftOut(path, d) {
		w.leave(parts)
	}
	return nil
}

// leftOut: a file is left out when it is over MaxFile or not regular
// (socket, FIFO), a link when its target is out of the folder.
func (w *walker) leftOut(path string, d fs.DirEntry) bool {
	if d.Type()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return err != nil || w.outside(path, target)
	}
	info, err := d.Info()
	return err == nil && (!info.Mode().IsRegular() || info.Size() > MaxFile)
}

// folder: the repository's own .git, an ignored folder and one that is a
// repository are not gone into; the last is left out.
func (w *walker) folder(path string, parts []string) error {
	if parts[len(parts)-1] == git.GitDirName || w.ignored.Match(parts, true) {
		return filepath.SkipDir
	}
	if _, err := os.Lstat(filepath.Join(path, git.GitDirName)); err == nil {
		w.leave(parts)
		return filepath.SkipDir
	}
	return nil
}

// outside: a link's target is not in the folder, an absolute path (with
// a drive or not: /etc on Windows is one too) or one up out of it.
func (w *walker) outside(link, target string) bool {
	if filepath.IsAbs(target) || filepath.VolumeName(target) != "" || strings.HasPrefix(target, "/") || strings.HasPrefix(target, `\`) {
		return true
	}
	rel, err := filepath.Rel(w.root, filepath.Join(filepath.Dir(link), target))
	return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// leave adds the path, from the root, to what is left out.
func (w *walker) leave(parts []string) {
	w.out = append(w.out, exact(parts))
}

// exact is a path from the root, and all under it: a pattern with no
// wildcard, whatever its name holds (filepath.Match escapes nothing on
// Windows).
type exact []string

func (e exact) Match(path []string, _ bool) gitignore.MatchResult {
	if len(path) < len(e) {
		return gitignore.NoMatch
	}
	for i := range e {
		if path[i] != e[i] {
			return gitignore.NoMatch
		}
	}
	return gitignore.Exclude
}

// staleLock: an index.lock this old is a crash's, a git of the person's
// holding one for as long as its commit's editor is open, so not a
// minute. go-git writes none: every lock is a git program's.
const staleLock = time.Hour

// clearStaleLock removes an index.lock a git left behind long ago: with
// it there, the repository would be busy for ever.
func clearStaleLock(gitDir string) {
	path := filepath.Join(gitDir, "index.lock")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > staleLock {
		_ = os.Remove(path)
	}
}
