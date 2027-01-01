// explorer_windows.go: showing a file in Explorer on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package desk

import (
	"os/exec"
	"strings"
	"syscall"
)

// explorerSelect opens Explorer with path selected. Explorer's own command
// line parser ignores /select when Go quotes "/select,C:\path with spaces"
// as one argument, so CmdLine quotes only the path after the comma.
func explorerSelect(path string) *exec.Cmd {
	clean := strings.ReplaceAll(path, `"`, "")
	cmd := exec.Command("explorer") // #nosec G204 -- the system's file manager, no shell
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer /select,"` + clean + `"`}
	return cmd
}
