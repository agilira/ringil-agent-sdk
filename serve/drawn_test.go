// drawn_test.go: tests of drawn.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"encoding/base64"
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
	d := ToDraw{Kind: artifact.HTML, Path: filepath.Join(dir, "p.html"), Root: dir, Data: []byte(page), Script: "run()", Nonce: "n", May: func(file string) bool { return filepath.Base(file) != "theirs.png" }}.Draw()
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
	if got := string(ToDraw{Kind: artifact.HTML, Path: "/x/p.html", Root: dir, Data: []byte("<p>no doctype"), Script: "r()", Nonce: "n"}.Draw().Page); got != `<script nonce="n">r()</script><p>no doctype` {
		t.Errorf("%q", got)
	}
}

// An SVG and an email run no script but the one that draws them.
func TestDrawRunsNothingOfTheirs(t *testing.T) {
	for kind, data := range map[string]string{
		artifact.SVG:   `<svg xmlns="http://www.w3.org/2000/svg"><script>evil()</script></svg>`,
		artifact.Email: "Content-Type: text/html\r\n\r\n<p>ciao</p><script>evil()</script>",
	} {
		d := ToDraw{Kind: kind, Path: "/x/f", Root: "/x", Data: []byte(data), Script: "run()", Nonce: "n1"}.Draw()
		if !strings.HasPrefix(d.Policy, "sandbox allow-scripts; script-src 'nonce-n1'; default-src 'none'") || strings.Contains(d.Policy, "script-src 'unsafe") {
			t.Errorf("%s: policy %q", kind, d.Policy)
		}
		if n := strings.Count(string(d.Page), "n1"); n != 1 || !strings.Contains(string(d.Page), "run()") {
			t.Errorf("%s: %q", kind, d.Page)
		}
	}
}

// A page's scripts are given so that their errors are told, with the line
// they have in the page; what is not a script, or only looks like one, is
// left as it is (audit 27/12).
func TestDrawScriptsTellTheirErrors(t *testing.T) {
	src := func(text string) string {
		return `<script src="data:text/javascript;charset=utf-8;base64,` + base64.StdEncoding.EncodeToString([]byte(text)) + `"`
	}
	for page, want := range map[string]string{
		"<p>\n<script type=\"module\" async>è()</script><p>":  "<p>\n" + src("\nè()") + ` type="module" async="">è()</script><p>`,
		"<script defer id=s>a()</script><script>b()</script>": src("a()") + ` id="s">a()</script>` + src("b()") + ">b()</script>",
		`<!-- <script> --><title>Il <script> in HTML</title><iframe srcdoc="<script>x()</script>"></iframe><script type="text/markdown">a</script><script type="importmap">{}</script><script src="x.js"></script><script></script><p>`: "",
	} {
		got := string(ToDraw{Kind: artifact.HTML, Path: "/w/p.html", Root: "/w", Data: []byte("<!doctype html>" + page), Script: "own()", Nonce: "n"}.Draw().Page)
		if _, after, _ := strings.Cut(got, "own()</script>"); after != cmp.Or(want, page) {
			t.Errorf("%q\nnot %q", after, cmp.Or(want, page))
		}
	}
}
