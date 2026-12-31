// mentions_test.go: a file named in a command
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import "testing"

func TestMentionsToken(t *testing.T) {
	for _, tc := range []struct {
		cmd, name string
		want      bool
	}{
		{"cat broken.pdf", "broken.pdf", true},
		{`python3 -c "open('broken.pdf')"`, "broken.pdf", true},
		{"cat a/broken.pdf", "broken.pdf", true},
		{"cat unbroken.pdf", "broken.pdf", false},
		{"cat broken.pdf.bak", "broken.pdf", false},
		{"cat unbroken.pdf broken.pdf", "broken.pdf", true},
		{"cat x", "", false},
	} {
		if got := mentionsToken(tc.cmd, tc.name); got != tc.want {
			t.Errorf("%s in %s: %v", tc.name, tc.cmd, got)
		}
	}
}
