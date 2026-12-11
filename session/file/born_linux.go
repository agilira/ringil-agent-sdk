// born_linux.go: when a session's file was made, on Linux
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package file

import (
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// born is when file of dir was made: its birth, where the file system
// keeps one (statx), else when it last changed.
func born(dir, file string, info os.FileInfo) time.Time {
	var st unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, filepath.Join(dir, file), unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &st)
	if err != nil || st.Mask&unix.STATX_BTIME == 0 {
		return info.ModTime()
	}
	return time.Unix(st.Btime.Sec, int64(st.Btime.Nsec))
}
