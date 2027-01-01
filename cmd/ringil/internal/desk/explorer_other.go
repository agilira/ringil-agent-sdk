// explorer_other.go: stub for Windows Explorer selection outside Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package desk

import "os/exec"

func explorerSelect(path string) *exec.Cmd {
	return exec.Command("explorer", "/select,"+path) // #nosec G204 -- unused outside Windows
}
