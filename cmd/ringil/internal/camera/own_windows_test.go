//go:build desktop

// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package camera

import "testing"

// The library of Office files is answered, and nothing else of the computer.
func TestOnlyItsOwnIsAnswered(t *testing.T) {
	w := &webShot{shot: Shot{Link: "http://127.0.0.1:1/A"}}
	for _, x := range []struct {
		url, kind string
		want      bool
	}{
		{"http://127.0.0.1:1/A", "Document", true},
		{"http://127.0.0.1:1/A/office/docx.mjs", "Script", true},
		{"http://127.0.0.1:1/A/office/x.wasm", "Fetch", true},
		{"http://127.0.0.1:1/A/office/x.html", "Document", false},
		{"http://127.0.0.1:1/A/css", "Stylesheet", true},
		{"http://127.0.0.1:1/A/x.js", "Script", false},
		{"http://127.0.0.1:1/Ab/css", "Stylesheet", false},
		{"https://e.com/office/a.js", "Script", false},
	} {
		if got := w.own(x.url, x.kind); got != x.want {
			t.Errorf("%s as %s: %v", x.url, x.kind, got)
		}
	}
}
