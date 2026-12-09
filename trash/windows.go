// windows.go: the Recycle Bin, on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows && (amd64 || arm64)

package trash

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shFileOperation = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// shFileOpStruct is SHFILEOPSTRUCTW as 64-bit Windows lays it out (the
// fields at their natural alignment; 32-bit packs it, and has no trash
// here).
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

const (
	foDelete = 0x3
	// no dialog, no progress, no error box; to the Recycle Bin; and
	// where a disk has none, ask before a delete that is for good
	flags = 0x10 | 0x4 | 0x400 | 0x40 | 0x4000
)

// move asks the shell, as Explorer's delete does: the file to the
// Recycle Bin.
func move(path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // a list: two nulls end it
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: flags,
	}
	r, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)
	runtime.KeepAlive(&op)
	switch {
	case r != 0:
		return fmt.Errorf("the shell answered %#x", r)
	case op.fAnyOperationsAborted != 0:
		return errors.New("the delete was cancelled")
	}
	return nil
}
