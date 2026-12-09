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
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"
)

// ErrTrash: the file cannot go to the trash; it is where it was.
const ErrTrash errors.ErrorCode = "TRASH"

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
	if err := move(abs); err != nil {
		return errors.Wrap(err, ErrTrash, "cannot move the file to the trash")
	}
	return nil
}
