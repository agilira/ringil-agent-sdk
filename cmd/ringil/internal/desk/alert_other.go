// alert_other.go: no message box of the system outside Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package desk

// platformAlert: outside Windows Alert uses the desktop's tools.
func platformAlert(string) bool { return false }
