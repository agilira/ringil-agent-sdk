// move_other_test.go: the real trash, on macOS and Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build darwin || windows

package trash

import (
	"os"
	"testing"
)

// trashHere: the system's own trash, which a test cannot move: only in
// CI, never a developer's.
func trashHere(t *testing.T) string {
	if os.Getenv("CI") == "" {
		t.Skip("would leave a file in this computer's trash")
	}
	return ""
}
