// gallery_test.go: the media kept on purpose, as the app sees them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// galleryServer is a server with artifacts and a gallery; opened
// records what Config.Open was asked.
type galleryServer struct {
	*api
	arts   *artifact.Local
	gal    *gallery.Local
	dir    string
	opened []string
}

func galleryAPI(t *testing.T) *galleryServer {
	t.Helper()
	arts, err := artifact.NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	gal, err := gallery.NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	s := &galleryServer{arts: arts, gal: gal, dir: dir}
	cfg := Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})},
		Artifacts: arts, Gallery: gal, Open: func(path string, folder bool) error {
			s.opened = append(s.opened, path)
			return nil
		}}
	s.api = newAPI(t, cfg)
	return s
}

// made adds a file an agent made, of name and data, as an artifact of
// chat1.
func (s *galleryServer) made(name string, data []byte, mediaType string) artifact.Artifact {
	s.t.Helper()
	p := filepath.Join(s.dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		s.t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	kind, _ := artifact.KindOf(name, mediaType)
	a, err := s.arts.Add(context.Background(), artifact.Artifact{Path: p, Title: name, Kind: kind, MediaType: mediaType,
		Scope: "chat1", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		s.t.Fatal(err)
	}
	return a
}

// save is POST /v1/gallery of body, its code and item.
func (s *galleryServer) save(body string) (int, gallery.Item) {
	s.t.Helper()
	code, out := s.do("POST", "/v1/gallery", body)
	var it gallery.Item
	_ = json.Unmarshal([]byte(out), &it)
	return code, it
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Saved from the chat's menu: 201, its shape read; again, 200 and the
// same item; the artifact listed says it is kept.
func TestGallerySave(t *testing.T) {
	s := galleryAPI(t)
	a := s.made("post.png", pngBytes(t, 1080, 1350), "image/png")
	code, it := s.save(`{"artifact":"` + a.ID + `","tags":["natale"]}`)
	got := []any{code, it.Width, it.Height, it.Tags, it.From}
	if want := []any{http.StatusCreated, 1080, 1350, []string{"natale"}, a.ID}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if code, again := s.save(`{"artifact":"` + a.ID + `"}`); code != http.StatusOK || again.ID != it.ID {
		t.Fatalf("again: %d %+v", code, again)
	}
	s.keptAs(a.ID, it.ID)
}

// keptAs: the artifact id, listed and alone, says the gallery's item it
// is kept as ("" none).
func (s *galleryServer) keptAs(id, item string) {
	s.t.Helper()
	var arts Artifacts
	s.json("GET", "/v1/artifacts", http.StatusOK, &arts)
	var one Artifact
	s.json("GET", "/v1/artifacts/"+id, http.StatusOK, &one)
	if arts.Artifacts[0].Gallery != item || one.Gallery != item {
		s.t.Fatalf("kept as %q and %q, want %q", arts.Artifacts[0].Gallery, one.Gallery, item)
	}
}

// A page is no media; an artifact unknown is 404; a body out of shape 400.
func TestGallerySaveRefuses(t *testing.T) {
	s := galleryAPI(t)
	page := s.made("index.html", []byte("<h1>hi</h1>"), "text/html")
	for body, want := range map[string]int{
		`{"artifact":"` + page.ID + `"}`: http.StatusBadRequest,
		`{"artifact":"nope"}`:            http.StatusNotFound,
		`{"artifact":"x","size":1}`:      http.StatusBadRequest,
	} {
		if code, _ := s.save(body); code != want {
			t.Errorf("%s: %d, want %d", body, code, want)
		}
	}
}

// listed is GET path's items and their count.
func (s *galleryServer) listed(path string) ([]gallery.Item, string) {
	s.t.Helper()
	resp := s.raw("GET", path, "Authorization", "Bearer "+token)
	var out GalleryList
	if err := json.Unmarshal([]byte(body(resp)), &out); err != nil || resp.StatusCode != http.StatusOK {
		s.t.Fatalf("%s: %d %v", path, resp.StatusCode, err)
	}
	if !out.Open {
		s.t.Fatal("this server opens files")
	}
	return out.Items, resp.Header.Get("X-Total-Count")
}

func titles(items []gallery.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	return strings.Join(out, ",")
}

// The gallery is filtered by type (an SVG an image), found by words,
// sorted, and paged; the count is of all that match.
func TestGalleryList(t *testing.T) {
	s := galleryAPI(t)
	data := map[string][]byte{
		"image/png":     pngBytes(t, 2, 1),
		"image/svg+xml": []byte(`<svg width="10" height="10"/>`),
		"audio/wav":     []byte("RIFF\x00\x00\x00\x00WAVE"),
	}
	for _, m := range []struct{ name, title, mt string }{
		{"b.png", "Banner", "image/png"},
		{"logo.svg", "Logo natale", "image/svg+xml"},
		{"voice.wav", "Annuncio", "audio/wav"},
	} {
		a := s.made(m.name, data[m.mt], m.mt)
		if code, _ := s.save(`{"artifact":"` + a.ID + `","title":"` + m.title + `"}`); code != http.StatusCreated {
			t.Fatalf("%s: %d", m.name, code)
		}
	}
	cases := map[string]string{
		"":                            "Annuncio,Logo natale,Banner",
		"?type=image":                 "Logo natale,Banner",
		"?type=audio":                 "Annuncio",
		"?q=NATALE":                   "Logo natale",
		"?sort=name":                  "Annuncio,Banner,Logo natale",
		"?sort=name&offset=1&limit=1": "Banner",
	}
	for q, want := range cases {
		items, _ := s.listed("/v1/gallery" + q)
		if got := titles(items); got != want {
			t.Errorf("%q: %s, want %s", q, got, want)
		}
	}
	if _, total := s.listed("/v1/gallery?type=image&limit=1"); total != "2" {
		t.Errorf("count %s", total)
	}
	s.refused("?type=document", "?sort=size", "?limit=0")
}

// refused: each query of the gallery is a 400.
func (s *galleryServer) refused(queries ...string) {
	s.t.Helper()
	for _, q := range queries {
		if code, _ := s.do("GET", "/v1/gallery"+q, ""); code != http.StatusBadRequest {
			s.t.Errorf("%s: %d", q, code)
		}
	}
}

// The copy reads back as itself, kept by the browser, in ranges; an SVG
// in a sandbox; with ?download a download.
func TestGalleryContent(t *testing.T) {
	s := galleryAPI(t)
	data := pngBytes(t, 3, 3)
	_, it := s.save(`{"artifact":"` + s.made("a.png", data, "image/png").ID + `"}`)
	_, svg := s.save(`{"artifact":"` + s.made("l.svg", []byte(`<svg width="1" height="1"><script>x</script></svg>`), "image/svg+xml").ID + `"}`)
	content := "/v1/gallery/" + it.ID + "/content"
	cases := []struct {
		path, rang, body string
		code             int
		headers          map[string]string
	}{
		{content, "", string(data), http.StatusOK, map[string]string{"Content-Type": "image/png", "Cache-Control": "immutable", "X-Content-Type-Options": "nosniff"}},
		{content, "bytes=0-3", string(data[:4]), http.StatusPartialContent, nil},
		{content + "?download", "", string(data), http.StatusOK, map[string]string{"Content-Type": "application/octet-stream", "Content-Disposition": `filename="a.png"`}},
		{"/v1/gallery/" + svg.ID + "/content", "", "", http.StatusOK, map[string]string{"Content-Type": "image/svg+xml", "Content-Security-Policy": svgCSP}},
	}
	for _, c := range cases {
		resp := s.raw("GET", c.path, "Authorization", "Bearer "+token, "Range", c.rang)
		got := body(resp)
		if resp.StatusCode != c.code || (c.body != "" && got != c.body) {
			t.Errorf("%s %s: %d, %d bytes", c.path, c.rang, resp.StatusCode, len(got))
		}
		for h, want := range c.headers {
			if !strings.Contains(resp.Header.Get(h), want) {
				t.Errorf("%s: %s %q", c.path, h, resp.Header.Get(h))
			}
		}
	}
	if code, _ := s.do("GET", content, "", "Authorization", ""); code != http.StatusUnauthorized {
		t.Errorf("without the token: %d", code)
	}
}

// ?thumb=ThumbVersion is a wide picture's small copy, for the grid; a
// small one's own file, another version's the whole file, and ?download
// always the whole file.
func TestGalleryThumb(t *testing.T) {
	s := galleryAPI(t)
	wide := pngBytes(t, 1000, 500)
	_, it := s.save(`{"artifact":"` + s.made("w.png", wide, "image/png").ID + `"}`)
	_, small := s.save(`{"artifact":"` + s.made("s.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	for path, width := range map[string]int{
		"/v1/gallery/" + it.ID + "/content?thumb=" + gallery.ThumbVersion:               gallery.ThumbWidth,
		"/v1/gallery/" + it.ID + "/content?thumb=" + gallery.ThumbVersion + "&download": 1000,
		"/v1/gallery/" + it.ID + "/content?thumb=0":                                     1000,
		"/v1/gallery/" + small.ID + "/content?thumb=" + gallery.ThumbVersion:            3,
	} {
		resp := s.raw("GET", path, "Authorization", "Bearer "+token)
		c, _, err := image.DecodeConfig(strings.NewReader(body(resp)))
		if resp.StatusCode != http.StatusOK || err != nil || c.Width != width {
			t.Errorf("%s: %d %v %d", path, resp.StatusCode, err, c.Width)
		}
	}
}

// Written about: the words given, a title never empty.
func TestGalleryUpdate(t *testing.T) {
	s := galleryAPI(t)
	_, it := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 1, 1), "image/png").ID + `"}`)
	code, out := s.do("PATCH", "/v1/gallery/"+it.ID, `{"title":"Copertina","description":"per il blog"}`)
	if code != http.StatusOK || !strings.Contains(out, `"Copertina"`) || !strings.Contains(out, "per il blog") {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := s.do("PATCH", "/v1/gallery/"+it.ID, `{"title":""}`); code != http.StatusBadRequest {
		t.Errorf("empty title: %d", code)
	}
}

// Opened where it is, deleted: the chat's file stays, no longer said
// kept.
func TestGalleryOpenRemove(t *testing.T) {
	s := galleryAPI(t)
	a := s.made("a.png", pngBytes(t, 1, 1), "image/png")
	_, it := s.save(`{"artifact":"` + a.ID + `"}`)
	s.json("POST", "/v1/gallery/"+it.ID+"/open", http.StatusNoContent, nil)
	if len(s.opened) != 1 || s.opened[0] != s.gal.Path(it) {
		t.Fatalf("opened %v", s.opened)
	}
	s.json("DELETE", "/v1/gallery/"+it.ID, http.StatusNoContent, nil)
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatal("the chat's file went")
	}
	for _, p := range []string{"/v1/gallery/" + it.ID, "/v1/gallery/" + it.ID + "/content"} {
		if code, _ := s.do("GET", p, ""); code != http.StatusNotFound {
			t.Errorf("%s: %d", p, code)
		}
	}
	s.keptAs(a.ID, "")
}

// A server with no gallery says so.
func TestNoGallery(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}})
	if code, _ := a.do("GET", "/v1/gallery", ""); code != http.StatusNotFound {
		t.Fatalf("%d", code)
	}
}

// Sorted as the app's other lists: the latest saved first by default
// (?sort=created too), the latest written about first (?sort=changed).
func TestGallerySortedByChange(t *testing.T) {
	s := galleryAPI(t)
	var first gallery.Item
	for i, name := range []string{"a.png", "b.png"} {
		_, it := s.save(`{"artifact":"` + s.made(name, pngBytes(t, i+1, 1), "image/png").ID + `","title":"` + name + `"}`)
		if i == 0 {
			first = it
		}
	}
	time.Sleep(10 * time.Millisecond) // a later time to write it at
	if code, out := s.do("PATCH", "/v1/gallery/"+first.ID, `{"tags":["x"]}`); code != http.StatusOK {
		t.Fatalf("%d %s", code, out)
	}
	for q, want := range map[string]string{"": "b.png,a.png", "?sort=created": "b.png,a.png", "?sort=changed": "a.png,b.png"} {
		if items, _ := s.listed("/v1/gallery" + q); titles(items) != want {
			t.Errorf("%q: %s", q, titles(items))
		}
	}
}
