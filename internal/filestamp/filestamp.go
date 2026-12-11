// Package filestamp tells one state of a file from another: its
// modification time and size, and where the system says them, its
// status change time and its inode. A modification time can be set back
// (cp -p, rsync -t, touch -r) and is a coarse tick on some disks; a
// status change time cannot, and changes at each write or rename
// (audit 11/12: a file replaced keeping its time and size read as the
// same).
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0
package filestamp

import (
	"os"
	"strconv"
)

// Of is info's stamp: equal for the same state of the same file.
func Of(info os.FileInfo) string {
	return strconv.FormatInt(info.ModTime().UnixNano(), 36) + "-" + strconv.FormatInt(info.Size(), 36) + changed(info)
}
