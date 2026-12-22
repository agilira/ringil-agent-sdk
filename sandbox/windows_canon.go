// windows_canon.go: paths as the objects Windows opens
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"
)

// Windows reaches one file by many names: in another case, by its short
// 8.3 name, through a substituted drive. The sandbox decides on what a
// path is, not how it is written: every granted, hidden, read-only and
// protected path is first turned into the one name Windows itself gives
// the object (GetFinalPathNameByHandle), and compared by that.

// finalPath is the name Windows gives the object at p, the last
// component not followed when it is a link or junction.
func finalPath(p string) (string, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameDOS) // #nosec G115 -- a buffer we sized
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return plainDOS(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

// volumeNameDOS asks for a drive-letter name (winbase.h: VOLUME_NAME_DOS).
const volumeNameDOS = 0

// plainDOS drops the \\?\ prefix Windows writes final names with.
func plainDOS(p string) string {
	if rest, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// canonical is p's final name, or p itself, cleaned, when nothing is
// there yet.
func canonical(p string) string {
	if f, err := finalPath(p); err == nil {
		return f
	}
	return filepath.Clean(p)
}

// canonRels turns each of a mount's kept paths into its final name
// relative to the mount (at real, already final). One that leads out of
// the mount (through a junction on the way or at the leaf) or into the
// sandbox's ledger is refused; one not there is kept as written.
func canonRels(real string, rels []string, ledger string) ([]string, error) {
	out := make([]string, 0, len(rels))
	for _, rel := range rels {
		c, err := canonRel(real, rel, ledger)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// canonRel is rel, inside the mount at real, by its final names.
func canonRel(real, rel, ledger string) (string, error) {
	full := filepath.Join(real, filepath.FromSlash(rel))
	if _, err := os.Lstat(full); err != nil {
		return rel, nil
	}
	c, err := finalPath(full)
	if err != nil {
		return "", errors.New(ErrGrant, "cannot open kept path "+full)
	}
	r, err := filepath.Rel(pathKey(real), pathKey(c))
	if err != nil || !filepath.IsLocal(r) {
		return "", errors.New(ErrGrant, "a kept path leads out of its mount: "+full)
	}
	if within(c, ledger) {
		return "", errors.New(ErrGrant, "the sandbox's own ledger cannot be kept or granted: "+full)
	}
	if err := checkLeafReparse(real, full, ledger); err != nil {
		return "", err
	}
	if orig, err := filepath.Rel(real, c); err == nil && filepath.IsLocal(orig) {
		r = orig
	}
	return filepath.ToSlash(r), nil
}

// checkLeafReparse rejects a kept path that is itself a reparse point
// whose resolved target leaves real or enters ledger.
func checkLeafReparse(real, full, ledger string) error {
	h, isReparse, err := openSecurityHandle(full, 0)
	if err != nil {
		return errors.New(ErrGrant, "cannot open kept path "+full)
	}
	_ = windows.CloseHandle(h)
	if !isReparse {
		return nil
	}
	target, err := filepath.EvalSymlinks(full)
	if err == nil {
		target, err = finalPath(target)
	}
	if err != nil {
		return errors.New(ErrGrant, "a kept path leads out of its mount: "+full)
	}
	r, err := filepath.Rel(pathKey(real), pathKey(target))
	if err != nil || !filepath.IsLocal(r) {
		return errors.New(ErrGrant, "a kept path leads out of its mount: "+full)
	}
	if within(target, ledger) {
		return errors.New(ErrGrant, "the sandbox's own ledger cannot be kept or granted: "+full)
	}
	return nil
}
