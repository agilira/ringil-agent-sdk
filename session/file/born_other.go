// born_other.go: when a session's file was made, where the system keeps
// no birth
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !linux && !darwin && !windows

package file

import (
	"os"
	"time"
)

// born is when the file last changed: the system keeps no birth.
func born(_, _ string, info os.FileInfo) time.Time {
	return info.ModTime()
}
