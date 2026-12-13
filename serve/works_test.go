// works_test.go: a work, the folder an agent writes its files in, one artifact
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
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// 13/12, Antonio: a page and its style were three artifacts. A folder's
// texts are one row, its home page (else the one made first), changed
// when any of them was; a media stays its own row.
func TestOnePerWork(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 12, 13, 10, m, 0, 0, time.UTC) }
	w := &Work{Title: "Sito", Files: 3}
	row := func(id, path string, work *Work, made, changed int) Artifact {
		return Artifact{Artifact: artifact.Artifact{ID: id, Path: path, Created: at(made), Updated: at(changed)}, Work: work}
	}
	posts := &Work{Title: "Post", Files: 2}
	list := []Artifact{
		row("css", "/w/site/style.css", w, 1, 9),
		row("about", "/w/site/about.html", w, 0, 5),
		row("home", "/w/site/index.html", w, 2, 3),
		row("pic", "/w/site/pic.png", nil, 0, 2),
		row("p2", "/w/posts/2.txt", posts, 4, 1),
		row("p1", "/w/posts/1.txt", posts, 3, 0),
	}
	got := onePerWork(list)
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	if !slices.Equal(ids, []string{"home", "pic", "p1"}) {
		t.Fatalf("rows %v", ids)
	}
	if !got[0].Updated.Equal(at(9)) || got[0].Named() != "Sito" {
		t.Fatalf("the work changed when its style did, named as the work: %+v", got[0])
	}
}

// A work's title, none given: its home page's, its only file's, else its
// folder's name as words.
func TestWorkTitle(t *testing.T) {
	page := artifact.Artifact{Path: "/w/site/index.html", Title: "Café des Amis"}
	css := artifact.Artifact{Path: "/w/site/style.css", Title: "Stile"}
	post := artifact.Artifact{Path: "/w/post-social-natale/1.txt", Title: "Primo post"}
	two := artifact.Artifact{Path: "/w/post-social-natale/2.txt", Title: "Secondo"}
	for _, c := range []struct {
		dir   string
		files []artifact.Artifact
		want  string
	}{
		{"/w/site", []artifact.Artifact{css, page}, "Café des Amis"},
		{"/w/post-social-natale", []artifact.Artifact{post}, "Primo post"},
		{"/w/post-social-natale", []artifact.Artifact{post, two}, "Post social natale"},
		{"/w/über_uns", []artifact.Artifact{post, two}, "Über uns"},
	} {
		if got := workTitle(c.dir, c.files); got != c.want {
			t.Errorf("%s: %q, want %q", c.dir, got, c.want)
		}
	}
	if textual(artifact.Artifact{Kind: artifact.Image, Path: "/w/a.png"}) || !textual(artifact.Artifact{Kind: artifact.SVG, Path: "/w/a.svg"}) {
		t.Fatal("a picture is made, an SVG written")
	}
}

// site adds three texts and a picture in a folder (in the working folder
// at under, else out of it), of chat1.
func (s *artifactServer) site(under string) []artifact.Artifact {
	s.t.Helper()
	dir := filepath.Join(s.dir, under)
	if under == "" {
		dir = filepath.Join(s.t.TempDir(), "Downloads")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.t.Fatal(err)
	}
	var out []artifact.Artifact
	for _, f := range []struct{ name, kind, title string }{
		{"index.html", artifact.HTML, "Café"}, {"style.css", artifact.Code, "Stile"},
		{"script.js", artifact.Code, "Script"}, {"foto.png", artifact.Image, "Foto"},
	} {
		p := filepath.Join(dir, f.name)
		if err := os.WriteFile(p, []byte(f.name), 0o600); err != nil {
			s.t.Fatal(err)
		}
		a, err := s.arts.Add(context.Background(), artifact.Artifact{Path: p, Kind: f.kind, Title: f.title, Scope: "chat1", Size: int64(len(f.name)), SHA256: strings.Repeat("a", 64)})
		if err != nil {
			s.t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// 13/12, Antonio: the work is renamed, from any file of it, never the
// file (a page's style renamed would break it); deleted, its texts go,
// every one, the picture stays the gallery's.
func TestWorkRenamedAndDeleted(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.site("cafe")
	if got := s.listedArtifacts(""); got != "1 Café:web" {
		t.Fatalf("one row: %s", got)
	}
	if code, body := s.do("PATCH", "/v1/artifacts/"+files[1].ID, `{"title":"Café des Amis"}`); code != http.StatusOK || !strings.Contains(body, `"work":{"title":"Café des Amis","files":3}`) {
		t.Fatalf("rename: %d %s", code, body)
	}
	var css Artifact
	s.json("GET", "/v1/artifacts/"+files[1].ID, http.StatusOK, &css)
	if css.Title != "Stile" || css.Named() != "Café des Amis" {
		t.Fatalf("the file keeps its own: %+v", css)
	}
	s.json("DELETE", "/v1/artifacts/"+files[0].ID, http.StatusNoContent, nil)
	for i, a := range files {
		_, err := os.Stat(a.Path)
		if gone := os.IsNotExist(err); gone != (i < 3) {
			t.Errorf("%s: gone %v", a.Path, gone)
		}
	}
	if code, _ := s.do("GET", "/v1/artifacts/"+files[3].ID, ""); code != http.StatusOK {
		t.Errorf("the picture: %d", code)
	}
}

// Audit 13/12: a work is a folder of the working folder; files elsewhere
// (Downloads, a repository), in the working folder itself, in Projects or
// in a project's own folder are each alone: never renamed or deleted
// with their neighbours.
func TestNoWorkOutOfItsFolder(t *testing.T) {
	for _, under := range []string{"", "Projects", "Projects/Dolce Forno"} {
		s := artifactAPI(t, true)
		files := s.site(under)
		if got := s.listedArtifacts("sort=name"); got != "3 Café:web,Script:code,Stile:code" {
			t.Fatalf("%q: each alone: %s", under, got)
		}
		s.json("DELETE", "/v1/artifacts/"+files[0].ID, http.StatusNoContent, nil)
		if _, err := os.Stat(files[1].Path); err != nil {
			t.Errorf("%q: a neighbour went with it", under)
		}
	}
	s := artifactAPI(t, true)
	s.site("Projects/Dolce Forno/landing")
	if got := s.listedArtifacts(""); got != "1 Café:web" {
		t.Fatalf("a project's work is one: %s", got)
	}
}
