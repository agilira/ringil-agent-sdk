// shortname_windows.go: 8.3 short names
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"path/filepath"
	"regexp"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

var short83 = regexp.MustCompile(`~[0-9]`)

// shortName refuses names that may be 8.3 short aliases (CLAUDE~1.MD):
// the checks see the alias, the write would reach the real file.
// Nor a name Windows takes for a device or a stream, or none at all.
func shortName(name string) error {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, `<>:"|?*`) ||
		strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") ||
		strings.IndexFunc(name, func(r rune) bool { return r < 0x20 }) >= 0 {
		return agent.ToolError(ErrInput, "Windows takes no file of that name: give another.")
	}
	if short83.MatchString(name) {
		return agent.ToolError(ErrInput, "Use the file's full name, not a short ~1 alias.")
	}
	return nil
}
