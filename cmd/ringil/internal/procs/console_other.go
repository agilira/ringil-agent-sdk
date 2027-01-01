// console_other.go: no console to hide outside Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package procs

import "os/exec"

// HideConsole: only Windows opens a console for a program.
func HideConsole(*exec.Cmd) {}
