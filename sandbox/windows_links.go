// windows_links.go: the names of a file with more than one
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procFindFirstFileName = kernel32.NewProc("FindFirstFileNameW")
	procFindNextFileName  = kernel32.NewProc("FindNextFileNameW")
)

// linkNames are every name of the file at p, as full paths.
func linkNames(p string) ([]string, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return nil, err
	}
	volume := filepath.VolumeName(p)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(windows.MAX_LONG_PATH)
	// #nosec G103 -- the Windows call's own convention: a UTF-16 string, a sized buffer
	h, _, cerr := procFindFirstFileName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0])))
	if windows.Handle(h) == windows.InvalidHandle {
		return nil, cerr
	}
	defer func() { _ = windows.FindClose(windows.Handle(h)) }()
	var names []string
	for {
		names = append(names, volume+windows.UTF16ToString(buf[:size]))
		size = windows.MAX_LONG_PATH
		// #nosec G103 -- as above
		ok, _, cerr := procFindNextFileName.Call(h, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0])))
		if ok == 0 {
			if cerr == windows.ERROR_HANDLE_EOF {
				return names, nil
			}
			return nil, cerr
		}
	}
}

// zones say what access a name gets: the mounts, their kept paths, the
// protected paths.
type zones struct {
	grants    []windowsGrant
	protected []string
}

// restricted says whether the names of one file do not all get the same
// access: one is hidden, read-only, protected, or the mounts holding
// them differ.
func (z zones) restricted(names []string) bool {
	first := ""
	for i, n := range names {
		zone, kept := z.zoneOf(canonical(n))
		if kept {
			return true
		}
		if i == 0 {
			first = zone
		} else if zone != first {
			return true
		}
	}
	return false
}

// zoneOf is which mounts hold name (their roots, joined), and whether it
// is kept: hidden, read-only or protected.
func (z zones) zoneOf(name string) (string, bool) {
	for _, p := range z.protected {
		if within(name, p) {
			return "", true
		}
	}
	var held []string
	for _, g := range z.grants {
		if !within(name, g.real) {
			continue
		}
		if g.keeps(name) {
			return "", true
		}
		held = append(held, pathKey(g.real)+"|"+strconvBool(g.Writable))
	}
	return strings.Join(held, ";"), false
}

// keeps says whether name lies at or under one of g's kept paths.
func (g windowsGrant) keeps(name string) bool {
	for _, k := range keptPaths(g) {
		if within(name, filepath.Join(g.real, filepath.FromSlash(k.rel))) {
			return true
		}
	}
	return false
}

func strconvBool(b bool) string {
	if b {
		return "w"
	}
	return "r"
}
