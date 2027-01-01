// plain.go: what programs write, without what only the sandbox made them say
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import "regexp"

// notRealPath is what Python says at every start in the Windows sandbox,
// which does not tell a program the name of its own folder: nothing is
// wrong, and a model would take it for an error.
var notRealPath = regexp.MustCompile(`(?mi)^Failed to find real location of [^\r\n]*\\python[0-9.]*\.exe(?:\r?\n|\z)`)

// PlainOutput is what a sandboxed program wrote, without the lines that the
// sandbox alone made it write.
func PlainOutput(text string) string {
	return notRealPath.ReplaceAllString(text, "")
}
