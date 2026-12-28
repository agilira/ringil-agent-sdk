// picturelife_test.go: an image paid is kept, and is its chat's own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// The regressions of the audit of 24/12.

func put(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pngData, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Where it cannot be saved it is not paid for.
func TestAnImageWithNoPlaceIsNotPaid(t *testing.T) {
	for name, x := range map[string]struct {
		before func(h *harness)
		in     imageIn
	}{
		"Media a file":   {func(h *harness) { put(t, filepath.Join(h.dir, "Media")) }, imageIn{Path: "g.png"}},
		"a long folder":  {func(h *harness) { onWork(t, h, "Sito", "web", "index.html") }, imageIn{Path: strings.Repeat("a", 300) + "/g.png"}},
		"in a file":      {func(h *harness) { onWork(t, h, "Sito", "web", "index.html") }, imageIn{Path: "index.html/g.png"}},
		"no name":        {func(*harness) {}, imageIn{Path: ".png"}},
		"from a drawing": {func(*harness) {}, imageIn{Path: "g.png", From: []string{"logo.svg"}}},
		"from no file of that folder": {func(h *harness) { put(t, filepath.Join(h.dir, "Media", "logo.png")) },
			imageIn{Path: "g.png", From: []string{"clienti/rossi/logo.png"}}},
	} {
		h := shopOf(t)
		x.before(h)
		if err := makes(t.Context(), h, x.in, func() error { t.Errorf("%s: paid", name); return nil }); err == nil {
			t.Errorf("%s: made", name)
		}
	}
}

// Paid, it is saved: the names all taken, a long one taken, the run
// stopped as it comes.
func TestAnImagePaidIsKept(t *testing.T) {
	h := shopOf(t)
	onWork(t, h, "Sito", "web", "index.html")
	for range 102 {
		h.c.spare.made = nil // as in as many turns
		if err := makes(t.Context(), h, imageIn{Path: "foto.png"}, fine); err != nil {
			t.Fatal(err)
		}
	}
	h.c.spare.made = nil
	for range 2 {
		if err := makes(t.Context(), h, imageIn{Path: strings.Repeat("a", 236) + ".png"}, fine); err != nil {
			t.Fatal(err)
		}
	}
	h.c.spare.made = nil
	ctx, stop := context.WithCancel(t.Context())
	if err := makes(ctx, h, imageIn{Path: "ultima.png"}, func() error { stop(); return nil }); err != nil {
		t.Error(err)
	}
	isThere(t, h, "sito/ultima.png")
}

// A work moved away while the run is on it is not made again by an image;
// one whose folder went, started again, has it back; in a project too the
// same empty work is one.
func TestTheWorkOfAnImage(t *testing.T) {
	h := shopOf(t)
	onWork(t, h, "Sito", "web", "index.html")
	if err := os.RemoveAll(filepath.Join(h.dir, "sito")); err != nil {
		t.Fatal(err)
	}
	if err := makes(t.Context(), h, imageIn{Path: "hero.png"}, fine); err != nil || there(filepath.Join(h.dir, "sito")) {
		t.Errorf("a ghost: %v", err)
	}
	h = shopOf(t)
	onWork(t, h, "Bici", "web", "")
	if err := os.Remove(filepath.Join(h.dir, "bici")); err != nil {
		t.Fatal(err)
	}
	onWork(t, h, "Bici", "web", "")
	isThere(t, h, "bici")
	h = shopOf(t)
	h.c.shop.project = true
	onWork(t, h, "Sito", "illustration", "")
	onWork(t, h, "sito", "web", "")
	onWork(t, h, "Media", "web", "")
	if there(filepath.Join(h.dir, "sito-2")) || there(filepath.Join(h.dir, "media")) {
		t.Error("two of it, or the media's folder")
	}
}

type picture1 struct{ ID, Path, Title, Call, State string }

func picturesOf(t *testing.T, call appCall, chat string) []picture1 {
	t.Helper()
	var all struct{ Artifacts []picture1 }
	if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/conversations/"+chat+"/artifacts", "", http.StatusOK)), &all); err != nil {
		t.Fatal(err)
	}
	return all.Artifacts
}

func asksIn(t *testing.T, h *harness, call appCall, chat, input string) string {
	t.Helper()
	sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"`+chat+`","mode":"accept-edits","input":`+saidJSON(input)+`}`, http.StatusCreated)))
	if sn.State != serve.Completed {
		t.Fatalf("%s: %s %+v", input, sn.State, sn.Error)
	}
	r := h.script.Requests()
	return requestText(r[len(r)-1])
}

// foundIn is the image that from names in chat, whose tools start in dir.
func foundIn(t *testing.T, h *harness, chat, dir, from string) (string, error) {
	t.Helper()
	ws, err := files.New(files.Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	c := h.c.forRun()
	defer c.shutdown()
	c.runConversation, c.ws = chat, ws
	return c.madeImage(t.Context(), from)
}

// Deleted, renamed, asked for by another chat: each keeps its own.
func TestAnImageIsItsChats(t *testing.T) {
	cat := aPicture("Gatto", "x", "gatto.png")
	withPictures(t, []fake.Step{cat, fake.Reply("ok"), cat, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "un gatto")
		asksIn(t, h, call, "c-2", "un gatto")
		one, two := picturesOf(t, call, "c-1")[0], picturesOf(t, call, "c-2")[0]
		for _, x := range []picture1{one, two} { // both may be called so
			must(t, call, "PATCH", "/v1/artifacts/"+x.ID, `{"title":"Natale"}`, http.StatusOK)
		}
		if err := os.Remove(one.Path); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if got, err := foundIn(t, h, "c-1", dir, "gatto.png"); err != nil || got != "gatto.png" {
			t.Errorf("started from another chat's: %s %v", got, err)
		}
		if got, err := foundIn(t, h, "c-2", dir, "gatto.png"); err != nil || got != two.Path {
			t.Errorf("renamed, not found: %s %v", got, err)
		}
		if now := picturesOf(t, call, "c-1")[0]; now.State != "missing" || now.Title != "Natale" {
			t.Errorf("%+v", now)
		}
	})
}

// Moved into a project, a chat takes its images and goes on from them, by
// the name or the path it knew.
func TestAChatMovedTakesItsImages(t *testing.T) {
	withPictures(t, []fake.Step{aPicture("Gatto", "x", "gatto.png"), fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "un gatto")
		was := picturesOf(t, call, "c-1")[0]
		p := newProject(t, call, `{"name":"Natale"}`)
		must(t, call, "POST", "/v1/conversations/c-1/move", `{"project":"`+p.ID+`"}`, http.StatusOK)
		now := picturesOf(t, call, "c-1")[0]
		if !strings.HasPrefix(now.Path, pathsec.Real(p.Folder)) || now.Title != "Gatto" || now.State == "missing" || there(was.Path) {
			t.Errorf("%+v", now)
		}
		for _, from := range []string{"gatto.png", was.Path} {
			if got, err := foundIn(t, h, "c-1", p.Folder, from); err != nil || got != now.Path {
				t.Errorf("%s: %s %v", from, got, err)
			}
		}
	})
}

// Two of a name in a chat: asked which, never one or the other.
func TestTwoImagesOfAName(t *testing.T) {
	cat := aPicture("Gatto", "x", "gatto.png")
	withPictures(t, []fake.Step{cat, cat, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "due gatti")
		if got, err := foundIn(t, h, "c-1", t.TempDir(), "gatto.png"); err == nil {
			t.Errorf("chose %s", got)
		}
	})
}

// A photo for a site made in a message before is in the site.
func TestAPhotoForTheSiteOfBefore(t *testing.T) {
	photo := fake.Step{Calls: []agent.ToolCall{{ID: "p", Name: generateImageTool, Input: json.RawMessage(`{"title":"Gatto","prompt":"x","path":"gatto.png"}`)}}}
	withPictures(t, []fake.Step{fake.Call(startWorkTool, `{"title":"Sito","kind":"web"}`), fake.Call("write_file", `{"path":"index.html","content":"<img src=\"gatto.png\">"}`), fake.Reply("ok"), photo, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "un sito")
		asksIn(t, h, call, "c-1", "mettici un gatto")
		if got := artifacts1(t, call); got["gatto.png"] != "sito" {
			t.Errorf("%v", got)
		}
	})
}

// An image made in a project's chat has the project's name as a tag; one
// of no project, none.
func TestAProjectsImageHasItsTag(t *testing.T) {
	cat := aPicture("Gatto", "x", "gatto.png")
	for _, in := range []bool{true, false} {
		withPictures(t, []fake.Step{cat, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
			more, want := "", `"tags":[]`
			if in {
				more, want = `,"project":"`+newProject(t, call, `{"name":"Pizzeria"}`).ID+`"`, `"tags":["Pizzeria"]`
			}
			asks(t, h, call, "un gatto", more)
			var got string
			eventually.True(t, "the image in the gallery", func() bool {
				got = must(t, call, "GET", "/v1/gallery", "", http.StatusOK)
				return strings.Contains(got, `"tags"`)
			})
			if !strings.Contains(got, want) {
				t.Errorf("project %v: %s", in, got)
			}
		})
	}
}

// A date in a name is no number of ours: another image is not taken for it.
func TestADateIsNoNumber(t *testing.T) {
	if unnumbered("/w/sito/foto-241224.png") != "foto-241224.png" || unnumbered("/w/Media/foto-241224-2.png") != "foto.png" {
		t.Error("a name of a work's image changed")
	}
}

// An image the model gave no title is called by its words, and one made
// where there were others is said to be new, by a model that changes none.
func TestAnotherImageIsSaidToBeNew(t *testing.T) {
	steps := []fake.Step{aPicture("", "a cat", "gatto-sul_divano.png"), fake.Reply("ok"), aPicture("", "a black cat", "gatto-nero.png"), fake.Reply("ok")}
	picturesBody(t, "", steps, func(h *harness, call appCall) {
		asksIn(t, h, call, "c-1", "un gatto sul divano")
		asksIn(t, h, call, "c-1", "fallo nero")
		titles := map[string]bool{}
		for _, a := range picturesOf(t, call, "c-1") {
			titles[a.Title] = true
		}
		if !titles["Gatto sul divano"] || !titles["Gatto nero"] {
			t.Errorf("%v", titles)
		}
		reqs := h.script.Requests()
		if strings.Contains(toldInAll(reqs[1]), madeAnew) || !strings.Contains(toldInAll(reqs[3]), madeAnew) {
			t.Error("the first said to be another, or the second not")
		}
	})
	if titleFromName("a/-.png") != "" || titleFromName("è-qui.png") != "È qui" {
		t.Error("titleFromName")
	}
}
