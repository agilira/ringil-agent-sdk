// nonblock_unix.go: opening without blocking on FIFOs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package main

import "syscall"

// nonBlock makes opening a FIFO return at once instead of waiting for a
// writer; readBounded then refuses anything that is not a regular file.
const nonBlock = syscall.O_NONBLOCK
