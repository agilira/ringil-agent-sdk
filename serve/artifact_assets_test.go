// artifact_assets_test.go: a page's pictures, from its own folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A page shows the pictures, videos and fonts beside it, in its own
// folder, in it as data: URLs (the page loads nothing from anywhere);
// a file out of the folder (.., a link), one that is not a media file,
// an address and a place in the page stay as they are.
func TestPageAssetsInlined(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "work")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "pic.png"), "PNG")
	write(filepath.Join(dir, "img", "bg two.jpg"), "JPG")
	write(filepath.Join(dir, "notes.txt"), "secret notes")
	write(filepath.Join(top, "secret.png"), "OUT")
	if err := os.Symlink(filepath.Join(top, "secret.png"), filepath.Join(dir, "link.png")); err != nil {
		t.Skip("no links here:", err)
	}
	page := `<img src="pic.png"><div style="background:url('img/bg%20two.jpg')"></div><img src='pic.png?v=2'>` +
		`<img src="notes.txt"><img src="../secret.png"><img src="link.png"><img src="https://x.example/y.png"><a href="#top"></a><img src="/etc/x.png">`
	got := string(inlineAssets([]byte(page), dir))
	for _, want := range []string{
		`<img src="data:image/png;base64,UE5H">`,
		`style="background:url('data:image/jpeg;base64,SlBH')"`, // its own quote: the attribute's stays whole
		`<img src='data:image/png;base64,UE5H'>`,                // its query is the same file
		`<img src="notes.txt">`, `<img src="../secret.png">`, `<img src="link.png">`,
		`<img src="https://x.example/y.png">`, `<img src="/etc/x.png">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if strings.Contains(got, "T1VU") || strings.Contains(got, "c2VjcmV0") { // OUT, secret notes
		t.Fatalf("a file not the page's went in: %s", got)
	}
}

// A file over the bound stays out.
func TestPageAssetsBounded(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.png"), make([]byte, maxAsset+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := string(inlineAssets([]byte(`<img src="big.png">`), dir)); got != `<img src="big.png">` {
		t.Fatalf("%.80s", got)
	}
}

// A reference keeps its quote: none in an unquoted url(), a ' inside a
// script's string; the page stays as it was where it would grow past the
// bound (a file named again and again); a FIFO is never opened (it would
// wait for a writer forever).
func TestPageAssetsQuotesBoundAndFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.png"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	got := string(inlineAssets([]byte(`<style>a{background:url(p.png)}</style><script>x="<img src='p.png'>"</script>`), dir))
	if !strings.Contains(got, "url(data:image/png;base64,") || !strings.Contains(got, `x="<img src='data:image/png;base64,`) {
		t.Fatalf("%.200s", got)
	}
	page := strings.Repeat(`<img src="p.png">`, 200)
	if out := inlineAssets([]byte(page), dir); len(out) > maxAssets+len(page) {
		t.Fatalf("the page grew to %d", len(out))
	}
	if err := syscallMkfifo(filepath.Join(dir, "f.png")); err != nil {
		t.Skip("no FIFO here:", err)
	}
	done := make(chan string, 1)
	go func() { done <- string(inlineAssets([]byte(`<img src="f.png">`), dir)) }()
	select {
	case got := <-done:
		if got != `<img src="f.png">` {
			t.Fatalf("%q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a FIFO held the page")
	}
}
