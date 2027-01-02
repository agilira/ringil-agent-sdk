//go:build desktop && linux && cgo && !gtk3 && !purego

// page_cgo.go: what the window's browser says of the page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pagewatch

import "C"

import "sync/atomic"

// told is who hears it: the program has one window. Written and read on
// the window's thread.
var told func()

// asked is what the window's thread is to call (Ask).
var asked atomic.Pointer[func()]

//export ringilPageFell
func ringilPageFell() { told() }

//export ringilAsked
func ringilAsked() { (*asked.Load())() }
