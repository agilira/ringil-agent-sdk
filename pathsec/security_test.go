// security_test.go: the gate under fuzzing
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package pathsec

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/dirs"
)

// Whatever comes in, a path that passes is absolute and inside the jail,
// and holds no NUL nor control character.
func FuzzResolve(f *testing.F) {
	for _, s := range []string{
		"a.md", "../../etc/passwd", "/etc/shadow", "~/x", "~root", "a\x00b",
		`..\..\x`, `C:\Windows`, `\\server\share`, "con", "./././a/../b", "%2e%2e/x",
		strings.Repeat("../", 200) + "x", "\u202e.md",
	} {
		f.Add(s)
	}
	root := Real(f.TempDir())
	r, err := New(filepath.Join(root, "conf"), []string{root})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got, err := r.Resolve(raw)
		if err != nil || raw == "" {
			return
		}
		if !filepath.IsAbs(got) || !dirs.Within(got, root) {
			t.Fatalf("%q resolved to %q, outside %q", raw, got, root)
		}
		if strings.ContainsFunc(got, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
			t.Fatalf("%q resolved to %q, with a control character", raw, got)
		}
	})
}

// Windows' rules never panic, and a share is never let through.
func FuzzWindows(f *testing.F) {
	for _, s := range []string{`C:\x`, `\\a\b`, "CON", "a:b", "", ":", `C:`, "COM¹", "\xff\xfe"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		err := Windows(raw)
		p := strings.ReplaceAll(raw, "/", `\`)
		if err == nil && strings.HasPrefix(p, `\\`) {
			t.Fatalf("%q let a share through", raw)
		}
	})
}
