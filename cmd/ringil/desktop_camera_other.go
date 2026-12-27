//go:build desktop && !windows && !(darwin && cgo) && !(linux && cgo && !gtk3 && !purego)

// desktop_camera_other.go: a build with no way to take a page's picture
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

// windowCamera: none.
func windowCamera() shooter { return nil }
