// sync_unix.go: syncing a directory after a rename
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package atomicfile

import "os"

// SyncDir makes a rename into dir (of root) durable: the directory the
// name is in, not root's own (audit 11/12: a file written in a
// subdirectory synced the root, and its rename could be lost).
func SyncDir(root *os.Root, dir string) error {
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
