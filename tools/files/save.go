// save.go: a new file made by a tool, never over another
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// Bounds of SaveNew: a file it writes (a 4K image, a clip), and the
// names it tries.
const (
	maxSave   = 256 << 20
	maxNumber = 99
)

// SaveNew implements [Workspace].
func (w *workspace) SaveNew(ctx context.Context, path string, data []byte) (string, error) {
	if len(data) == 0 || len(data) > maxSave {
		return "", agent.ToolError(ErrInput, "A file saved is 1 byte to 256 MiB.")
	}
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	for i := 1; i <= maxNumber; i++ {
		name := path
		if i > 1 {
			name = stem + "-" + strconv.Itoa(i) + ext
		}
		real, taken, err := w.saveAs(ctx, name, data)
		if err != nil || !taken {
			return real, err
		}
	}
	return "", agent.ToolError(ErrInput, "There are already "+strconv.Itoa(maxNumber)+" files of that name: choose another.")
}

// saveAs creates the file at name with data; taken when something,
// whatever it is, has the name. The file is created exclusively (O_EXCL),
// so neither another call nor another program is ever written over.
func (w *workspace) saveAs(ctx context.Context, name string, data []byte) (string, bool, error) {
	dir, base, real, err := w.newPlace(ctx, name)
	if err != nil {
		return "", false, err
	}
	defer closeRoot(dir)
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	f, err := dir.OpenFile(base, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 -- a file of the person's own folder, made as their editor makes one
	if err != nil {
		if taken(dir, base, err) {
			return "", true, nil
		}
		return "", false, statError(err)
	}
	if err := writeAll(f, data); err != nil {
		_ = dir.Remove(base) // ours, half written: not left behind
		return "", false, statError(err)
	}
	w.remember(real, stamp{sum: sha256.Sum256(data), whole: true})
	return real, false, nil
}

// taken: the create failed because something has the name (Windows
// answers a directory of the name with "access denied", not "exists").
func taken(dir *os.Root, base string, err error) bool {
	if errors.Is(err, fs.ErrExist) {
		return true
	}
	_, statErr := dir.Lstat(base)
	return statErr == nil
}

// writeAll writes data to f, synced, and closes it.
func writeAll(f *os.File, data []byte) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// CanSave implements [Workspace].
func (w *workspace) CanSave(ctx context.Context, path string) error {
	_, _, err := w.checkNew(ctx, path)
	return err
}

// checkNew resolves path and validates that a new file can be created
// there without touching the filesystem.
func (w *workspace) checkNew(ctx context.Context, path string) (abs, base string, err error) {
	abs, err = w.resolve(ctx, path)
	if err != nil {
		return "", "", err
	}
	base = filepath.Base(abs)
	if base == "." || base == string(filepath.Separator) {
		return "", "", agent.ToolError(ErrInput, "Give a file path, not a directory.")
	}
	if err := shortName(base); err != nil {
		return "", "", err
	}
	if err := w.refusedNew(pathsec.Real(abs)); err != nil {
		return "", "", err
	}
	return abs, base, nil
}

// newPlace is the directory a new file at path goes in, opened through
// its grant (made when missing), with the file's name and real path. A
// path excluded or protected is refused: a tool that makes files writes
// no one's rules or settings, and so asks no one.
func (w *workspace) newPlace(ctx context.Context, path string) (dir *os.Root, base, real string, err error) {
	abs, base, err := w.checkNew(ctx, path)
	if err != nil {
		return nil, "", "", err
	}
	dir, realDir, err := w.writeDir(filepath.Dir(abs), true)
	if err != nil {
		return nil, "", "", err
	}
	real = filepath.Join(realDir, base)
	if err := w.refusedNew(real); err != nil {
		closeRoot(dir)
		return nil, "", "", err
	}
	return dir, base, real, nil
}

// refusedNew says why a new file may not be at real: outside a grant,
// excluded, protected.
func (w *workspace) refusedNew(real string) error {
	switch {
	case !w.inGrant(filepath.Dir(real)):
		return agent.ToolError(ErrOutside, "That path leads outside the granted directories.")
	case w.readOnlyAt(real):
		return readOnlyError()
	case w.policy.excluded(real):
		return excludedError()
	case w.protects(real):
		return agent.ToolError(ErrProtected, w.display(real)+" holds people's own rules or settings: a file made by a tool is not saved there.")
	}
	return nil
}

// inGrant: dir is inside a granted directory.
func (w *workspace) inGrant(dir string) bool {
	_, ok := w.grantOf(dir)
	return ok
}
