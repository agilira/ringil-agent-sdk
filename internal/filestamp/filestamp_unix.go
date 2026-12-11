//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris

// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package filestamp

import (
	"os"
	"strconv"
	"syscall"
)

// changed is the status change time and the inode, where the system
// gives them.
func changed(info os.FileInfo) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	sec, nsec := ctime(st)
	return "-" + strconv.FormatInt(sec, 36) + "." + strconv.FormatInt(nsec, 36) + "-" + strconv.FormatUint(uint64(st.Ino), 36) // #nosec G115 -- an inode number, never negative
}
