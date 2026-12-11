//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris)

// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package filestamp

import "os"

// changed is nothing where the system gives no status change time
// (Windows: the modification time and size alone).
func changed(os.FileInfo) string { return "" }
