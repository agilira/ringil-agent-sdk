// configfile.go: the user's settings files, read and written safely
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package configfile reads and changes the files of settings that are the
// user's own: never through a link to elsewhere, never one others can write, and with
// what was there kept beside them.
package configfile

import (
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// ReadPrivate reads a regular file of the user's, not writable by others,
// checking the file it opened rather than the path, and following no
// symbolic link out of its folder. One over MaxSize is refused, never cut: what
// is read may be written back.
func ReadPrivate(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.OpenFile(filepath.Base(path), os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || lockfile.CheckPrivate(info) != nil {
		return nil, errors.New(clierr.Usage, "the configuration must be a regular file of yours, not writable by others")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err == nil && len(data) > MaxSize {
		return nil, errors.New(clierr.Usage, "the file is over 1 MiB")
	}
	return data, err
}

// MaxSize bounds a file of settings or instructions.
const MaxSize = 1 << 20

// Edit sets and removes values of W, keeping the first error in Err.
type Edit struct {
	W   *argus.ConfigWriter
	Err error
}

// Set sets key to value; nil or "" removes it.
func (e *Edit) Set(key string, value interface{}) {
	if e.Err != nil {
		return
	}
	if value == nil || value == "" {
		if !e.W.DeleteValue(key) && e.W.GetValue(key) != nil {
			// There, but argus would not remove it (an alias, a key merged
			// with <<): left, the run would use the old value (audit 22/11).
			e.Err = errors.New(clierr.Usage, key+" is an alias or merged from another entry: change it by hand")
		}
		return
	}
	e.Err = e.W.SetValue(key, value)
}

// Merge sets the pairs under prefix; an empty value removes its key (a
// Mem0 url left from before, when the memory is now SQLite).
func (e *Edit) Merge(prefix string, pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		e.Set(prefix+"."+pairs[i], pairs[i+1])
	}
}

// DropEmpty removes key when nothing is left under it.
func (e *Edit) DropEmpty(key string) {
	if m, ok := e.W.GetValue(key).(map[string]interface{}); ok && len(m) == 0 {
		e.Set(key, nil)
	}
}

// KeepBackup copies the file, if any, beside it: a backup of its own for
// every run, so the first, hand-written file is never overwritten (audit
// 22/11). Its name has a random part, and it is made new (O_EXCL, 0600):
// a file already there, or a link planted under the name, is never
// written through (audit 27/11).
func KeepBackup(path string) error {
	old, err := os.ReadFile(path) // #nosec G304 G703 -- the user's own configuration (--config or the default)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot read "+path)
	}
	f, err := newBackup(path)
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot keep the old "+path)
	}
	_, err = f.Write(old)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot keep the old "+path)
	}
	return nil
}

// newBackup makes path.bak-<date>-<time>-<random>, new.
func newBackup(path string) (*os.File, error) {
	var err error
	for range 3 {
		var f *os.File
		if f, err = os.OpenFile(path+".bak-"+time.Now().Format("20060102-150405")+"-"+rand.Text()[:8], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil { // #nosec G304 G703 -- beside the user's own configuration
			return f, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
	}
	return nil, err
}
