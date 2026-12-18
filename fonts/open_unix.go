// open_unix.go: a font file opened without waiting
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package fonts

import (
	"os"
	"syscall"
)

// openFont opens path to read, never waiting on it: a pipe named as a
// font, even one put there between a look and the open (red team 18/12),
// opens at once and is then seen not to be a file.
func openFont(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) // #nosec G304 -- a font in the system's fonts' folders
}
