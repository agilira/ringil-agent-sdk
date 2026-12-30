// artifacts_dedup_test.go: one file, one row
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// sameFile adds dir's name as an artifact of each scope, a little apart.
func (s *artifactServer) sameFile(name, title string, scopes ...string) []artifact.Artifact {
	s.t.Helper()
	var out []artifact.Artifact
	for _, scope := range scopes {
		a := fileArtifact(s.t, s.dir, name, artifact.Markdown, title)
		a.Scope = scope
		got, err := s.arts.Add(context.Background(), a)
		if err != nil {
			s.t.Fatal(err)
		}
		out = append(out, got)
		time.Sleep(5 * time.Millisecond)
	}
	return out
}

// The same file anchored by two chats is one row of the list, the one
// met last (12/12, Antonio: the same thing never twice in a list).
func TestArtifactsOneRowPerFile(t *testing.T) {
	s := artifactAPI(t, false)
	both := s.sameFile("brief.md", "Brief", "chat1", "chat2")
	s.sameFile("other.md", "Altro", "chat1")
	if got := s.listedArtifacts("sort=name"); got != "2 Altro:document,Brief:document" {
		t.Fatalf("%s", got)
	}
	if got := s.list("/v1/artifacts?sort=name").Artifacts[1]; got.ID != both[1].ID {
		t.Errorf("shown %s, want the last met %s", got.Scope, both[1].Scope)
	}
}

// Renamed or deleted from one chat, the file is renamed or gone in
// every chat that anchors it: never a row left with its old name (nor
// its old place: a title is its file's name, Antonio 18/12).
func TestArtifactsSameFileRenamedAndDeleted(t *testing.T) {
	s := artifactAPI(t, false)
	both := s.sameFile("brief.md", "Brief", "chat1", "chat2")
	if code, _ := s.do("PATCH", "/v1/artifacts/"+both[0].ID, `{"title":"Brief Natale"}`); code != http.StatusOK {
		t.Fatalf("rename: %d", code)
	}
	all, _ := s.arts.List(context.Background(), "")
	if len(all) != 2 {
		t.Fatalf("%+v", all)
	}
	for _, a := range all {
		if a.Title != "Brief Natale" || filepath.Base(a.Path) != "Brief Natale.md" {
			t.Errorf("%s: %q %s", a.Scope, a.Title, a.Path)
		}
	}
	if code, _ := s.do("DELETE", "/v1/artifacts/"+all[1].ID, ""); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := s.do("GET", "/v1/artifacts/"+all[0].ID, ""); code != http.StatusNotFound {
		t.Errorf("the other chat's: %d", code)
	}
}

// The row is the file as it is now: written last by one chat, opened
// in another, it is the one written last, opened then (audit 12/12).
func TestArtifactsRowIsTheFileNow(t *testing.T) {
	s := artifactAPI(t, false)
	first := s.sameFile("brief.md", "Brief", "chat1")[0]
	if err := os.WriteFile(filepath.Join(s.dir, "brief.md"), []byte("version two, longer"), 0o600); err != nil {
		t.Fatal(err)
	}
	last := s.sameFile("brief.md", "Brief", "chat2")[0]
	if code, _ := s.do("POST", "/v1/artifacts/"+first.ID+"/viewed", ""); code != http.StatusNoContent {
		t.Fatalf("viewed: %d", code)
	}
	got := s.list("/v1/artifacts?sort=opened").Artifacts
	if len(got) != 1 || got[0].ID != last.ID || got[0].State != artifact.Present || got[0].Opened.IsZero() || !got[0].Created.Equal(first.Created) {
		t.Fatalf("%+v", got)
	}
}

// 30/12 (Antonio): a file deleted outside the app left its card in the
// library, with nothing in it. It is not listed, nor counted, till it is
// back; its chat still says it.
func TestArtifactsGoneNotListed(t *testing.T) {
	s := artifactAPI(t, false)
	gone := s.sameFile("gone.md", "Sparito", "chat1")[0]
	s.sameFile("other.md", "Altro", "chat1")
	away := gone.Path + ".away"
	if err := os.Rename(gone.Path, away); err != nil {
		t.Fatal(err)
	}
	if got := s.listedArtifacts("sort=name"); got != "1 Altro:document" {
		t.Fatalf("listed %s", got)
	}
	var one Artifact
	if s.json("GET", "/v1/artifacts/"+gone.ID, http.StatusOK, &one); one.State != artifact.Missing {
		t.Fatalf("itself: %s", one.State)
	}
	if err := os.Rename(away, gone.Path); err != nil {
		t.Fatal(err)
	}
	if got := s.listedArtifacts("sort=name"); got != "2 Altro:document,Sparito:document" {
		t.Fatalf("back: %s", got)
	}
}

// A work whose main file is gone is shown by one it still has.
func TestArtifactsWorkWithoutItsMain(t *testing.T) {
	s := artifactAPI(t, false)
	files := s.site("")
	before := s.list("/v1/artifacts").Artifacts
	head := before[slices.IndexFunc(before, func(a Artifact) bool { return a.Work != nil })]
	if err := os.Remove(head.Path); err != nil {
		t.Fatal(err)
	}
	after := s.list("/v1/artifacts").Artifacts
	i := slices.IndexFunc(after, func(a Artifact) bool { return a.Work != nil && a.Work.ID == head.Work.ID })
	if i < 0 || after[i].Path == head.Path || after[i].State == artifact.Missing {
		t.Fatalf("of %d files: %+v", len(files), after)
	}
}

func TestCardsOfDoesNotMutateInputAndDeduplicatesIsThere(t *testing.T) {
	dir := pathsec.Real(t.TempDir())
	exists := filepath.Join(dir, "keep.md")
	if err := os.WriteFile(exists, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "gone.md")
	input := []Artifact{
		{Artifact: artifact.Artifact{ID: "1", Path: exists, Kind: "markdown", Updated: time.Unix(1, 0)}},
		{Artifact: artifact.Artifact{ID: "2", Path: missing, Kind: "markdown", Updated: time.Unix(2, 0)}},
		{Artifact: artifact.Artifact{ID: "3", Path: exists, Kind: "markdown", Updated: time.Unix(3, 0)}},
	}
	orig := slices.Clone(input)
	got := cardsOf(input)
	if !slices.EqualFunc(input, orig, func(a, b Artifact) bool { return a.ID == b.ID && a.Path == b.Path }) {
		t.Fatalf("cardsOf mutated input: got %+v, want %+v", input, orig)
	}
	if len(got) != 1 || got[0].Path != exists || got[0].ID != "3" {
		t.Fatalf("cardsOf = %+v, want single card for %s (id 3)", got, exists)
	}
}
