// trash.go: a file to the computer's trash
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package trash moves a file to the computer's trash, where the person
// takes it back as from any program's delete:
//
//	Linux, BSD  the freedesktop.org trash: $XDG_DATA_HOME/Trash, or the
//	            disk's own .Trash-$uid for a file on another disk
//	macOS       the Finder's trash (the system's trash command, else the
//	            Finder itself)
//	Windows     the Recycle Bin; a disk without one asks before deleting
package trash

import (
	stderrors "errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"
)

// Error codes: in each case the file is where it was.
const (
	// ErrTrash: the file cannot go to the trash (no permission, in use…).
	ErrTrash errors.ErrorCode = "TRASH"
	// ErrNoTrash: the system, or the file's disk, has no trash it can go
	// to: only a delete for good takes it away, the person asked first.
	ErrNoTrash errors.ErrorCode = "TRASH_NONE"
	// ErrCancelled: the person said no in the system's own dialog
	// (Windows asks before a delete for good on a disk without a Recycle
	// Bin).
	ErrCancelled errors.ErrorCode = "TRASH_CANCELLED"
)

// errNone and errCancelled mark what move answers in those two cases.
var (
	errNone      = stderrors.New("no trash for this file")
	errCancelled = stderrors.New("the delete was cancelled")
)

// mover is the system's move; tests replace it.
var mover = move

// noTrash is err, the reason a file has no trash to go to.
func noTrash(err error) error { return fmt.Errorf("%w: %w", errNone, err) }

// Move moves the file or folder at path to the trash. A link goes
// itself, never what it leads to.
func Move(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return errors.Wrap(err, ErrTrash, "cannot find the file")
	}
	if _, err := os.Lstat(abs); err != nil {
		return errors.Wrap(err, ErrTrash, "cannot find the file")
	}
	if err := mover(abs); err != nil {
		switch {
		case stderrors.Is(err, errNone):
			return errors.Wrap(err, ErrNoTrash, "there is no trash for the file")
		case stderrors.Is(err, errCancelled):
			return errors.Wrap(err, ErrCancelled, "the delete was cancelled")
		}
		return errors.Wrap(err, ErrTrash, "cannot move the file to the trash")
	}
	return nil
}
