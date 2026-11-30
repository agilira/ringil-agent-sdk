// launcher_other.go: no icon launcher outside Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package main

// launchFromIcon: only Windows has a launcher of its own (ringilw.exe).
func launchFromIcon() bool { return false }

// platformAlert: outside Windows desktopAlert uses the desktop's tools.
func platformAlert(string) bool { return false }
