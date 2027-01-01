// plain_test.go: what the sandbox made a program say is not told
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sandbox

import "testing"

func TestPlainOutput(t *testing.T) {
	for text, want := range map[string]string{
		"Failed to find real location of C:\\Ringil\\python\\python.exe\r\nciao\r\n": "ciao\r\n",
		"uno\nFailed to find real location of D:\\a b\\python3.exe":                  "uno\n",
		"Failed to find real location of the shop\n":                                 "Failed to find real location of the shop\n",
		"ciao": "ciao",
	} {
		if got := PlainOutput(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}
