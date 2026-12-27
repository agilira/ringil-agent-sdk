// drawn_test.go: tests of drawn.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

func TestDrawPage(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"mine.png": "mine", "theirs.png": "theirs", "a.css": "b{color:red}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := "\ufeff<?xml version=\"1.0\"?><!-- made --><!DOCTYPE html>\n<link rel=stylesheet href=a.css><img src=\"mine.png\"><img src=\"theirs.png\">"
	d := Draw(artifact.HTML, filepath.Join(dir, "p.html"), dir, []byte(page), "run()", "n", func(file string) bool { return filepath.Base(file) != "theirs.png" })
	got := string(d.Page)
	if !strings.HasPrefix(got, "\ufeff<?xml version=\"1.0\"?><!-- made --><!DOCTYPE html><script nonce=\"n\">run()</script>\n") {
		t.Errorf("the script is not right after the doctype: %.120q", got)
	}
	for _, want := range []string{"data:image/png;base64,bWluZQ==", "b{color:red}", `src="theirs.png"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if d.Policy != pageCSP {
		t.Errorf("policy %q", d.Policy)
	}
	if got := string(Draw(artifact.HTML, "/x/p.html", dir, []byte("<p>no doctype"), "r()", "n", nil).Page); got != `<script nonce="n">r()</script><p>no doctype` {
		t.Errorf("%q", got)
	}
}

// An SVG and an email run no script but the one that draws them.
func TestDrawRunsNothingOfTheirs(t *testing.T) {
	for kind, data := range map[string]string{
		artifact.SVG:   `<svg xmlns="http://www.w3.org/2000/svg"><script>evil()</script></svg>`,
		artifact.Email: "Content-Type: text/html\r\n\r\n<p>ciao</p><script>evil()</script>",
	} {
		d := Draw(kind, "/x/f", "/x", []byte(data), "run()", "n1", nil)
		if !strings.HasPrefix(d.Policy, "sandbox allow-scripts; script-src 'nonce-n1'; default-src 'none'") || strings.Contains(d.Policy, "script-src 'unsafe") {
			t.Errorf("%s: policy %q", kind, d.Policy)
		}
		if n := strings.Count(string(d.Page), "n1"); n != 1 || !strings.Contains(string(d.Page), "run()") {
			t.Errorf("%s: %q", kind, d.Page)
		}
	}
}
