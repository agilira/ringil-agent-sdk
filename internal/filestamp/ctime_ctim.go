//go:build linux || openbsd || dragonfly || solaris

// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package filestamp

import "syscall"

// ctime is the status change time; its fields are 32 bits on some
// (linux/386, linux/arm), hence the widening.
func ctime(st *syscall.Stat_t) (int64, int64) {
	return int64(st.Ctim.Sec), int64(st.Ctim.Nsec) //nolint:unconvert // 32 bits on some
}
