// copy.go: a file or a folder copied to a new place
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"cmp"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// maxCopied bounds the files of a folder CopyNew copies.
const maxCopied = 5000

// Seen implements [Workspace].
func (w *workspace) Seen(path string) bool {
	_, ok := w.seenStamp(pathsec.Real(path))
	return ok
}

// CopyNew implements [Workspace].
func (w *workspace) CopyNew(ctx context.Context, from, path string) (string, error) {
	from = pathsec.Real(from)
	if !w.inGrant(from) || w.policy.excluded(from) {
		return "", agent.ToolError(ErrOutside, "That path is not one to copy from.")
	}
	info, err := os.Lstat(from)
	if err != nil {
		return "", statError(err)
	}
	if info.Mode().IsRegular() {
		return w.copyFile(ctx, from, path)
	}
	if !info.IsDir() {
		return "", agent.ToolError(ErrInput, "Only a file or a folder is copied.")
	}
	return w.copyFolder(ctx, from, path)
}

// copySeen transfers the read stamp of from to real, or clears it when from
// was never read.
func (w *workspace) copySeen(from, real string) {
	s, ok := w.seenStamp(from)
	w.mu.Lock()
	defer w.mu.Unlock()
	if ok {
		w.seen[real] = s
	} else {
		delete(w.seen, real) // written, not read: the model does not know it
	}
}

// copyFile copies the file at from, what is known of it with it.
func (w *workspace) copyFile(ctx context.Context, from, path string) (string, error) {
	data, err := readWhole(from)
	if err != nil {
		return "", err
	}
	real, err := w.SaveNew(ctx, path, data)
	if err != nil {
		return "", err
	}
	w.copySeen(from, real)
	w.copied(real, data)
	return real, nil
}

// readWhole is the file at from, a regular one through no link, no larger
// than one saved.
func readWhole(from string) ([]byte, error) {
	f, err := os.OpenFile(from, os.O_RDONLY|nonBlock|lockfile.NoFollow, 0) // #nosec G304 -- a path in a grant, checked
	if err != nil {
		return nil, statError(err)
	}
	defer closeQuiet(f)
	data, err := io.ReadAll(io.LimitReader(f, maxSave+1))
	if err != nil {
		return nil, statError(err)
	}
	if len(data) > maxSave {
		return nil, agent.ToolError(ErrInput, "The file is larger than 256 MiB: it is not copied.")
	}
	return data, nil
}

// copyFolder copies the folder at from to a new one: all of it, or none.
func (w *workspace) copyFolder(ctx context.Context, from, path string) (string, error) {
	files, err := w.toCopy(ctx, from)
	if err != nil {
		return "", err
	}
	to, err := w.newFolder(ctx, path)
	if err != nil {
		return "", err
	}
	for _, rel := range files {
		at := filepath.Join(to, rel)
		if w.refusedNew(at) != nil {
			continue // a secret, or rules that would come into force there
		}
		if err := w.copyInto(ctx, filepath.Join(from, rel), at); err != nil {
			_ = os.RemoveAll(to) // ours, half made
			return "", err
		}
	}
	return to, nil
}

// copyInto copies one file of a folder; an empty one too, that SaveNew
// does not write.
func (w *workspace) copyInto(ctx context.Context, from, at string) error {
	if info, err := os.Lstat(from); err == nil && info.Size() == 0 {
		dir, base, real, err := w.newPlace(ctx, at)
		if err != nil {
			return err
		}
		defer closeRoot(dir)
		if err := dir.WriteFile(base, nil, 0o644); err != nil { // #nosec G306 -- a file of the person's own folder
			return err
		}
		w.copySeen(from, real)
		return nil
	}
	_, err := w.copyFile(ctx, from, at)
	return err
}

// toCopy are the regular files in from, relative to it, bounded in number
// and size.
func (w *workspace) toCopy(ctx context.Context, from string) ([]string, error) {
	var out []string
	var size int64
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return cmp.Or(err, ctx.Err())
		}
		if !d.Type().IsRegular() || w.policy.excluded(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if out, size = append(out, rel), size+info.Size(); len(out) > maxCopied || size > maxSave {
			return agent.ToolError(ErrInput, "The folder is too large to copy: at most 5000 files and 256 MiB.")
		}
		return err
	})
	return out, err
}

// newFolder makes the folder at path, or the first free -2, -3… of it.
func (w *workspace) newFolder(ctx context.Context, path string) (string, error) {
	for i := 1; i <= maxNumber; i++ {
		dir, base, real, err := w.newPlace(ctx, numbered(path, "", i))
		if err != nil {
			return "", err
		}
		err = dir.Mkdir(base, 0o755) // #nosec G301 -- a folder of the person's own
		had := err != nil && taken(dir, base, err)
		closeRoot(dir)
		if err == nil {
			return real, nil
		}
		if !had {
			return "", statError(err)
		}
	}
	return "", agent.ToolError(ErrInput, "There are too many folders of that name: choose another.")
}
