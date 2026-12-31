// organizemove.go: how organize_files moves and copies
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"cmp"
	"context"
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxOrganized bounds what is in a folder moved, copied or trashed.
const maxOrganized = 100_000

// move takes from to its new place, on the same disk by its name alone.
func (w *workspace) move(ctx context.Context, from, to string, info os.FileInfo) (step, error) {
	at, err := w.destination(ctx, from, to)
	if err != nil {
		return step{}, err
	}
	if err := w.mayLeave(ctx, from, at, info); err != nil {
		return step{}, err
	}
	unlock := w.lock(from)
	defer unlock()
	undoFolders := removesNew(filepath.Dir(at))
	real, err := w.carry(ctx, from, at, info)
	if err != nil {
		undoFolders()
		return step{}, err
	}
	w.rebase(from, real)
	return step{Organized: Organized{Do: DoMove, From: from, To: real}, undo: func() {
		if !there(from) || sameFile(from, real) {
			if renameWithin(real, from) == nil {
				w.rebase(real, from)
			}
		}
		undoFolders()
	}}, nil
}

// carry moves from to at, and returns its real path there.
func (w *workspace) carry(ctx context.Context, from, at string, info os.FileInfo) (string, error) {
	if real := realParent(at); strings.EqualFold(real, from) && sameFile(from, at) {
		// other capitals, on a disk that takes them as the same name
		if err := w.refusedNew(real); err != nil {
			return "", err
		}
		return real, systemError(renameWithin(from, real))
	}
	p, err := w.place(ctx, at)
	if err != nil {
		return "", err
	}
	defer closeRoot(p.dir)
	err = renameWithin(from, p.real)
	if !otherDisk(err) {
		return p.real, systemError(err)
	}
	if info.IsDir() {
		return "", agent.ToolError(ErrInput, "That folder is on another disk: copy it there, and trash the first only if the user wants it gone.")
	}
	if err := w.copyTo(ctx, from, p); err != nil {
		return "", err
	}
	if err := os.Remove(from); err != nil {
		_ = p.dir.Remove(p.base)
		return "", systemError(err)
	}
	return p.real, nil
}

// systemError is err as the model may see it, nil for none.
func systemError(err error) error {
	if err == nil {
		return nil
	}
	return statError(err)
}

// renameWithin renames from to to, both real paths checked before, through the
// nearest folder that holds them: a link put on the way since leads nowhere
// out of it.
func renameWithin(from, to string) error {
	top := filepath.Dir(from)
	for !contains(top, to) {
		if filepath.Dir(top) == top {
			return syscall.EXDEV // two drives
		}
		top = filepath.Dir(top)
	}
	root, err := os.OpenRoot(top)
	if err != nil {
		return err
	}
	defer closeRoot(root)
	a, errA := filepath.Rel(top, from)
	b, errB := filepath.Rel(top, to)
	if err := cmp.Or(errA, errB); err != nil {
		return err
	}
	return root.Rename(a, b)
}

// otherDisk: a rename failed because the two places are on two disks.
func otherDisk(err error) bool {
	const windowsNotSameDevice = 17
	var no syscall.Errno
	return stderrors.Is(err, syscall.EXDEV) || runtime.GOOS == "windows" && stderrors.As(err, &no) && no == windowsNotSameDevice
}

// mayLeave says why from, with all it holds, may not go to to, or to the trash
// (""): what is only read, another chat's, people's rules, and the folders
// worked in stay; and no secret comes out of its hiding by its new place, nor
// a file becomes one of the rules.
func (w *workspace) mayLeave(ctx context.Context, from, to string, info os.FileInfo) error {
	if w.readOnlyAt(from) {
		return readOnlyError()
	}
	if w.protects(from) {
		return rulesStay(w.display(from))
	}
	if !info.IsDir() {
		return nil // to is checked as any new file's place
	}
	for _, d := range w.Dirs() {
		if contains(from, d) {
			return agent.ToolError(ErrInput, "That is the folder you work in, or one that holds it: it stays where it is.")
		}
	}
	return w.eachIn(ctx, from, func(p string, _ fs.DirEntry) error {
		at := ""
		if to != "" {
			at = moved(p, from, to)
		}
		return w.mayFollow(p, at)
	})
}

// mayFollow says why from, in a folder that goes, may not be at to.
func (w *workspace) mayFollow(from, to string) error {
	if w.readOnlyAt(from) {
		return readOnlyError()
	}
	if err := w.isClosed(from); err != nil {
		return err
	}
	if to == "" && (w.policy.excluded(from) || w.protects(from)) {
		return rulesStay(w.display(from))
	}
	if w.files[fileKey(from)] || to != "" && w.changesRule(from, to) {
		return rulesStay(w.display(from))
	}
	return nil
}

// changesRule: what is hidden or protected at from is not at to, or the
// other way round.
func (w *workspace) changesRule(from, to string) bool {
	return w.policy.excluded(from) != w.policy.excluded(to) || w.protected.excluded(from) != w.protects(to)
}

func rulesStay(name string) error {
	return agent.ToolError(ErrProtected, name+" holds people's own rules, settings or secrets: only the user moves it.")
}

// eachIn calls fn for all that is in the folder dir.
func (w *workspace) eachIn(ctx context.Context, dir string, fn func(string, fs.DirEntry) error) error {
	n := 0
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err := cmp.Or(err, ctx.Err()); err != nil {
			return err
		}
		if n++; n > maxOrganized {
			return agent.ToolError(ErrInput, "That folder holds too many files to go in one piece.")
		}
		if p == dir {
			return nil
		}
		return fn(p, d)
	})
}

// duplicate copies from to its new place.
func (w *workspace) duplicate(ctx context.Context, from, to string, info os.FileInfo) (step, error) {
	at, err := w.destination(ctx, from, to)
	if err != nil {
		return step{}, err
	}
	undoFolders := removesNew(filepath.Dir(at))
	real, left, err := w.copyAll(ctx, from, at, info)
	if err != nil {
		undoFolders()
		return step{}, err
	}
	if !info.IsDir() {
		w.madeNow(ctx, real)
	}
	s := step{Organized: Organized{Do: DoCopy, From: from, To: real}, undo: func() {
		_ = os.RemoveAll(real) // ours, made now
		w.rebase(real, "")
		undoFolders()
	}}
	if left > 0 {
		s.kept = " " + strconv.Itoa(left) + " of its files are not in the copy: links, or files that may hold secrets or people's own rules."
	}
	return s, nil
}

// copyAll copies the file or folder at from to at; left is how many of a
// folder's files were left out.
func (w *workspace) copyAll(ctx context.Context, from, at string, info os.FileInfo) (real string, left int, err error) {
	p, err := w.place(ctx, at)
	if err != nil {
		return "", 0, err
	}
	defer closeRoot(p.dir)
	if !info.IsDir() {
		return p.real, 0, w.copyTo(ctx, from, p)
	}
	if err := p.dir.Mkdir(p.base, 0o755); err != nil { // #nosec G301 -- a folder of the person's own
		return "", 0, statError(err)
	}
	if left, err = w.copyTree(ctx, from, p.real); err != nil {
		_ = os.RemoveAll(p.real) // ours, half made
		w.rebase(p.real, "")
		return "", 0, err
	}
	return p.real, left, nil
}

// copyTree copies what is in the folder from to the new one at to.
func (w *workspace) copyTree(ctx context.Context, from, to string) (left int, err error) {
	err = w.eachIn(ctx, from, func(p string, d fs.DirEntry) error {
		at := moved(p, from, to)
		if w.policy.excluded(p) || w.refusedNew(at) != nil || !d.IsDir() && !d.Type().IsRegular() {
			left++
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err := w.isClosed(p); err != nil {
			return err
		}
		return w.copyEntry(ctx, p, at, d)
	})
	return left, err
}

func (w *workspace) copyEntry(ctx context.Context, from, at string, d fs.DirEntry) error {
	dir, real, err := w.writeDir(filepath.Dir(at), false)
	if err != nil {
		return err
	}
	defer closeRoot(dir)
	p := place{dir: dir, base: filepath.Base(at), real: filepath.Join(real, filepath.Base(at))}
	if d.IsDir() {
		return systemError(dir.Mkdir(p.base, 0o755)) // #nosec G301 -- a folder of the person's own
	}
	return w.copyTo(ctx, from, p)
}

// copyTo copies the file at from to p, a piece at a time, whatever it weighs,
// with its rights and its date.
func (w *workspace) copyTo(ctx context.Context, from string, p place) error {
	o, err := w.open(from)
	if err != nil {
		return err
	}
	defer closeQuiet(o.f)
	f, err := p.dir.OpenFile(p.base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return statError(err)
	}
	_, err = io.Copy(f, whileOn{ctx, o.f})
	err = cmp.Or(err, f.Sync())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = cmp.Or(p.dir.Chtimes(p.base, o.info.ModTime(), o.info.ModTime()), p.dir.Chmod(p.base, o.info.Mode().Perm()))
	}
	if err != nil {
		_ = p.dir.Remove(p.base) // ours, half made
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.Wrap(err, ErrIO, "cannot copy the file")
	}
	w.copySeen(from, p.real)
	return nil
}

// whileOn reads until its context ends.
type whileOn struct {
	ctx context.Context
	r   io.Reader
}

func (r whileOn) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
