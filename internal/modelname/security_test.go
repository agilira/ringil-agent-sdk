// security_test.go: model names at their limits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package modelname

import "testing"

// FuzzCandidates: any name, from a model list or a router, never panics
// and always comes back first, as it is.
func FuzzCandidates(f *testing.F) {
	for _, s := range []string{"", "/", "a/", "-20251001", "é/ü-1234-56-78", "\x00/."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if got := Candidates(name); len(got) < 2 || got[0] != name {
			t.Fatalf("%q: %q", name, got)
		}
	})
}
