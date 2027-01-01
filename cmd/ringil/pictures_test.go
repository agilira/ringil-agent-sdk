// pictures_test.go: an image of its own is a media, no work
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

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// withPictures is the app with an image model; it gives how many images
// were made, by the artifacts.
func withPictures(t *testing.T, steps []fake.Step, fn func(h *harness, srv *serve.Server, call appCall)) {
	t.Helper()
	picturesBody(t, "", steps, func(h *harness, call appCall) { fn(h, h.c.server, call) })
}

// picturesBody is withPictures with more in ringil.yaml.
func picturesBody(t *testing.T, more string, steps []fake.Step, fn func(h *harness, call appCall)) {
	t.Helper()
	body := "providers:\n  - name: openai\n    models:\n      - id: m\n        caps: [text]\n      - id: m2\n        caps: [text]\n" +
		"  - name: replicate\n    base: " + replicateAPI(t).URL + "\n    key: REPLICATE_API_TOKEN\n    models:\n      - id: black-forest-labs/flux-schnell\n        caps: [image_gen]\nmodels: [openai:m]\n" + more
	appAPISetup(t, []string{"--allow-http"}, body, steps, func(c *cli) {
		was := c.getenv
		c.getenv = func(k string) string {
			if k == "REPLICATE_API_TOKEN" {
				return "good"
			}
			return was(k)
		}
	}, func(h *harness, _ *serve.Server, call appCall) { fn(h, call) })
}

// asks runs what the user writes in c-1, and is what the last request has.
func asks(t *testing.T, h *harness, call appCall, input, more string) string {
	t.Helper()
	sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c-1","mode":"accept-edits","input":`+saidJSON(input)+more+`}`, http.StatusCreated)))
	if sn.State != serve.Completed {
		t.Fatalf("%s: %s %+v", input, sn.State, sn.Error)
	}
	r := h.script.Requests()
	return requestText(r[len(r)-1])
}

func artifacts1(t *testing.T, call appCall) map[string]string {
	t.Helper()
	var all struct{ Artifacts []struct{ Path string } }
	out := must(t, call, "GET", "/v1/conversations/c-1/artifacts", "", http.StatusOK)
	if err := json.Unmarshal([]byte(out), &all); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	got := map[string]string{}
	for _, a := range all.Artifacts {
		got[unnumbered(a.Path)] = filepath.Base(filepath.Dir(a.Path))
	}
	return got
}

func aPicture(title, prompt, path string) fake.Step {
	return fake.Call(generateImageTool, saidJSON(map[string]any{"title": title, "prompt": prompt, "path": path, "alone": true}))
}

// Asked for a photo, it is made at once, among the media, and starts no
// work (24/12: told to start one, the agent drew the photo in SVG).
func TestAPhotoIsNoWork(t *testing.T) {
	steps := []fake.Step{
		aPicture("Bambino in bici", "Photograph of a child on a bicycle", "bici.png"), fake.Reply("ecco"),
		aPicture("", "Photograph of a green lizard", "img/lucertola.png"), fake.Reply("ecco"),
	}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		for _, say := range []string{"Mi fai la foto di un bambino in bici?", "e una lucertola"} {
			if got := asks(t, h, call, say, ""); !strings.Contains(got, "Made 1 of 1 image(s)") {
				t.Fatalf("%s: %s", say, got)
			}
		}
		if got := artifacts1(t, call); got["bici.png"] != serve.MediaFolder || got["lucertola.png"] != serve.MediaFolder {
			t.Errorf("%v", got)
		}
		if got := h.c.allWorks().Folders(); len(got) != 0 {
			t.Errorf("works %v", got)
		}
	})
}

// A drawing in code is refused by nothing, whatever words are near.
func TestADrawingIsNeverRefused(t *testing.T) {
	svg := fake.Call("write_file", `{"path":"logo.svg","content":"<svg xmlns='http://www.w3.org/2000/svg'/>"}`)
	for _, say := range []string{"un logo per il mio studio fotografico", "un disegno dalla foto", "la foto di una bici in SVG"} {
		withPictures(t, []fake.Step{fake.Call(startWorkTool, `{"title":"Segno","kind":"illustration"}`), svg, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
			asks(t, h, call, say, "")
			if got := artifacts1(t, call); got["logo.svg"] != "segno" {
				t.Errorf("%s: %v", say, got)
			}
		})
	}
}

// shopOf is a chat of no project's workshop on a folder of its own.
func shopOf(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{h.dir}, Movable: true})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws, h.c.shop = ws, newWorkshop(h.dir)
	h.c.shop.start, h.c.shop.at = ws.SetStart, ws.Start
	return h
}

// maker is an image model that runs before its image is given.
type maker struct{ before func() error }

func (maker) Model() string { return "a" }

func (m maker) MakeImages(context.Context, agent.ImageRequest) (*agent.ImageResult, error) {
	if err := m.before(); err != nil {
		return nil, err
	}
	return &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}}, nil
}

func makes(ctx context.Context, h *harness, in imageIn, before func() error) error {
	in.Prompt = "x"
	_, err := h.c.makeImages(ctx, imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: maker{before}, edits: true}, in, nil)
	return err
}

func fine() error { return nil }

func isThere(t *testing.T, h *harness, want ...string) {
	t.Helper()
	for _, p := range want {
		path := filepath.Join(h.dir, filepath.FromSlash(p))
		if made, _ := filepath.Glob(strings.TrimSuffix(path, ".png") + "-??????.png"); len(made) == 0 && !there(path) {
			t.Errorf("no %s", p)
		}
	}
}

func onWork(t *testing.T, h *harness, title, kind, file string) {
	t.Helper()
	if _, err := h.c.shop.make(t.Context(), startWorkIn{Title: title, Kind: kind}); err != nil {
		t.Fatal(err)
	}
	if file == "" {
		return
	}
	if _, err := h.c.ws.SaveNew(t.Context(), file, []byte("x")); err != nil {
		t.Fatal(err)
	}
}

// Whatever way its path is written: one of its own among the media, one of
// the work the run is on in it.
func TestWhereAnImageGoes(t *testing.T) {
	for _, x := range []struct {
		alone              bool
		path, before, site string
	}{
		{true, "gatto.png", "Media/gatto.png", "Media/gatto.png"},
		{true, "./img/gatto.png", "Media/gatto.png", "Media/gatto.png"},
		{false, "img/gatto.png", "Media/gatto.png", "sito/img/gatto.png"},
		{true, "/gatto.png", "Media/gatto.png", "Media/gatto.png"},
		{true, "/nuovo/gatto.png", "Media/gatto.png", "Media/gatto.png"},
		{true, "/altro/gatto.png", "altro/gatto.png", "altro/gatto.png"},
	} {
		for when, want := range map[string]string{"before": x.before, "site": x.site} {
			h := shopOf(t)
			if err := os.Mkdir(filepath.Join(h.dir, "altro"), 0o750); err != nil {
				t.Fatal(err)
			}
			if when != "before" {
				onWork(t, h, "Sito", "web", "index.html")
			}
			in := imageIn{Alone: x.alone, Path: x.path}
			if strings.HasPrefix(x.path, "/") {
				in.Path = filepath.Join(h.dir, x.path)
			}
			if err := makes(t.Context(), h, in, fine); err != nil {
				t.Errorf("%+v %s: %v", x, when, err)
			}
			isThere(t, h, want)
			if h.c.shop.title != map[bool]string{true: "Sito"}[when != "before"] {
				t.Errorf("the run moved to %q", h.c.shop.title)
			}
		}
	}
}

// One that failed leaves nothing; one of a name no disk takes is not paid;
// one goes where the run was when it was asked, a worker's too.
func TestAnImageIsNotPaidForNothing(t *testing.T) {
	h := shopOf(t)
	if makes(t.Context(), h, imageIn{Title: "Gatto", Path: "gatto.png"}, func() error { return errors.New("X", "no") }) == nil || there(filepath.Join(h.dir, serve.MediaFolder)) {
		t.Error("a failed image left something")
	}
	never := func() error { t.Error("paid"); return nil }
	if makes(t.Context(), h, imageIn{Path: strings.Repeat("a", 300) + ".png"}, never) == nil {
		t.Error("a name too long")
	}
	onWork(t, h, "Sito", "web", "index.html")
	moves := func() error { _, err := h.c.shop.begin("Altro"); return err }
	if err := makes(delegate.WithCurrent(t.Context(), delegate.Info{}), h, imageIn{Path: "hero.png"}, moves); err != nil {
		t.Fatal(err)
	}
	isThere(t, h, "sito/hero.png")
}

// A work started again with nothing in it is the same one, of the kind
// said last; another waits for its files.
func TestAnEmptyWorkIsStartedAgain(t *testing.T) {
	h := shopOf(t)
	onWork(t, h, "Bici", "illustration", "")
	onWork(t, h, "bici", "web", "")
	if there(filepath.Join(h.dir, "bici-2")) {
		t.Error("two of it")
	}
	if _, err := h.c.shop.make(t.Context(), startWorkIn{Title: "Altro"}); err == nil {
		t.Error("another started over an empty one")
	}
}

// The Media folder in any case still triggers numbering and unnumbered.
func TestMediaFolderInAnyCase(t *testing.T) {
	h := shopOf(t)
	if got := unnumbered(filepath.Join(h.dir, "media", "cat-123456.png")); got != "cat.png" {
		t.Errorf("unnumbered lowercase media: %q", got)
	}
	got := h.c.shop.imagePath(filepath.Join(h.dir, "media", "cat.png"), false)
	if filepath.Base(got) == "cat.png" || !strings.HasPrefix(filepath.Base(got), "cat-") {
		t.Errorf("lowercase media path was not numbered: %q", got)
	}
}

// madeImage normalizes uncleaned absolute paths when checking a.Before: a
// moved image's holds the cleaned real path.
func TestAnImageFoundByItsPathOfBefore(t *testing.T) {
	h := shopOf(t)
	imgPath := filepath.Join(h.dir, "Media", "moved.png")
	put(t, imgPath)
	store, err := h.c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	oldPath := pathsec.Real(filepath.Join(h.dir, "old.png"))
	if _, err := store.Add(t.Context(), artifact.Artifact{
		Path: imgPath, Title: "Moved", Kind: artifact.Image, MediaType: "image/png",
		Scope: "c-1", Size: int64(len(pngData)), SHA256: strings.Repeat("a", 64), Before: []string{oldPath},
	}); err != nil {
		t.Fatal(err)
	}
	h.c.runConversation = "c-1"
	uncleaned := filepath.Join(h.dir, "sub", "..", "old.png")
	found, err := h.c.madeImage(t.Context(), uncleaned)
	if err != nil || found != imgPath {
		t.Errorf("madeImage did not match canonical Before: %q %v", found, err)
	}
}
