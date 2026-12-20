// gallery_test.go: a person's media, as the app sees them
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
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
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
		}, CheckProject: func(_ context.Context, p string) error {
			if p == "gone" {
				return fail(ErrInput, "no project gone")
			}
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

// keptAs: the artifact id says the gallery's item it is kept as (""
// none); the artifacts' list has no media (12/12), its chat's has.
func (s *galleryServer) keptAs(id, item string) {
	s.t.Helper()
	var one Artifact
	s.json("GET", "/v1/artifacts/"+id, http.StatusOK, &one)
	if one.Gallery != item {
		s.t.Fatalf("kept as %q, want %q", one.Gallery, item)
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

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// posterServer is a gallery with a video saved, and its frame's paths.
func posterServer(t *testing.T) (s *galleryServer, poster, thumb string) {
	t.Helper()
	s = galleryAPI(t)
	_, v := s.save(`{"artifact":"` + s.made("v.mp4", []byte("a video"), "video/mp4").ID + `"}`)
	return s, "/v1/gallery/" + v.ID + "/poster", "/v1/gallery/" + v.ID + "/content?thumb=" + gallery.ThumbVersion
}

// thumbShape is the frame ?thumb answers: its format and width.
func (s *galleryServer) thumbShape(path string) (string, int) {
	s.t.Helper()
	resp := s.raw("GET", path, "Authorization", "Bearer "+token)
	c, format, err := image.DecodeConfig(strings.NewReader(body(resp)))
	if err != nil {
		return "", 0
	}
	return format + " " + resp.Header.Get("Content-Type"), c.Width*10000 + c.Height
}

// A video's frame, drawn by the app, kept as its picture in the grid
// (12/12): shrunk to its width, said on the item and the list,
// asked as ?thumb; none before (the video itself), one kept stays.
func TestGalleryPoster(t *testing.T) {
	s, poster, thumb := posterServer(t)
	// before its frame: none, never the video's bytes as a picture
	if resp := s.raw("GET", thumb, "Authorization", "Bearer "+token); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("before its frame: %d", resp.StatusCode)
	}
	code, out := s.do("PUT", poster, string(jpegBytes(t, 1280, 720)), "Content-Type", "image/jpeg")
	var it gallery.Item
	if err := json.Unmarshal([]byte(out), &it); code != http.StatusOK || err != nil || !it.Poster {
		t.Fatalf("kept: %d %s", code, out)
	}
	want := gallery.PosterWidth*10000 + 540
	if format, shape := s.thumbShape(thumb); format != "jpeg image/jpeg" || shape != want {
		t.Errorf("its frame: %s %d", format, shape)
	}
	if items, _ := s.listed("/v1/gallery"); !slices.ContainsFunc(items, func(x gallery.Item) bool { return x.Poster }) {
		t.Error("the list does not say it")
	}
}

// One frame kept stays: its address is kept by browsers for good.
func TestGalleryPosterKeptOnce(t *testing.T) {
	s, poster, thumb := posterServer(t)
	for _, w := range []int{1280, 100} {
		if code, _ := s.do("PUT", poster, string(jpegBytes(t, w, w*9/16)), "Content-Type", "image/jpeg"); code != http.StatusOK {
			t.Fatalf("%d: %d", w, code)
		}
	}
	if _, shape := s.thumbShape(thumb); shape != gallery.PosterWidth*10000+540 {
		t.Errorf("replaced: %d", shape)
	}
}

// Never a frame for a picture, nor what is not a JPEG, empty or too
// large, nor for no item.
func TestGalleryPosterRefused(t *testing.T) {
	s, poster, _ := posterServer(t)
	_, p := s.save(`{"artifact":"` + s.made("p.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	frame := string(jpegBytes(t, 64, 36))
	for _, bad := range []struct {
		path, data, kind string
		code             int
	}{
		{"/v1/gallery/" + p.ID + "/poster", frame, "image/jpeg", http.StatusBadRequest},
		{poster, string(pngBytes(t, 3, 3)), "image/jpeg", http.StatusBadRequest},
		{poster, frame, "image/png", http.StatusUnsupportedMediaType},
		{poster, "", "image/jpeg", http.StatusBadRequest},
		{"/v1/gallery/nope/poster", frame, "image/jpeg", http.StatusNotFound},
		{poster, strings.Repeat("x", gallery.MaxPosterBytes+1), "image/jpeg", http.StatusRequestEntityTooLarge},
	} {
		if code, _ := s.do("PUT", bad.path, bad.data, "Content-Type", bad.kind); code != bad.code {
			t.Errorf("%s %s (%d bytes): %d, want %d", bad.path, bad.kind, len(bad.data), code, bad.code)
		}
	}
}

// One renamed is renamed everywhere (12/12): the chat's media renames
// its gallery's copy, the gallery's copy renames the chat's media.
func TestRenameAlike(t *testing.T) {
	s := galleryAPI(t)
	a := s.made("v.mp4", []byte("a video"), "video/mp4")
	_, it := s.save(`{"artifact":"` + a.ID + `"}`)
	code, body := s.do("PATCH", "/v1/artifacts/"+a.ID, `{"title":"Spot Natale"}`)
	var renamed Artifact
	if code != http.StatusOK || json.Unmarshal([]byte(body), &renamed) != nil {
		t.Fatalf("rename: %d %s", code, body)
	}
	if got, _ := s.gal.Get(context.Background(), it.ID); got.Title != "Spot Natale" {
		t.Errorf("the gallery's: %q", got.Title)
	}
	if code, _ := s.do("PATCH", "/v1/gallery/"+it.ID, `{"title":"Spot Capodanno"}`); code != http.StatusOK {
		t.Fatalf("rename: %d", code)
	}
	// its file renamed, its row has a new ID (a title is its file's name)
	if got, _ := s.arts.Get(context.Background(), renamed.ID); got.Title != "Spot Capodanno" {
		t.Errorf("the chat's: %q", got.Title)
	}
}

// Tags saved with the same name, as the window sends them, rename
// nothing: the echo is a rename's.
func TestRenameAlikeOnlyRenamed(t *testing.T) {
	s := galleryAPI(t)
	a := s.made("v.mp4", []byte("a video"), "video/mp4")
	_, it := s.save(`{"artifact":"` + a.ID + `"}`)
	if _, err := s.arts.Rename(context.Background(), a.ID, "Altro nome"); err != nil {
		t.Fatal(err)
	}
	body := `{"title":"` + it.Title + `","tags":["x"]}`
	if code, _ := s.do("PATCH", "/v1/gallery/"+it.ID, body); code != http.StatusOK {
		t.Fatal(code)
	}
	if got, _ := s.arts.Get(context.Background(), a.ID); got.Title != "Altro nome" {
		t.Errorf("after tags: %q", got.Title)
	}
}

// A page or a document renamed renames no other of the same bytes: the
// echo is the media's.
func TestRenameAlikeMediaOnly(t *testing.T) {
	s := galleryAPI(t)
	one := s.made("a.html", []byte("<p>same</p>"), "text/html")
	other := s.made("b.html", []byte("<p>same</p>"), "text/html")
	if code, _ := s.do("PATCH", "/v1/artifacts/"+one.ID, `{"title":"Pagina"}`); code != http.StatusOK {
		t.Fatal(code)
	}
	if got, _ := s.arts.Get(context.Background(), other.ID); got.Title == "Pagina" {
		t.Error("the other page was renamed")
	}
}

// A frame said kept but gone (removed by hand) is never answered as the
// video, and is kept again when sent; a frame past its bounds is not.
func TestGalleryPosterGone(t *testing.T) {
	s, poster, thumb := posterServer(t)
	frame := string(jpegBytes(t, 640, 360))
	if code, _ := s.do("PUT", poster, frame, "Content-Type", "image/jpeg"); code != http.StatusOK {
		t.Fatal(code)
	}
	items, _ := s.listed("/v1/gallery")
	dir := filepath.Dir(filepath.Dir(s.gal.Path(items[0])))
	kept, _ := filepath.Glob(filepath.Join(dir, "thumbs", "*.jpg"))
	if len(kept) != 1 {
		t.Fatalf("frames: %v", kept)
	}
	if err := os.Remove(kept[0]); err != nil {
		t.Fatal(err)
	}
	if resp := s.raw("GET", thumb, "Authorization", "Bearer "+token); resp.StatusCode != http.StatusNotFound {
		t.Errorf("gone: %d", resp.StatusCode)
	}
	if code, _ := s.do("PUT", poster, frame, "Content-Type", "image/jpeg"); code != http.StatusOK {
		t.Fatal(code)
	}
	if format, _ := s.thumbShape(thumb); format != "jpeg image/jpeg" {
		t.Errorf("kept again: %q", format)
	}
	if code, _ := s.do("PUT", poster, string(jpegBytes(t, 5000, 10)), "Content-Type", "image/jpeg"); code != http.StatusBadRequest {
		t.Errorf("too wide: %d", code)
	}
}

// Linked to projects, as many as wanted, each once: each project's list
// shows it; a project not there is refused, one linked already stays.
func TestGalleryProjects(t *testing.T) {
	s := galleryAPI(t)
	_, a := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	s.save(`{"artifact":"` + s.made("b.png", pngBytes(t, 4, 4), "image/png").ID + `"}`)
	code, out := s.do("PATCH", "/v1/gallery/"+a.ID, `{"projects":["xmas","xmas"," ","logo"]}`)
	if code != http.StatusOK || !strings.Contains(out, `"projects":["xmas","logo"]`) {
		t.Fatalf("linked: %d %s", code, out)
	}
	if items, _ := s.listed("/v1/gallery?project=logo"); len(items) != 1 || items[0].ID != a.ID {
		t.Errorf("logo's: %v", items)
	}
	if code, _ := s.do("PATCH", "/v1/gallery/"+a.ID, `{"projects":["xmas","gone"]}`); code != http.StatusBadRequest {
		t.Errorf("a project not there: %d", code)
	}
}

// A colour of a project's, or none; another is refused.
func TestGalleryColor(t *testing.T) {
	s := galleryAPI(t)
	_, a := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	if code, out := s.do("PATCH", "/v1/gallery/"+a.ID, `{"color":"red"}`); code != http.StatusOK || !strings.Contains(out, `"color":"red"`) {
		t.Fatalf("red: %d %s", code, out)
	}
	if code, out := s.do("PATCH", "/v1/gallery/"+a.ID, `{"color":"default"}`); code != http.StatusOK || strings.Contains(out, `"color"`) {
		t.Errorf("none: %d %s", code, out)
	}
	if code, _ := s.do("PATCH", "/v1/gallery/"+a.ID, `{"color":"#ff0000"}`); code != http.StatusBadRequest {
		t.Errorf("not a colour of ours: %d", code)
	}
}

// The last opened first: one looked at (or opened with the computer's
// program) comes before one changed since; never opened, its change.
func TestGalleryOpenedOrder(t *testing.T) {
	s := galleryAPI(t)
	_, a := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	_, b := s.save(`{"artifact":"` + s.made("b.png", pngBytes(t, 4, 4), "image/png").ID + `"}`)
	order := func() string {
		items, _ := s.listed("/v1/gallery?sort=opened")
		return items[0].ID + "," + items[1].ID
	}
	if got := order(); got != b.ID+","+a.ID {
		t.Fatalf("never opened, the latest saved first: %s", got)
	}
	if code, _ := s.do("POST", "/v1/gallery/"+a.ID+"/viewed", ""); code != http.StatusNoContent {
		t.Fatalf("viewed: %d", code)
	}
	if got := order(); got != a.ID+","+b.ID {
		t.Errorf("viewed first: %s", got)
	}
	s.do("POST", "/v1/gallery/"+b.ID+"/open", "")
	if got := order(); got != b.ID+","+a.ID {
		t.Errorf("opened first: %s", got)
	}
	if code, _ := s.do("POST", "/v1/gallery/nope/viewed", ""); code != http.StatusNotFound {
		t.Errorf("none: %d", code)
	}
}

// The artifacts' too: the last viewed first (each its own work).
func TestArtifactsOpenedOrder(t *testing.T) {
	s := galleryAPI(t)
	for _, d := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(s.dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a := s.made("a/a.md", []byte("# a"), "text/markdown")
	b := s.made("b/b.md", []byte("# b"), "text/markdown")
	if code, _ := s.do("POST", "/v1/artifacts/"+a.ID+"/viewed", ""); code != http.StatusNoContent {
		t.Fatalf("viewed: %d", code)
	}
	_, out := s.do("GET", "/v1/artifacts?sort=opened", "")
	if strings.Index(out, a.ID) > strings.Index(out, b.ID) {
		t.Errorf("the viewed first: %s", out)
	}
	if code, _ := s.do("GET", "/v1/artifacts?sort=seen", ""); code != http.StatusBadRequest {
		t.Errorf("an order not known: %d", code)
	}
}

// Several deleted at once: those named, or all of a list's type; one
// gone already is said, the others deleted. Only delete, and one way of
// naming them.
func TestGalleryBatch(t *testing.T) {
	s := galleryAPI(t)
	_, a := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	_, b := s.save(`{"artifact":"` + s.made("b.png", pngBytes(t, 4, 4), "image/png").ID + `"}`)
	_, v := s.save(`{"artifact":"` + s.made("v.mp4", []byte("a video"), "video/mp4").ID + `"}`)
	_, out := s.do("POST", "/v1/gallery/batch", `{"action":"delete","ids":["`+a.ID+`","nope"]}`)
	if want := `{"done":1,"ids":["` + a.ID + `"],"failed":[{"id":"nope","code":"GALLERY_NOT_FOUND","error":"no such item in the gallery"}]}`; strings.TrimSpace(out) != want {
		t.Fatalf("by ids: %s", out)
	}
	if code, out := s.do("POST", "/v1/gallery/batch", `{"action":"delete","all":{"type":"image"}}`); code != http.StatusOK || !strings.Contains(out, b.ID) {
		t.Fatalf("all images: %d %s", code, out)
	}
	if items, _ := s.listed("/v1/gallery"); len(items) != 1 || items[0].ID != v.ID {
		t.Errorf("left: %v", items)
	}
}

// Out of a project, several at once: they stay in the gallery and in
// their other projects; one not in it is said.
func TestGalleryBatchUnlink(t *testing.T) {
	s := galleryAPI(t)
	_, a := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 3, 3), "image/png").ID + `"}`)
	_, b := s.save(`{"artifact":"` + s.made("b.png", pngBytes(t, 4, 4), "image/png").ID + `"}`)
	s.do("PATCH", "/v1/gallery/"+a.ID, `{"projects":["xmas","logo"]}`)
	s.do("PATCH", "/v1/gallery/"+b.ID, `{"projects":["xmas"]}`)
	_, out := s.do("POST", "/v1/gallery/batch", `{"action":"unlink","project":"logo","all":{"project":"xmas"}}`)
	if !strings.Contains(out, `"done":1`) || !strings.Contains(out, `"no such item in this project"`) {
		t.Fatalf("unlinked: %s", out)
	}
	if items, _ := s.listed("/v1/gallery"); len(items) != 2 {
		t.Errorf("deleted: %v", items)
	}
	if items, _ := s.listed("/v1/gallery?project=logo"); len(items) != 0 {
		t.Errorf("still in logo: %v", items)
	}
	if items, _ := s.listed("/v1/gallery?project=xmas"); len(items) != 2 {
		t.Errorf("xmas lost: %v", items)
	}
}

// A batch is a delete, of items named or of a list, one way at once.
func TestGalleryBatchRefused(t *testing.T) {
	s := galleryAPI(t)
	for _, bad := range []string{`{"action":"pin","ids":["x"]}`, `{"action":"delete"}`, `{"action":"delete","ids":["x"],"all":{}}`, `{"action":"delete","all":{"type":"pdf"}}`, `{"action":"unlink","ids":["x"]}`, `{"action":"delete","project":"p","ids":["x"]}`} {
		if code, _ := s.do("POST", "/v1/gallery/batch", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

// Written about: the words given, a title never empty.
func TestGalleryUpdate(t *testing.T) {
	s := galleryAPI(t)
	_, it := s.save(`{"artifact":"` + s.made("a.png", pngBytes(t, 1, 1), "image/png").ID + `"}`)
	code, out := s.do("PATCH", "/v1/gallery/"+it.ID, `{"title":"Copertina","tags":["blog"]}`)
	if code != http.StatusOK || !strings.Contains(out, `"Copertina"`) || !strings.Contains(out, `"blog"`) {
		t.Fatalf("%d %s", code, out)
	}
	// the description is gone (20/12, Antonio): asked, refused as unknown
	if code, _ := s.do("PATCH", "/v1/gallery/"+it.ID, `{"description":"per il blog"}`); code != http.StatusBadRequest {
		t.Errorf("a description taken: %d", code)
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

// threeSaved is a gallery of a.png, b.png, c.png kept in that order,
// a.png bookmarked.
func threeSaved(t *testing.T) (*galleryServer, gallery.Item) {
	t.Helper()
	s := galleryAPI(t)
	var first gallery.Item
	for i, name := range []string{"a.png", "b.png", "c.png"} {
		_, it := s.save(`{"artifact":"` + s.made(name, pngBytes(t, i+1, 1), "image/png").ID + `","title":"` + name + `"}`)
		if i == 0 {
			first = it
		}
	}
	if code, out := s.do("PATCH", "/v1/gallery/"+first.ID, `{"saved":true}`); code != http.StatusOK || !strings.Contains(out, `"saved":"`) {
		t.Fatalf("%d %s", code, out)
	}
	return s, first
}

// Bookmarked (PATCH saved), an item comes first in every order; ?saved=1
// lists only the bookmarked; unbookmarked, it goes back in its place
// (15/12, Antonio).
func TestGallerySavedFirst(t *testing.T) {
	s, first := threeSaved(t)
	for q, want := range map[string]string{"": "a.png,c.png,b.png", "?sort=name": "a.png,b.png,c.png", "?sort=changed": "a.png,c.png,b.png", "?saved=1": "a.png", "?saved=1&sort=name": "a.png"} {
		if items, total := s.listed("/v1/gallery" + q); titles(items) != want || total != strconv.Itoa(len(items)) {
			t.Errorf("%q: %s (%s)", q, titles(items), total)
		}
	}
	var made Artifact
	s.json("GET", "/v1/artifacts/"+first.From, http.StatusOK, &made)
	if made.Gallery != first.ID || !made.GallerySaved {
		t.Errorf("its artifact: %q %v", made.Gallery, made.GallerySaved)
	}
	s.do("PATCH", "/v1/gallery/"+first.ID, `{"saved":false}`)
	if items, _ := s.listed("/v1/gallery"); titles(items) != "c.png,b.png,a.png" {
		t.Errorf("unsaved: %s", titles(items))
	}
	s.refused("?saved=yes")
}

// All of the bookmarked list deleted at once: the bookmarked only.
func TestGalleryBatchSaved(t *testing.T) {
	s, _ := threeSaved(t)
	if code, out := s.do("POST", "/v1/gallery/batch", `{"action":"delete","all":{"saved":true}}`); code != http.StatusOK || !strings.Contains(out, `"done":1`) {
		t.Fatalf("batch: %d %s", code, out)
	}
	if items, _ := s.listed("/v1/gallery"); titles(items) != "c.png,b.png" {
		t.Errorf("after the batch: %s", titles(items))
	}
}

// A picture at a size, in a format (15/12, Antonio: for a site, not its
// 4K): its long side that long, its type said; downloaded, named so; a
// size not known is refused.
func TestGallerySized(t *testing.T) {
	s := galleryAPI(t)
	_, it := s.save(`{"artifact":"` + s.made("post.png", pngBytes(t, 3200, 1800), "image/png").ID + `"}`)
	path := "/v1/gallery/" + it.ID + "/content"
	resp := s.raw("GET", path+"?size=medium&webp", "Authorization", "Bearer "+token)
	c, format, err := image.DecodeConfig(strings.NewReader(body(resp)))
	if err != nil || format != "webp" || c.Width != 1600 || c.Height != 900 || resp.Header.Get("Content-Type") != "image/webp" {
		t.Fatalf("%s %+v %v %s", format, c, err, resp.Header.Get("Content-Type"))
	}
	resp = s.raw("GET", path+"?size=small&download", "Authorization", "Bearer "+token)
	if got := resp.Header.Get("Content-Disposition"); got != `attachment; filename="post-800.png"` {
		t.Errorf("downloaded as %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); got != "private, no-cache" {
		t.Errorf("a sized copy kept as %q", got)
	}
	if code, _ := s.do("GET", path+"?size=huge", ""); code != http.StatusBadRequest {
		t.Errorf("a size not known: %d", code)
	}
}

// A picture asked at its own size, in its own format, keeps its own name
// (a .jpeg stays one); a GIF asked smaller is its own file, named so.
func TestGallerySizedName(t *testing.T) {
	it := gallery.Item{Name: "post.jpeg", MediaType: "image/jpeg", Width: 1200, Height: 800}
	for _, c := range []struct{ size, kind, want string }{
		{"original", "image/jpeg", "post.jpeg"},
		{"large", "image/jpeg", "post.jpeg"},
		{"small", "image/jpeg", "post-800.jpg"},
		{"original", "image/webp", "post.webp"},
		{"small", "image/gif", "post.jpeg"},
	} {
		if got := sizedName(it, c.size, c.kind); got != c.want {
			t.Errorf("%s %s: %s", c.size, c.kind, got)
		}
	}
}

// A sized copy's weight is asked first (the app says it as it is
// chosen, 15/12): its length, the copy made.
func TestGallerySizedWeight(t *testing.T) {
	s := galleryAPI(t)
	_, it := s.save(`{"artifact":"` + s.made("post.png", pngBytes(t, 3200, 1800), "image/png").ID + `"}`)
	head := s.raw("HEAD", "/v1/gallery/"+it.ID+"/content?size=small&webp", "Authorization", "Bearer "+token)
	if n := head.ContentLength; n <= 0 || head.StatusCode != http.StatusOK || head.Header.Get("Content-Type") != "image/webp" {
		t.Errorf("HEAD: %d %d %s", head.StatusCode, n, head.Header.Get("Content-Type"))
	}
}
