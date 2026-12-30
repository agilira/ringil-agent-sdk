// file.go: an artifact's file, where it is now
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/filestamp"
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

// IsThere: a's file is at the very path added, a regular one, through no
// link. The file is not read.
func IsThere(a Artifact) bool {
	info, err := os.Lstat(a.Path)
	return err == nil && info.Mode().IsRegular() && unlinked(a.Path)
}

// StateOf says whether a's file is still there and as it was added: there
// means a regular file at the very path added, through no link (a folder
// of its path swapped for a link leads elsewhere: missing). Files up to
// maxStateHash are checked by SHA-256 too, so same-size edits are caught.
func StateOf(a Artifact) string {
	info, err := os.Lstat(a.Path)
	switch {
	case !IsThere(a):
		return Missing
	case err != nil: // gone meanwhile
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
	return filestamp.Of(info) // its time, size and (where said) change: a time set back is another version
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
// as Read; the caller closes it. Whether it changed is StateOf's, asked
// apart: not hashed at each range a player asks (11/12).
func Open(a Artifact) (*os.File, error) {
	f, _, err := open(a)
	return f, err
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

// Refresh brings the artifacts of the file at path along with it, after
// an edit by the agent (13/12: an artifact is its file, which the agent
// goes on improving): their size, digest and when they changed, in every
// scope that keeps it; title, Created and Opened stay; the run's chat
// is told of its own. A path no artifact has, or a file gone, changes
// nothing.
func Refresh(ctx context.Context, s Store, path string) error {
	all, err := s.List(ctx, "")
	if err != nil {
		return err
	}
	for _, a := range all {
		if a.Path == path {
			if err := refreshOne(ctx, s, a); err != nil {
				return err
			}
		}
	}
	return nil
}

// refreshOne brings a along with its file, when it changed; the run's
// chat, when it is a's, is told (WithPublished): it opens it again,
// changed (14/12, Antonio).
func refreshOne(ctx context.Context, s Store, a Artifact) error {
	size, sum, err := digest(a)
	if err != nil || size == a.Size && sum == a.SHA256 {
		return nil //nolint:nilerr // a file gone is the list's to say, not an edit's
	}
	edited, err := s.Edited(ctx, a.ID, size, sum)
	if errors.HasCode(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if scope, ok := ScopeOf(ctx); ok && edited.Scope == scope {
		published(ctx, edited)
	}
	return nil
}

// SentAt is the file at path, sent by the person in scope, as an artifact
// to Add: its kind, its size and its digest read from it.
func SentAt(scope, path, title string) (Artifact, error) {
	a := Artifact{Path: path, Title: title, Scope: scope, By: "user", Sent: true}
	a.Kind, a.Language = KindOf(path, "")
	a.MediaType = "application/octet-stream"
	if a.Kind == PDF {
		a.MediaType = "application/pdf" // shown by the browser, never downloaded
	}
	var err error
	a.Size, a.SHA256, err = digest(a)
	return a, err
}

// digest is the size and SHA-256 of a's file, read where it was added.
func digest(a Artifact) (int64, string, error) {
	f, _, err := open(a)
	if err != nil {
		return 0, "", err
	}
	defer closeFile(f)
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", errors.Wrap(err, ErrIO, "cannot read the file")
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}
