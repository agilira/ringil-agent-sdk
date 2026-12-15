// conversations_made_test.go: a chat's list line tells what it made
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// TestConversationsMade: a chat with a page made has_work, one with a
// picture made has_media, one with neither none (16/12: the sidebar's
// icon at rest).
func TestConversationsMade(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	arts, err := artifact.NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("a"), fake.Reply("b"), fake.Reply("c"))})}, Store: store, Artifacts: arts})
	a.ran("page", "hi")
	a.ran("pic", "hi")
	a.ran("none", "hi")
	dir := t.TempDir()
	add := func(scope, name, kind, mt string) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := arts.Add(context.Background(), artifact.Artifact{Path: p, Title: name, Kind: kind, MediaType: mt, Scope: scope, Size: int64(len(name)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}); err != nil {
			t.Fatal(err)
		}
	}
	add("page", "index.html", artifact.HTML, "text/html")
	add("pic", "sun.png", artifact.Image, "image/png")
	want := map[string][2]bool{"page": {true, false}, "pic": {false, true}, "none": {false, false}}
	for _, c := range a.conversations() {
		if w := want[c.ID]; c.HasWork != w[0] || c.HasMedia != w[1] {
			t.Errorf("%s: work %v media %v, want %v", c.ID, c.HasWork, c.HasMedia, w)
		}
	}
}
