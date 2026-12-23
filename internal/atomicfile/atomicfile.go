// atomicfile.go: replacing a file so that readers see old or new, never half
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package atomicfile writes a file inside an os.Root atomically: a new
// temporary file, synced, renamed over the old one, then the directory
// synced so the rename itself survives a crash.
package atomicfile

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Write replaces name in root with data, mode 0600.
func Write(root *os.Root, name string, data []byte) error {
	return write(root, name, data, 0o600, false)
}

// WriteMode replaces name in root with data, mode perm: a person's file
// rewritten keeps the mode it had (a card's, 0644 in a shared folder).
// The mode is set past the umask where the file system takes one: a
// drive that refuses it (FAT, a share) keeps its own.
func WriteMode(root *os.Root, name string, data []byte, perm os.FileMode) error {
	return write(root, name, data, perm, true)
}

// WriteFrom replaces name in root with what r gives, mode 0600, read as
// it goes: a large file (a video kept) never whole in memory.
func WriteFrom(root *os.Root, name string, r io.Reader) error {
	return writeFrom(root, name, r, 0o600, false)
}

func write(root *os.Root, name string, data []byte, perm os.FileMode, chmod bool) error {
	return writeFrom(root, name, bytes.NewReader(data), perm, chmod)
}

func writeFrom(root *os.Root, name string, r io.Reader, perm os.FileMode, chmod bool) error {
	// Beside the file, in its own directory: a rename stays within one
	// directory, and the temporary name is hidden; short, whatever the
	// file's (audit 19/12: a name near the bound had none that fit).
	// filepath, not path: a name joined with filepath has \ on Windows.
	tmp := filepath.Join(filepath.Dir(name), ".ringil-"+strings.ToLower(rand.Text()[:12])+".tmp")
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|lockfile.NoFollow, perm)
	if err != nil {
		return err
	}
	if chmod {
		_ = f.Chmod(perm) // the umask's bits back; best effort, as said
	}
	if err := fill(f, r); err != nil {
		return discard(err, root, tmp)
	}
	if err := Retry(func() error { return root.Rename(tmp, name) }); err != nil {
		return discard(err, root, tmp)
	}
	return SyncDir(root, filepath.Dir(name))
}

// discard removes the temporary file, keeping the first failure.
func discard(err error, root *os.Root, tmp string) error {
	if rerr := root.Remove(tmp); rerr != nil {
		return &cleanupError{err: err, cleanup: rerr}
	}
	return err
}

type cleanupError struct{ err, cleanup error }

func (e *cleanupError) Error() string { return e.err.Error() + " (cleanup: " + e.cleanup.Error() + ")" }
func (e *cleanupError) Unwrap() error { return e.err }

func fill(f *os.File, r io.Reader) error {
	_, err := io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
