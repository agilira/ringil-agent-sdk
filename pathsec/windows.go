// windows.go: Windows' own rules for a path, checked on any system
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pathsec

import (
	"strings"

	"github.com/agilira/go-errors"
)

// Windows checks raw by Windows' rules. It is a function of the string
// only, so it is tested on every system; Validate and Resolve call it on
// Windows. Refused:
//   - a volume that is not a drive letter: \\server\share, \\?\, \\.\,
//     \??\ (a share hands the user's credentials to its server; the
//     others reach devices and pass the checks Windows makes on names);
//   - a drive with no folder after it (C:x, C:): the drive's current
//     folder, unknown here, and joined to a folder a stream;
//   - a colon past the drive letter: an NTFS stream (file:stream);
//   - a name Windows keeps for a device, in any part of the path.
func Windows(raw string) error {
	p := strings.ReplaceAll(raw, "/", `\`)
	switch {
	case strings.HasPrefix(p, `\\`), strings.HasPrefix(p, `\??\`):
		return errors.New(ErrUnsafe, "the path names a share or a device, not a folder on a drive")
	case driveLen(p) == 2 && (len(p) == 2 || p[2] != '\\'):
		return errors.New(ErrUnsafe, "the path is from a drive's current folder (C:x): name the folder")
	case strings.Contains(p[min(len(p), driveLen(p)):], ":"):
		return errors.New(ErrUnsafe, "the path holds a colon past its drive: an NTFS stream")
	}
	for part := range strings.SplitSeq(p[driveLen(p):], `\`) {
		if reserved(part) {
			return errors.New(ErrUnsafe, "the path holds "+part+", a name Windows keeps for a device")
		}
	}
	return nil
}

// driveLen is the length of p's drive ("C:"), 0 without one.
func driveLen(p string) int {
	if len(p) >= 2 && p[1] == ':' && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z' {
		return 2
	}
	return 0
}

// devices are the names Windows keeps, whatever the folder: with an
// extension too (NUL.txt), in any case, with trailing dots or spaces.
var devices = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
	for _, d := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
		m["COM"+d], m["LPT"+d] = true, true
	}
	return m
}()

// reserved: part is a device's name for Windows.
func reserved(part string) bool {
	name := strings.TrimRight(part, ". ")
	if i := strings.IndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	return devices[strings.ToUpper(strings.TrimRight(name, " "))]
}
