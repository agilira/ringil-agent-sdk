//go:build desktop && !windows && !(darwin && cgo) && !(linux && cgo && !gtk3 && !purego)

// browser_other.go: a build with no way to take a page's picture
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

// Browser: none.
func Browser() Shooter { return nil }

// Press prints none.
func Press() Printer { return nil }
