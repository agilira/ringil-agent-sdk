// images_test.go: generate_image's making, counting and saving
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// fakeMaker answers every request with res and err, and counts them.
type fakeMaker struct {
	res   *agent.ImageResult
	err   error
	calls int
}

func (f *fakeMaker) MakeImages(context.Context, agent.ImageRequest) (*agent.ImageResult, error) {
	f.calls++
	return f.res, f.err
}

func (f *fakeMaker) Model() string { return "m" }

// pngData is the smallest PNG header: enough to be taken for one.
var pngData = []byte("\x89PNG\r\n\x1a\n0000")

// imageCLI is a harness with a workspace in its folder.
func imageCLI(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{h.dir}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws = ws
	return h
}

// A model that fails is paid all the same, and no other is asked in its
// place: their prices differ (07/12). The images made are saved, never
// over a file, and their cost counted.
func TestImagesNoFallBackAndCount(t *testing.T) {
	h := imageCLI(t)
	failed := &fakeMaker{res: &agent.ImageResult{Usage: agent.Usage{Cost: 0.01}}, err: errors.New(agent.ErrProviderResponse, "no")}
	if _, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "a"}, maker: failed}, imageIn{Prompt: "a plate", Path: "cover.png"}); err == nil || !strings.Contains(err.Error(), "google:a") {
		t.Fatalf("made: %v", err)
	}
	made := &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}, Usage: agent.Usage{Cost: 0.02}}}
	if err := os.WriteFile(filepath.Join(h.dir, "cover.png"), []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "b"}, maker: made}, imageIn{Prompt: "a plate", Path: "cover.png"})
	if err != nil || !strings.Contains(out, "cover-2.png") {
		t.Fatalf("%q %v", out, err)
	}
	if data, _ := os.ReadFile(filepath.Join(h.dir, "cover.png")); string(data) != "theirs" {
		t.Error("a file was written over")
	}
	if got := h.c.ledger().Spent().Total; math.Abs(got-0.03) > 1e-9 {
		t.Errorf("spent %v, want both", got)
	}
}

// The chat's image model is the one chosen for it, else the first; one
// chosen that is not here is said, never replaced by another.
func TestImagesPickModel(t *testing.T) {
	here := []imageModel{{ref: modelRef{"google", "nano"}}, {ref: modelRef{"google", "pro"}}}
	for _, c := range []struct {
		here         []imageModel
		chosen, want string
		ok, refused  bool
	}{
		{here, "", "nano", true, false},          // the first
		{here, "google:pro", "pro", true, false}, // the chosen
		{here, "google:veo", "", true, true},     // chosen, not here: said
		{nil, "", "", false, false},              // none makes images
	} {
		m, ok, err := pickModel(c.here, c.chosen, "image")
		said := err != nil && strings.Contains(err.Error(), c.chosen) && strings.Contains(err.Error(), "No other model")
		if m.ref.model != c.want || ok != c.ok || (err != nil) != c.refused || (c.refused && !said) {
			t.Errorf("%q: %+v %v %v", c.chosen, m, ok, err)
		}
	}
}

// A model refusing says why; a path that is not an image's, or too many
// images to start from, are refused before any call.
func TestImagesRefused(t *testing.T) {
	h := imageCLI(t)
	refusing := &fakeMaker{res: &agent.ImageResult{Text: "I cannot."}, err: errors.New(agent.ErrMedia, "the model made no image. I cannot.")}
	model := imageModel{ref: modelRef{"google", "a"}, maker: refusing}
	if _, err := h.c.makeImages(context.Background(), model, imageIn{Prompt: "x", Path: "a.png"}); err == nil || !strings.Contains(err.Error(), "I cannot") {
		t.Fatalf("%v", err)
	}
	for _, in := range []imageIn{
		{Prompt: "x", Path: "a.txt"},
		{Prompt: "x", Path: filepath.Join(h.dir, "..", "out.png")},
		{Prompt: "x", Path: ".env.png"},
		{Prompt: "x", Path: "a.png", From: make([]string, 9)},
	} {
		if _, err := h.c.makeImages(context.Background(), model, in); err == nil {
			t.Errorf("%+v made", in)
		}
	}
	if refusing.calls != 1 {
		t.Errorf("%d calls", refusing.calls)
	}
}

// Images saved before one could not be are an answer, not an error: they
// were paid and are there; the model is told the others were not saved.
func TestImagesSavedInPart(t *testing.T) {
	h := imageCLI(t)
	made := &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}, {Type: agent.PartImage, MIME: "image/png"}}}}
	out, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "a"}, maker: made}, imageIn{Prompt: "x", Path: "a.png"})
	if err != nil || !strings.Contains(out, "Made 1 of 2") || !strings.Contains(out, "(") || !strings.Contains(out, "others were not saved") {
		t.Fatalf("%q %v", out, err)
	}
}
