// held_other.go: a file another program holds is no obstacle here
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package atomicfile

// Retry does what do does: only Windows refuses a file another program
// has open.
func Retry(do func() error) error { return do() }
