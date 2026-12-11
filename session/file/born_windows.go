// born_windows.go: when a session's file was made, on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package file

import (
	"os"
	"syscall"
	"time"
)

// born is when the file was made: its creation time, which Windows keeps.
func born(_, _ string, info os.FileInfo) time.Time {
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && d.CreationTime.Nanoseconds() > 0 {
		return time.Unix(0, d.CreationTime.Nanoseconds())
	}
	return info.ModTime()
}
