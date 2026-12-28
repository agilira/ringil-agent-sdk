// drawn_text_test.go: a document or code as a page, for its card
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
	"github.com/agilira/ringil-agent-sdk/fonts"
)

// says fails for each of want page has not, and each of not it has.
func says(t *testing.T, page string, want, not []string) {
	t.Helper()
	for _, x := range want {
		if !strings.Contains(page, x) {
			t.Errorf("without %q: %s", x, page)
		}
	}
	for _, x := range not {
		if strings.Contains(page, x) {
			t.Errorf("with %q: %s", x, page)
		}
	}
}

func TestDocumentIsDrawnByTheAppsReader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.style.json"), []byte(`{"fonts":{"body":"Lora","headings":"Lora"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	d := ToDraw{Kind: artifact.Markdown, Path: filepath.Join(dir, "note.md"), Data: []byte("# Ciao </script><script>alert(1)</script>"), Nonce: "n0", Script: "first()",
		Reader: Reader{Script: []byte(`x="<!--<script></script>"`), Style: []byte("p{}")}, Fonts: &fonts.Cache{}, FontsAt: "http://127.0.0.1:1/f/"}
	got := d.Draw()
	page := string(got.Page)
	if n := strings.Count(page, "</script>"); n != 3 { // camera's, the text's, the reader's
		t.Errorf("%d scripts end: %s", n, page)
	}
	if n := strings.Count(page, "family=Lora"); n != 1 {
		t.Errorf("its typeface asked %d times", n)
	}
	says(t, page, []string{`x="\x3c!--\x3cscript>\x3c/script>"`}, []string{"<!--", "https://fonts.googleapis"})
	says(t, got.Policy, []string{"sandbox allow-scripts", "default-src 'none'", "script-src 'nonce-n0'"}, []string{"script-src 'unsafe-inline'"})
	d.Kind, d.Language, d.Fonts = artifact.Code, "go", nil
	says(t, string(d.Draw().Page), []string{`"language":"go"`}, []string{"family="})
}

func TestCardTextIsTheTop(t *testing.T) {
	long := strings.Repeat("a line\n", maxCardText)
	for in, want := range map[string]int{long: maxCardText/7*7 - 1, strings.Repeat("é", maxCardText): maxCardText, "\ufeffciao": 4, "a\xff": 4} {
		if got := cardText([]byte(in)); len(got) != want {
			t.Errorf("%.8q: %d bytes, want %d", in, len(got), want)
		}
	}
}
