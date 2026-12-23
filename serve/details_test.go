// details_test.go: a work's details, from the Canvas's «Edit details» (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
)

// sent is a context's file as the app sends it.
type sent struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// putDetails sends the details of the artifact id.
func (s *tabServer) putDetails(id, description string, keep []string, add ...sent) (int, Details) {
	s.t.Helper()
	if keep == nil {
		keep = []string{}
	}
	in, err := json.Marshal(map[string]any{"description": description, "keep": keep, "add": add})
	if err != nil {
		s.t.Fatal(err)
	}
	code, body := s.do("PUT", "/v1/artifacts/"+id+"/details", string(in))
	var got Details
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			s.t.Fatal(err)
		}
	}
	return code, got
}

// getDetails reads the details of the artifact id.
func (s *tabServer) getDetails(id string) Details {
	s.t.Helper()
	var got Details
	s.json("GET", "/v1/artifacts/"+id+"/details", http.StatusOK, &got)
	return got
}

// said is d in a line: its description, then its files' names.
func said(d Details) string {
	out := d.Description
	for _, c := range d.Context {
		out += "|" + c.Name
	}
	return out
}

// textOf is the text kept of the context's file id, its failure the
// test's.
func (s *tabServer) textOf(id string) string {
	s.t.Helper()
	text, err := s.arts.ContextText(id)
	if err != nil {
		s.t.Fatal(err)
	}
	return text
}

// T3b #3, #10, #12, #15: a work's details, saved from one file, are
// read from any of its files; each file's text is kept for the agent.
func TestDetailsSavedAndRead(t *testing.T) {
	s := tabAPI(t, nil)
	if got := s.getDetails(s.book[0].ID); got.Context == nil || said(got) != "" {
		t.Fatalf("none: %+v", got)
	}
	code, d := s.putDetails(s.book[0].ID, "  Un libro di ricette  ", nil,
		sent{"appunti.md", []byte("# Uova\n")}, sent{"spesa.csv", []byte("uova,6\n")})
	if code != http.StatusOK || said(d) != "Un libro di ricette|appunti.md|spesa.csv" {
		t.Fatalf("%d %+v", code, d)
	}
	if got := s.getDetails(s.book[1].ID); said(got) != said(d) {
		t.Fatalf("%+v", got)
	}
	if text := s.textOf(d.Context[1].ID); text != "uova,6\n" {
		t.Fatal(text)
	}
	// kept one, the other gone
	if code, kept := s.putDetails(s.book[1].ID, "", []string{d.Context[1].ID}); code != http.StatusOK || said(kept) != "|spesa.csv" {
		t.Fatalf("%d %+v", code, kept)
	}
}

// T3b #7, #13: a file the context does not read, refused by its name:
// nothing saved, the others neither.
func TestDetailsRefusedWhole(t *testing.T) {
	s := tabAPI(t, nil)
	if code, _ := s.putDetails(s.book[0].ID, "prima", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	for name, f := range map[string]sent{
		"a kind not read":  {"foto.exe", []byte("MZ")},
		"not UTF-8":        {"note.txt", []byte{0xff, 0xfe}},
		"a PDF, no reader": {"rotto.pdf", []byte("not a pdf")},
		"too large":        {"grande.txt", bytes.Repeat([]byte("a"), maxContextFile+1)},
		"not a picture":    {"finta.png", []byte("not a picture")},
	} {
		code, body := s.do("PUT", "/v1/artifacts/"+s.book[0].ID+"/details", mustJSON(t, map[string]any{
			"description": "dopo", "keep": []string{}, "add": []sent{{"buono.txt", []byte("ok")}, f},
		}))
		if code != http.StatusBadRequest || !strings.Contains(body, f.Name) {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if got := s.getDetails(s.book[0].ID); got.Description != "prima" || len(got.Context) != 0 {
		t.Fatalf("%+v", got)
	}
	if code, _ := s.putDetails("nessuno", "", nil); code != http.StatusNotFound {
		t.Fatalf("unknown: %d", code)
	}
}

// encodedPicture is a w x h picture as a JPEG or a PNG.
func encodedPicture(t *testing.T, w, h int, asPNG bool) []byte {
	t.Helper()
	var b bytes.Buffer
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	err := jpeg.Encode(&b, m, nil)
	if asPNG {
		b.Reset()
		err = png.Encode(&b, m)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// copyOf is the copy kept of the context's file id, its failure the
// test's.
func (s *tabServer) copyOf(id string) []byte {
	s.t.Helper()
	p, err := s.arts.ContextCopy(id)
	if err != nil {
		s.t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		s.t.Fatal(err)
	}
	return data
}

// A phone's photo is kept at picture.ModelSide on its long side, its
// size the copy's, its media type said, no text.
func TestDetailsPictureKeptForTheModel(t *testing.T) {
	s := tabAPI(t, nil)
	code, d := s.putDetails(s.book[0].ID, "", nil, sent{"foto.JPG", encodedPicture(t, 4000, 3000, false)})
	if code != http.StatusOK || len(d.Context) != 1 || d.Context[0].MediaType != "image/jpeg" {
		t.Fatalf("%d %+v", code, d)
	}
	kept := s.copyOf(d.Context[0].ID)
	if c, _, err := image.DecodeConfig(bytes.NewReader(kept)); err != nil || c.Width != picture.ModelSide || c.Height != 1200 {
		t.Fatalf("%+v %v", c, err)
	}
	if d.Context[0].Size != int64(len(kept)) {
		t.Fatalf("its size is not the copy's: %d, %d", d.Context[0].Size, len(kept))
	}
	if _, err := s.arts.ContextText(d.Context[0].ID); err == nil {
		t.Fatal("a picture has a text")
	}
}

// A picture already small keeps its size and, a PNG, its format.
func TestDetailsSmallPictureKeepsItsSize(t *testing.T) {
	s := tabAPI(t, nil)
	code, d := s.putDetails(s.book[0].ID, "", nil, sent{"logo.png", encodedPicture(t, 300, 200, true)})
	if code != http.StatusOK || d.Context[0].MediaType != "image/png" {
		t.Fatalf("%d %+v", code, d)
	}
	if c, f, err := image.DecodeConfig(bytes.NewReader(s.copyOf(d.Context[0].ID))); err != nil || c.Width != 300 || c.Height != 200 || f != "png" {
		t.Fatalf("%+v %s %v", c, f, err)
	}
}

// Regression: a PNG bomb (>50 MP) uploaded to a work's context is refused
// with a message saying it exceeds 50 megapixels.
func TestDetailsPictureTooManyPixels(t *testing.T) {
	s := tabAPI(t, nil)
	bomb := encodedPicture(t, 1, 1, true)
	binary.BigEndian.PutUint32(bomb[16:], 8192)
	binary.BigEndian.PutUint32(bomb[20:], 8192)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	code, body := s.do("PUT", "/v1/artifacts/"+s.book[0].ID+"/details", mustJSON(t, map[string]any{
		"description": "", "keep": []string{}, "add": []sent{{"bomb.png", bomb}},
	}))
	if code != http.StatusBadRequest || !strings.Contains(body, "50 megapixels") {
		t.Fatalf("%d %s", code, body)
	}
}

// mustJSON is v in JSON.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// T3b #10: a document of a work renamed alone keeps its work's details
// (a file of no work's follow it: artifact's TestDetailsFollowAMove).
func TestDetailsFollowARename(t *testing.T) {
	s := tabAPI(t, nil)
	if code, _ := s.putDetails(s.book[0].ID, "libro", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	code, got := s.renameTab(s.book[0].ID, "Inizio")
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if d := s.getDetails(got.ID); d.Description != "libro" {
		t.Fatalf("%+v", d)
	}
}

// T3b #12: a document's text is the host's reader's (Config.ReadDocument),
// kept for the agent; one it fails on refused by its name, one of a
// kind it does not read refused as with none.
func TestDetailsReadADocumentByTheHost(t *testing.T) {
	s := tabAPI(t, func(cfg *Config) {
		cfg.ReadDocument = func(name string, data []byte) (string, bool, error) {
			switch name {
			case "bozza.docx":
				return "Bozza del capitolo", true, nil
			case "rotto.pdf":
				return "", true, errors.New("damaged")
			}
			return "", false, nil
		}
	})
	code, d := s.putDetails(s.book[0].ID, "", nil, sent{"/home/x/bozza.docx", []byte("PK")})
	if code != http.StatusOK || said(d) != "|bozza.docx" {
		t.Fatalf("%d %+v", code, d)
	}
	if text := s.textOf(d.Context[0].ID); text != "Bozza del capitolo" {
		t.Fatal(text)
	}
	for _, f := range []sent{{"rotto.pdf", []byte("x")}, {"foto.exe", []byte("MZ")}} {
		if code, body := s.do("PUT", "/v1/artifacts/"+s.book[0].ID+"/details", mustJSON(t, map[string]any{"description": "", "keep": []string{}, "add": []sent{f}})); code != http.StatusBadRequest || !strings.Contains(body, f.Name) {
			t.Errorf("%s: %d %s", f.Name, code, body)
		}
	}
}

// Regression: writeDetails checks description and file count limits
// before invoking ReadDocument on uploaded files.
func TestDetailsChecksLimitsBeforeReadingDocuments(t *testing.T) {
	reads := 0
	s := tabAPI(t, func(cfg *Config) {
		cfg.ReadDocument = func(name string, data []byte) (string, bool, error) {
			reads++
			return "ok", true, nil
		}
	})
	many := make([]sent, artifact.MaxContext+1)
	for i := range many {
		many[i] = sent{"bozza.docx", []byte("PK")}
	}
	code, _ := s.putDetails(s.book[0].ID, "", nil, many...)
	if code != http.StatusBadRequest || reads != 0 {
		t.Fatalf("too many files: code=%d reads=%d", code, reads)
	}
	tooLong := strings.Repeat("è", artifact.MaxDescription+1)
	code, _ = s.putDetails(s.book[0].ID, tooLong, nil, sent{"bozza.docx", []byte("PK")})
	if code != http.StatusBadRequest || reads != 0 {
		t.Fatalf("too long description: code=%d reads=%d", code, reads)
	}
}

// A sound or a video of a context is kept as it is, with no text, and the
// host told where; what is not one is refused; with no host to transcribe
// it none is taken.
func TestDetailsTakeARecording(t *testing.T) {
	var told []string
	s := tabAPI(t, func(cfg *Config) { cfg.Recorded = func(path string) { told = append(told, path) } })
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 64)...)
	code, d := s.putDetails(s.book[0].ID, "", nil, sent{"nota.mp3", mp3}, sent{"a.md", []byte("a")})
	if code != http.StatusOK || len(d.Context) != 2 || d.Context[0].MediaType != "audio/mpeg" || len(told) != 1 {
		t.Fatalf("%d %+v %v", code, d, told)
	}
	if data, err := os.ReadFile(told[0]); err != nil || len(data) != len(mp3) {
		t.Fatal(err)
	}
	if code, _ := s.putDetails(s.book[0].ID, "", nil, sent{"finto.mp3", []byte("<html>")}); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	deaf := tabAPI(t, nil)
	if code, _ := deaf.putDetails(deaf.book[0].ID, "", nil, sent{"nota.mp3", mp3}); code != http.StatusBadRequest {
		t.Fatal(code)
	}
}

// linkServer is a tabServer with a gallery, and one picture in it.
func linkServer(t *testing.T) (*tabServer, *gallery.Local, gallery.Item) {
	t.Helper()
	gal, err := gallery.NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	title := "Il forno"
	it, _, err := gal.Add(context.Background(), "forno.svg", strings.NewReader("<svg xmlns='http://www.w3.org/2000/svg'/>"), gallery.Meta{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	return tabAPI(t, func(cfg *Config) { cfg.Gallery = gal }), gal, it
}

// link sends the details of the artifact id with links alone.
func (s *tabServer) link(id string, links ...Link) (int, Details) {
	s.t.Helper()
	in, err := json.Marshal(map[string]any{"description": "", "keep": []string{}, "link": links})
	if err != nil {
		s.t.Fatal(err)
	}
	code, body := s.do("PUT", "/v1/artifacts/"+id+"/details", string(in))
	var got Details
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			s.t.Fatal(err)
		}
	}
	return code, got
}

// 23/12: a context refers to the library's and the gallery's by ID, says
// each by its name of now, and that it is gone when it is.
func TestDetailsLink(t *testing.T) {
	s, gal, it := linkServer(t)
	price := s.docAt("chat2", filepath.Join(s.artifactServer.dir, "Listino.md"), "# Listino\n")
	code, d := s.link(s.book[0].ID, Link{Artifact: price.ID}, Link{Gallery: it.ID})
	if code != http.StatusOK || linkedSaid(d) != "|Listino|Il forno" {
		t.Fatalf("%d %+v", code, d)
	}
	if code, _ := s.renameTab(price.ID, "Prezzi"); code != http.StatusOK {
		t.Fatal(code)
	}
	if d = s.getDetails(s.book[0].ID); linkedSaid(d) != "|Prezzi|Il forno" {
		t.Fatalf("after a rename: %+v", d)
	}
	if err := errors.Join(gal.Remove(context.Background(), it.ID), os.Remove(d.Context[0].Artifact)); err != nil {
		t.Fatal(err)
	}
	if d = s.getDetails(s.book[0].ID); linkedSaid(d) != "|Listino gone|Il forno gone" {
		t.Fatalf("gone: %+v", d)
	}
}

// linkedSaid is d's context in a line: each name, and whether it is gone.
func linkedSaid(d Details) string {
	out := ""
	for _, c := range d.Context {
		out += "|" + c.Name
		if c.Missing {
			out += " gone"
		}
	}
	return out
}

// A chapter linked is its book, once, called so, and there while a
// chapter is; never in its own context, from any of its chapters.
func TestDetailsLinkAWork(t *testing.T) {
	s, _, _ := linkServer(t)
	price := s.docAt("chat2", filepath.Join(s.artifactServer.dir, "Listino.md"), "# Listino\n")
	if _, d := s.link(price.ID, Link{Artifact: s.book[1].ID}, Link{Artifact: s.book[0].ID}); linkedSaid(d) != "|Libro" {
		t.Fatalf("%+v", d)
	}
	if code, _ := s.link(s.book[0].ID, Link{Artifact: s.book[1].ID}); code != http.StatusBadRequest {
		t.Fatalf("in its own context: %d", code)
	}
	// one chapter left is called as its file, as in the library
	for i, want := range []string{"|Capitolo 2", "|Libro gone"} {
		if err := os.Remove(s.book[i].Path); err != nil {
			t.Fatal(err)
		}
		if d := s.getDetails(price.ID); linkedSaid(d) != want {
			t.Fatalf("%d chapters gone: %+v", i+1, d)
		}
	}
}

// A recording linked is told to the host once all is kept, never for a
// save refused.
func TestDetailsLinkRecorded(t *testing.T) {
	var told []string
	gal, err := gallery.NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	it, _, err := gal.Add(context.Background(), "nota.mp3", strings.NewReader("\xff\xfb\x90\x64"+strings.Repeat("\x00", 64)), gallery.Meta{})
	if err != nil {
		t.Fatal(err)
	}
	s := tabAPI(t, func(cfg *Config) { cfg.Gallery, cfg.Recorded = gal, func(p string) { told = append(told, p) } })
	if code, _ := s.link(s.book[0].ID, Link{Gallery: it.ID}, Link{Gallery: "none"}); code != http.StatusNotFound || told != nil {
		t.Fatalf("%d %v", code, told)
	}
	if code, _ := s.link(s.book[0].ID, Link{Gallery: it.ID}); code != http.StatusOK || !slices.Equal(told, []string{gal.Path(it)}) {
		t.Fatalf("%d %v", code, told)
	}
}

func TestDetailsLinkRefused(t *testing.T) {
	s, _, it := linkServer(t)
	for name, c := range map[string]struct {
		link Link
		code int
	}{
		"nothing":     {Link{}, http.StatusBadRequest},
		"two":         {Link{Artifact: s.book[1].ID, Gallery: it.ID}, http.StatusBadRequest},
		"itself":      {Link{Artifact: s.book[0].ID}, http.StatusBadRequest},
		"no artifact": {Link{Artifact: "none"}, http.StatusNotFound},
		"no item":     {Link{Gallery: "none"}, http.StatusNotFound},
	} {
		if code, _ := s.link(s.book[0].ID, Link{Gallery: it.ID}, c.link); code != c.code {
			t.Errorf("%s: %d, want %d", name, code, c.code)
		}
	}
	if d := s.getDetails(s.book[0].ID); len(d.Context) != 0 {
		t.Fatalf("something kept: %+v", d)
	}
}

// The library is searched by title, its work's too.
func TestArtifactsWithWords(t *testing.T) {
	s := tabAPI(t, nil)
	s.docAt("chat2", filepath.Join(s.artifactServer.dir, "Listino.md"), "# L\n")
	for words, n := range map[string]int{"": 2, "LIST": 1, "libro": 1, "nulla": 0} {
		var got Artifacts
		s.json("GET", "/v1/artifacts?q="+words, http.StatusOK, &got)
		if len(got.Artifacts) != n {
			t.Errorf("%q: %d, want %d", words, len(got.Artifacts), n)
		}
	}
}
