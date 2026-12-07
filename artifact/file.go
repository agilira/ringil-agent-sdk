// file.go: an artifact's file, where it is now
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/agilira/go-errors"
)

// States of an artifact's file.
const (
	// Present: the file is where it was added, of the same size.
	Present = "present"
	// Changed: it is there, of another size (edited since).
	Changed = "changed"
	// Missing: it was moved or deleted, or a link or a folder took its
	// place.
	Missing = "missing"
)

// maxStateHash bounds the file size StateOf hashes to catch in-place
// edits that kept the same byte length.
const maxStateHash = 4 << 20

// StateOf says whether a's file is still there and as it was added: there
// means a regular file at the very path added, through no link (a folder
// of its path swapped for a link leads elsewhere: missing). Files up to
// maxStateHash are checked by SHA-256 too, so same-size edits are caught.
func StateOf(a Artifact) string {
	info, err := os.Lstat(a.Path)
	switch {
	case err != nil || !info.Mode().IsRegular() || !unlinked(a.Path):
		return Missing
	case info.Size() != a.Size:
		return Changed
	case info.Size() <= maxStateHash:
		return digestState(a)
	}
	return Present
}

func digestState(a Artifact) string {
	f, _, err := open(a)
	if err != nil {
		return Missing
	}
	defer closeFile(f)
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, maxStateHash+1)); err != nil {
		return Missing
	}
	if hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return Changed
	}
	return Present
}

// VersionOf is the file as it is now, its modification time and size:
// it changes whenever the file is written, so that a view of it knows to
// read it again (an artifact edited under an open panel, 07/12). "" when
// the file is not there.
func VersionOf(a Artifact) string {
	info, err := os.Lstat(a.Path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return strconv.FormatInt(info.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(info.Size(), 36)
}

// unlinked says whether path goes through no link.
func unlinked(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	return err == nil && real == path
}

// Read reads a's file, at most max bytes. It reads only a regular file
// at the very path added: one whose path now goes through a link reads
// nothing (ErrMissing), so that an anchor never leads elsewhere. changed
// says the content is not the one added.
func Read(a Artifact, max int64) (data []byte, changed bool, err error) {
	f, size, err := open(a)
	if err != nil {
		return nil, false, err
	}
	defer closeFile(f)
	if size > max {
		return nil, false, errors.New(ErrInput, "the file is too large to show")
	}
	data, err = io.ReadAll(io.LimitReader(f, max+1))
	switch {
	case err != nil:
		return nil, false, errors.Wrap(err, ErrIO, "cannot read the file")
	case int64(len(data)) > max:
		return nil, false, errors.New(ErrInput, "the file is too large to show")
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]) != a.SHA256, nil
}

// Open opens a's file to be read in parts (a video played, sought in
// ranges): only a regular file at the very path added, through no link,
// as Read; the caller closes it. changed says the file is not as added,
// as StateOf checks it, without reading it whole.
func Open(a Artifact) (f *os.File, changed bool, err error) {
	f, _, err = open(a)
	if err != nil {
		return nil, false, err
	}
	return f, StateOf(a) == Changed, nil
}

// open opens a's file only where it was added: a regular file whose path
// goes through no link, the one opened being the one looked at.
func open(a Artifact) (*os.File, int64, error) {
	gone := errors.New(ErrMissing, "the file is no longer there")
	before, err := os.Lstat(a.Path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, 0, gone
	}
	if !unlinked(a.Path) {
		return nil, 0, gone
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return nil, 0, gone
	}
	if after, err := f.Stat(); err != nil || !os.SameFile(before, after) {
		closeFile(f)
		return nil, 0, gone
	}
	return f, before.Size(), nil
}
