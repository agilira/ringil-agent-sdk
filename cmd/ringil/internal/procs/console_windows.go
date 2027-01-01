// console_windows.go: a program with no console of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package procs

import (
	"os/exec"
	"syscall"
)

// HideConsole keeps PowerShell's console from showing (CREATE_NO_WINDOW):
// only its dialog does.
func HideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
