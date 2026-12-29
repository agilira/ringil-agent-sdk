// previews_test.go: the pictures of the Artifacts page's cards
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gen2brain/webp"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// drawer stands for the host's browser: a red page, 1280 by 3000.
type drawer struct {
	mu    sync.Mutex
	drawn []string
	err   error
	blank bool
}

func (d *drawer) draw(_ context.Context, file ToDraw) (image.Image, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.drawn = append(d.drawn, filepath.Base(file.Path))
	img := image.NewNRGBA(image.Rect(0, 0, 1280, 3000))
	for i := range img.Pix {
		if i%4 == 0 || i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	if !d.blank {
		img.Set(1000, 5, color.White)
	}
	return img, d.err
}

func (d *drawer) times() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.drawn)
}

// previewServer has one page made by its agent, drawn by d.
func previewServer(t *testing.T, d *drawer) (*artifactServer, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "previews")
	s := artifactAPIWith(t, false, func(cfg *Config) { cfg.Draw, cfg.Previews = d.draw, dir })
	s.makes()
	s.settled()
	return s, dir
}

// settled waits for the background, which each run's end wakes: the
// page's picture kept, or found not to be had.
func (s *artifactServer) settled() {
	s.t.Helper()
	for end := time.Now().Add(30 * time.Second); s.card().PreviewDue; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatal("no picture after the run")
		}
	}
}

// makes has the agent make page.html, in chat1.
func (s *artifactServer) makes() {
	s.t.Helper()
	run := s.start(`{"profile":"default","conversation":"chat1","input":"make a page"}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State != Running && x.State != Waiting })
	for s.srv.working() { // its end is said a moment before it is over
		time.Sleep(time.Millisecond)
	}
}

func (s *artifactServer) card() Artifact {
	s.t.Helper()
	list := s.list("/v1/artifacts")
	if len(list.Artifacts) != 1 {
		s.t.Fatalf("%d cards", len(list.Artifacts))
	}
	return list.Artifacts[0]
}

func (s *artifactServer) asksPreview(id string) (int, string) {
	s.t.Helper()
	code, said := s.do("POST", "/v1/artifacts/"+id+"/preview", "")
	var out struct{ Preview string }
	_ = json.Unmarshal([]byte(said), &out)
	return code, out.Preview
}

func TestPreviewIsMadeOnceForEachVersion(t *testing.T) {
	d := &drawer{}
	s, dir := previewServer(t, d)
	a := s.card()
	s.isTheTop(a)
	// nothing changed: nothing drawn, not by a server started anew either
	s.srv.duePreviews(t.Context())
	if kept, due := newPreviews(dir).of(previewKey(a.Artifact), a.Preview); kept != a.Preview || due || d.times() != 1 {
		t.Fatalf("drawn %d times, nothing changed", d.times())
	}
	// changed: the one before is shown until the new one is there
	if err := os.WriteFile(filepath.Join(s.dir, "page.html"), []byte("<h1>Another, longer</h1><p>text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b := s.card(); b.Preview != a.Preview || !b.PreviewDue {
		t.Fatalf("changed: %q, due %v", b.Preview, b.PreviewDue)
	}
	s.isAnother(a, d)
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatalf("the one before is still kept: %v", files)
	}
}

// isTheTop: a's picture is the top of the page d draws, small, kept by the
// browser for good.
func (s *artifactServer) isTheTop(a Artifact) {
	t := s.t
	t.Helper()
	resp := s.raw("GET", "/v1/artifacts/"+a.ID+"/preview?v="+a.Preview, "Authorization", "Bearer "+token)
	pic := body(resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/webp" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("the picture: %d %v", resp.StatusCode, resp.Header)
	}
	img, err := webp.Decode(bytes.NewReader([]byte(pic)))
	if err != nil || img.Bounds().Dx() != previewWidth || img.Bounds().Dy() != previewHeight {
		t.Fatalf("not the page's top, small: %v %v", img, err)
	}
	if r, g, _, _ := img.At(300, 200).RGBA(); r>>8 < 200 || g>>8 > 40 {
		t.Fatalf("not its colours: %v", color.NRGBAModel.Convert(img.At(300, 200)))
	}
}

// isAnother: asked, a's picture is drawn a second time, and listed.
func (s *artifactServer) isAnother(a Artifact, d *drawer) {
	s.t.Helper()
	code, made := s.asksPreview(a.ID)
	if b := s.card(); code != http.StatusOK || made == a.Preview || b.Preview != made || b.PreviewDue || d.times() != 2 {
		s.t.Fatalf("asked: %d %q, listed %q due %v, drawn %d", code, made, b.Preview, b.PreviewDue, d.times())
	}
}

func TestPreviewWaitsForTheAgent(t *testing.T) {
	d := &drawer{}
	s, _ := previewServer(t, d)
	if err := os.WriteFile(filepath.Join(s.dir, "page.html"), []byte("<h1>Half of anoth"), 0o600); err != nil {
		t.Fatal(err)
	}
	works := func(n int) {
		s.srv.mu.Lock()
		s.srv.active += n
		s.srv.mu.Unlock()
	}
	works(1)
	s.srv.duePreviews(t.Context())
	if d.times() != 1 || s.card().PreviewDue {
		t.Fatal("drawn, or asked, in the background while an agent works")
	}
	works(-1)
	s.srv.duePreviews(t.Context())
	if d.times() != 2 {
		t.Fatal("not drawn once it is done")
	}
}

func (d *drawer) fails(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.err = err
}

// A browser that did not open once is tried again; a page never drawn is
// let be after a few times.
func TestPreviewNotDrawn(t *testing.T) {
	d := &drawer{}
	s, _ := previewServer(t, d)
	id := s.card().ID
	d.fails(errors.New("the browser did not open"))
	if err := os.WriteFile(filepath.Join(s.dir, "page.html"), []byte("<h1>Another, longer</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := s.asksPreview(id); code != http.StatusUnprocessableEntity || !s.card().PreviewDue {
		t.Fatalf("not drawn once: %d, due %v", code, s.card().PreviewDue)
	}
	for range 2 * previewTries {
		s.srv.duePreviews(t.Context())
	}
	if a := s.card(); d.times() != 1+previewTries || a.PreviewDue || a.Preview == "" {
		t.Fatalf("drawn %d times, due %v, the one before %q", d.times(), a.PreviewDue, a.Preview)
	}
}

// The folder emptied under the app: the picture is made again.
func TestPreviewsEmptied(t *testing.T) {
	d := &drawer{}
	s, dir := previewServer(t, d)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	a := s.card()
	if a.Preview != "" || !a.PreviewDue {
		t.Fatalf("emptied: %q due %v", a.Preview, a.PreviewDue)
	}
	if code, made := s.asksPreview(a.ID); code != http.StatusOK || s.card().Preview != made || d.times() != 2 {
		t.Fatalf("made again: %d %q, drawn %d", code, made, d.times())
	}
}

// Of two pictures of a file the latest is kept; one made while the list
// was gone through stays.
func TestPreviewsKept(t *testing.T) {
	p := newPreviews(t.TempDir())
	key, old, now := shortHash("k"), shortHash("old"), shortHash("now")
	for i, stamp := range []string{now, old} {
		at := filepath.Join(p.dir, previewFile(key, stamp))
		when := time.Now().Add(-time.Duration(i) * time.Hour)
		if err := errors.Join(os.WriteFile(at, []byte("x"), 0o600), os.Chtimes(at, when, when)); err != nil {
			t.Fatal(err)
		}
	}
	before := p.all()
	if files, _ := os.ReadDir(p.dir); before[key] != now || len(files) != 1 {
		t.Fatalf("kept %v, files %v", before, files)
	}
	since := shortHash("since")
	if err := p.keep(since, now, []byte("x")); err != nil {
		t.Fatal(err)
	}
	p.fail(key, old)
	p.sweep(before, nil)
	if all := p.all(); len(all) != 1 || all[since] != now {
		t.Fatalf("after the sweep: %v", all)
	}
	if len(p.failed) != 0 {
		t.Fatalf("stale failed entries kept: %v", p.failed)
	}
}

func TestPreviewGoesWithItsFile(t *testing.T) {
	d := &drawer{}
	s, dir := previewServer(t, d)
	if code, said := s.do("DELETE", "/v1/artifacts/"+s.card().ID, ""); code >= 300 {
		t.Fatalf("delete: %d %s", code, said)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		files, _ := os.ReadDir(dir)
		if len(files) == 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("still kept: %v", files)
		}
	}
}

func TestPreviewRefused(t *testing.T) {
	d := &drawer{}
	s, dir := previewServer(t, d)
	id := s.card().ID
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.webp"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "..%2Fsecret", strings.Repeat("a", 24)} {
		if code, _ := s.do("GET", "/v1/artifacts/"+id+"/preview?v="+v, ""); code != http.StatusNotFound {
			t.Errorf("?v=%s: %d", v, code)
		}
	}
	// a server with no browser: no picture, none due
	none := artifactAPI(t, false)
	none.makes()
	if a := none.card(); a.Preview != "" || a.PreviewDue {
		t.Fatalf("no browser: %q due %v", a.Preview, a.PreviewDue)
	}
	if code, _ := none.asksPreview(none.card().ID); code != http.StatusNotFound {
		t.Fatalf("no browser, asked: %d", code)
	}
}

func TestPreviewOfADocumentFollowsItsStyle(t *testing.T) {
	d := &drawer{}
	s, _ := previewServer(t, d)
	a := s.card().Artifact
	a.Kind, a.Path = artifact.Markdown, filepath.Join(s.dir, "note.md")
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("note.md", "# Ciao")
	first, err := s.srv.makePreview(t.Context(), a, "")
	if err != nil {
		t.Fatal(err)
	}
	write("note.style.json", `{"fonts":{"body":"Lora"}}`)
	if styled, err := s.srv.makePreview(t.Context(), a, ""); err != nil || styled == first {
		t.Fatalf("its style changed: %q, %v", styled, err)
	}
	times := d.times()
	write("note.md", " \n")
	if _, err := s.srv.makePreview(t.Context(), a, ""); err == nil || d.times() != times {
		t.Fatal("an empty document has nothing to show")
	}
	for kind, want := range map[string]bool{artifact.Markdown: true, artifact.Code: true, artifact.Text: true, artifact.PDF: true, artifact.HTML: true, artifact.File: false, artifact.Audio: false} {
		if a.Kind = kind; s.srv.previewed(a) != want {
			t.Errorf("%s: a picture %v", kind, !want)
		}
	}
}

func TestPreviewOfADocumentNotDrawnIsNotKept(t *testing.T) {
	d := &drawer{}
	s, _ := previewServer(t, d)
	a := s.card().Artifact
	a.Kind, a.Path = artifact.Markdown, filepath.Join(s.dir, "note.md")
	if err := os.WriteFile(a.Path, []byte("# Ciao"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.blank = true
	if _, err := s.srv.makePreview(t.Context(), a, ""); err == nil {
		t.Fatal("a blank picture was kept")
	}
	d.blank = false
	if _, err := s.srv.makePreview(t.Context(), a, ""); err != nil {
		t.Fatal(err)
	}
	if !Blank(nil) || !Blank(image.NewRGBA(image.Rectangle{})) {
		t.Fatal("nil or empty image was not treated as blank")
	}
}
