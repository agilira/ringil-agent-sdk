// open_other.go: a font file opened
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !unix

package fonts

import "os"

// openFont opens path to read (no pipes among a system's fonts here).
func openFont(path string) (*os.File, error) {
	return os.Open(path) // #nosec G304 -- a font in the system's fonts' folders
}
