//go:build desktop

// page_windows.go: the window's page on Windows, where Wails itself brings
// the window back
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pagewatch

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Watch does nothing here: Wails brings a window whose page's process ended
// back to the address it opened last.
func Watch(*application.WebviewWindow, func()) {}

// End ends the processes that draw the window's pages: children of the
// browser's, which is this program's. Wails opens a page that stopped
// answering again too, but in the same process, which still does not.
func End() {
	for _, pid := range drawing(uint32(os.Getpid())) {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			continue // gone meanwhile
		}
		_ = windows.TerminateProcess(h, 1)
		_ = windows.CloseHandle(h)
	}
}

// drawing are the pages' processes of the browsers that own started.
func drawing(own uint32) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	parents := map[uint32]uint32{}
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "msedgewebview2.exe") {
			parents[e.ProcessID] = e.ParentProcessID
		}
	}
	var out []uint32
	for pid, browser := range parents {
		if parents[browser] == own && strings.Contains(commandLine(pid), "--type=renderer") {
			out = append(out, pid)
		}
	}
	return out
}

// commandLine is what pid was started with, "" when Windows does not say.
func commandLine(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(h) }()
	buf := make([]uint64, 1<<13) // 64 KiB, aligned: a command line is 32767 characters at most
	size := uint32(len(buf) * 8)
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), size, &size) != nil {
		return ""
	}
	return (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String()
}

// Ask has f called on the window's thread, as soon as it answers, and
// returns at once.
func Ask(f func()) { application.InvokeAsync(f) }
