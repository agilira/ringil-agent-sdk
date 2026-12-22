// target_windows.go: paths inside the sandbox, on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"path/filepath"
	"strings"
)

// listSeparator separates PATH's directories.
const listSeparator = ";"

// absTarget says whether t, slash-separated, is an absolute path of a
// drive (C:/x): a granted path appears at its own path on Windows.
func absTarget(t string) bool {
	return len(t) > 2 && filepath.VolumeName(filepath.FromSlash(t)) != "" && t[2] == '/' && filepath.IsAbs(filepath.FromSlash(t))
}

// pathKey is how two paths are compared: Windows' names ignore case.
func pathKey(p string) string { return strings.ToLower(p) }

// plainNames says whether every name of the slash-separated rel is one
// Windows reads as written: no backslash, no stream (":"), no trailing
// dot or space (Windows drops them, so "keys." is "keys").
func plainNames(rel string) bool {
	for _, name := range strings.Split(rel, "/") {
		if strings.ContainsAny(name, `\:`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
			return false
		}
	}
	return true
}

// envKey is how environment variable names are compared: Windows ignores case.
func envKey(k string) string { return strings.ToUpper(k) }

var windowsReservedEnv = map[string]bool{
	"SYSTEMROOT": true, "WINDIR": true, "COMSPEC": true,
	"TEMP": true, "TMP": true, "USERPROFILE": true,
	"LOCALAPPDATA": true, "PATHEXT": true,
}

// isReservedEnv reports whether k is controlled by the sandbox itself,
// compared case-insensitively on Windows.
func isReservedEnv(k string) bool {
	u := envKey(k)
	return reservedEnv[u] || windowsReservedEnv[u] || isProxyEnv(k)
}
