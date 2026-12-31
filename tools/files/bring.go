// bring.go: a file of the host's own, put in the user's folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"cmp"
	"context"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Bring implements [Workspace].
func (w *workspace) Bring(ctx context.Context, from io.Reader, path string, over func(real string) bool) (string, os.FileInfo, error) {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 1; i <= maxNumber; i++ {
		real, info, err := w.bringAs(ctx, from, numbered(stem, ext, i), over)
		if err != nil || info != nil {
			return real, info, err
		}
	}
	return "", nil, agent.ToolError(ErrInput, "There are too many files of that name: choose another.")
}

// bringAs writes from at name, and says how it left it; nil when something else
// has the name. One the run made is replaced at once, where over says so.
func (w *workspace) bringAs(ctx context.Context, from io.Reader, name string, over func(real string) bool) (real string, info os.FileInfo, err error) {
	dir, base, real, err := w.newPlace(ctx, name)
	if err != nil {
		return "", nil, err
	}
	defer closeRoot(dir)
	now, err := dir.Lstat(base)
	if err == nil {
		if over == nil || !over(real) || !w.MadeHere(ctx, real) {
			return "", nil, nil
		}
		info, err = w.bringOver(ctx, from, place{dir: dir, base: base, real: real}, now)
		return real, info, err
	}
	f, err := dir.OpenFile(base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder
	if err != nil {
		if taken(dir, base, err) {
			return "", nil, nil
		}
		return "", nil, statError(err)
	}
	if info, err = fill(f, whileOn{ctx, from}); err != nil {
		_ = dir.Remove(base) // ours, half written
		return "", nil, cmp.Or(ctx.Err(), systemError(err))
	}
	w.madeNow(ctx, real)
	return real, info, nil
}

// errSaved: the file to be replaced was saved while its new one was written.
var errSaved = agent.ToolError(ErrInput, "The user saved that file meanwhile, and theirs is kept: run it again to have this one too, under another name.")

// bringOver replaces the file at p, that is as was: looked at again
// when the new one is ready, as a large one takes seconds to write.
func (w *workspace) bringOver(ctx context.Context, from io.Reader, p place, was os.FileInfo) (os.FileInfo, error) {
	dir, base := p.dir, p.base
	tmp := ".ringil-" + strings.ToLower(rand.Text()[:12])
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder
	if err != nil {
		return nil, statError(err)
	}
	info, err := fill(f, whileOn{ctx, from})
	if err == nil {
		if now, serr := dir.Lstat(base); serr != nil || !asLeft(now, was) {
			_ = dir.Remove(tmp) // ours
			return nil, errSaved
		}
		err = dir.Rename(tmp, base)
	}
	if err != nil {
		_ = dir.Remove(tmp) // ours
		return nil, cmp.Or(ctx.Err(), systemError(err))
	}
	w.madeNow(ctx, p.real)
	return info, nil
}

// fill writes from to f, synced, closes it, and says how it left it.
func fill(f *os.File, from io.Reader) (os.FileInfo, error) {
	_, err := io.Copy(f, from)
	err = cmp.Or(err, f.Sync())
	info, serr := f.Stat()
	return info, cmp.Or(err, serr, f.Close())
}

// asLeft: now is the file that was left there, not touched since.
func asLeft(now, left os.FileInfo) bool {
	return left != nil && now.Mode().IsRegular() && os.SameFile(now, left) && now.Size() == left.Size() && now.ModTime().Equal(left.ModTime())
}
