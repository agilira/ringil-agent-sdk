// darwin.go: the Finder's trash, on macOS
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build darwin

package trash

import (
	"os"
	"os/exec"
)

// systemTrash is macOS's own command (macOS 15 and on): the Finder's
// trash, with Put Back, and no permission asked.
const systemTrash = "/usr/bin/trash"

// move asks macOS: its trash command, else the Finder by AppleScript,
// the path given as an argument, never in the script. The trash folder
// itself is closed to programs without Full Disk Access, so the file is
// never renamed into it.
func move(path string) error {
	if _, err := os.Stat(systemTrash); err == nil {
		return run(exec.Command(systemTrash, path))
	}
	return run(exec.Command("/usr/bin/osascript",
		"-e", "on run argv",
		"-e", `tell application "Finder" to delete (POSIX file (item 1 of argv) as alias)`,
		"-e", "end run", path))
}

func run(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) > 0 {
		return &cmdError{err: err, out: string(out)}
	}
	return err
}

type cmdError struct {
	err error
	out string
}

func (e *cmdError) Error() string { return e.err.Error() + ": " + e.out }
func (e *cmdError) Unwrap() error { return e.err }
