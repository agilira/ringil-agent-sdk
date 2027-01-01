// alert_windows.go: a message box on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package desk

import (
	"syscall"
	"unsafe"
)

// platformAlert shows text in a message box: Windows' way for Alert.
func platformAlert(text string) bool {
	messageBox("Ringil", text)
	return true
}

// messageBox shows text in a message box (MessageBoxW).
func messageBox(title, text string) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	const mbIconWarning = 0x30
	// #nosec G103 -- the Windows call's own convention: two UTF-16 strings kept alive by the call
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconWarning)
}
