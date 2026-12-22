// target_unix.go: paths inside the sandbox, on Unix
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package sandbox

import "path"

// listSeparator separates PATH's directories.
const listSeparator = ":"

// absTarget says whether t is an absolute path inside the sandbox.
func absTarget(t string) bool { return path.IsAbs(t) }

// pathKey is how two paths are compared: as they are.
func pathKey(p string) string { return p }

// plainNames: every name is read as written.
func plainNames(string) bool { return true }

// envKey is how environment variable names are compared: exact on Unix.
func envKey(k string) string { return k }

// isReservedEnv reports whether k is controlled by the sandbox itself.
func isReservedEnv(k string) bool { return reservedEnv[k] || isProxyEnv(k) }
