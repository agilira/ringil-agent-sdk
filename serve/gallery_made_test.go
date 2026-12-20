// gallery_made_test.go: every media a chat makes is in the gallery
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// madeAPI is a server whose agent adds the files named as artifacts of
// its chat, written in dir first.
func madeAPI(t *testing.T, files map[string][]byte) (*api, *artifact.Local, *gallery.Local, string) {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	arts, err := artifact.NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	gal, err := gallery.NewLocal(filepath.Join(t.TempDir(), "gallery"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	var calls []agent.ToolCall
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		in, _ := json.Marshal(map[string]string{"path": name, "title": name})
		calls = append(calls, agent.ToolCall{ID: name, Name: "add_artifact", Input: in})
	}
	reads := func(_ context.Context, p string) (artifact.Made, error) {
		at := filepath.Join(dir, filepath.Base(p))
		data, err := os.ReadFile(at)
		return artifact.Made{Data: data, MediaType: mime.TypeByExtension(filepath.Ext(at)), Path: at}, err
	}
	tools, err := agent.NewRegistry(artifact.Tools(arts, artifact.Access{Files: reads})...)
	if err != nil {
		t.Fatal(err)
	}
	model := fake.New(fake.Step{Calls: calls}, fake.Reply("made them"))
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model, Tools: tools})},
		Store: store, Artifacts: arts, Gallery: gal, Workdir: dir})
	return a, arts, gal, dir
}

// A picture the agent made is in the gallery as soon as it is made, not
// bookmarked; a page and a drawing in SVG (a work's) are not (15/12,
// Antonio: people look for what they made in the gallery).
func TestGalleryKeepsWhatIsMade(t *testing.T) {
	a, _, gal, _ := madeAPI(t, map[string][]byte{
		"sun.png": pngBytes(t, 4, 3), "page.html": []byte("<h1>Hi</h1>"), "logo.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`),
	})
	a.ran("chat1", "make them")
	// kept beside the run, not in its way: there soon after
	var items []gallery.Item
	eventually.True(t, "the image in the gallery", func() bool {
		items, _ = gal.List(context.Background())
		return len(items) > 0
	})
	if len(items) != 1 {
		t.Fatalf("%v", items)
	}
	if it := items[0]; it.Name != "sun.png" || it.Scope != "chat1" || it.Width != 4 || !it.Saved.IsZero() {
		t.Errorf("%+v", it)
	}
}

// KeepMade puts in the gallery the media made before it kept them all,
// once: run again, nothing is added.
func TestKeepMadeBefore(t *testing.T) {
	_, arts, gal, dir := madeAPI(t, nil)
	data := pngBytes(t, 2, 2)
	p := filepath.Join(dir, "old.png")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := New(Config{Token: token, Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Artifacts: arts, Gallery: gal})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := arts.Add(ctx, artifact.Artifact{Path: p, Title: "old", Kind: artifact.Image, MediaType: "image/png", Scope: "c-old",
		Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := srv.KeepMade(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if items, _ := gal.List(ctx); len(items) != 1 || items[0].Scope != "c-old" {
		t.Errorf("%+v", items)
	}
}
