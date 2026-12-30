// works_test.go: a work, the folder an agent writes its files in, one artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// 13/12, Antonio: a page and its style were three artifacts. A folder's
// texts are one row, its home page (else the one made first), changed
// when any of them was; a media stays its own row.
func TestOnePerWork(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 12, 13, 10, m, 0, 0, time.UTC) }
	w := &Work{ID: "d-site", Dir: "/w/site", Title: "Sito", Files: 3, Main: "/w/site/index.html"}
	row := func(id, path string, work *Work, made, changed int) Artifact {
		return Artifact{Artifact: artifact.Artifact{ID: id, Path: path, Created: at(made), Updated: at(changed)}, Work: work}
	}
	posts := &Work{ID: "d-posts", Dir: "/w/posts", Title: "Post", Files: 2}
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

// site starts a work, Café, in a folder (in the working folder at under,
// else out of it) and adds three texts and a picture there, of chat1.
func (s *artifactServer) site(under string) []artifact.Artifact {
	s.t.Helper()
	files := s.loose(under)
	if err := s.arts.StartWork(context.Background(), filepath.Dir(files[0].Path), "Café"); err != nil {
		s.t.Fatal(err)
	}
	return files
}

// renamedWork renames the work of files from the file at, by the app:
// its folder renamed with it (Antonio 18/12), its files' rows each a new
// ID; files as they are listed now.
func (s *artifactServer) renamedWork(files []artifact.Artifact, at int, title string) []artifact.Artifact {
	s.t.Helper()
	from := filepath.Dir(files[0].Path)
	code, body := s.do("PATCH", "/v1/artifacts/"+files[at].ID, `{"title":"`+title+`"}`)
	var got Artifact
	if code != http.StatusOK || json.Unmarshal([]byte(body), &got) != nil || got.Work == nil {
		s.t.Fatalf("rename: %d %s", code, body)
	}
	if got.Work.Title != title || filepath.Base(got.Work.Dir) != title || !strings.Contains(body, `"title":"`+title+`","files":3`) {
		s.t.Fatalf("renamed: %+v", got.Work)
	}
	out := make([]artifact.Artifact, len(files))
	for i, f := range files {
		rel, _ := filepath.Rel(from, f.Path)
		out[i] = s.rowAt(f.Scope, filepath.Join(got.Work.Dir, rel))
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		s.t.Fatalf("its old folder: %v", err)
	}
	return out
}

// rowAt is chat's row of the file at path.
func (s *artifactServer) rowAt(chat, path string) artifact.Artifact {
	s.t.Helper()
	all, _ := s.arts.List(context.Background(), chat)
	at := slices.IndexFunc(all, func(a artifact.Artifact) bool { return a.Path == path })
	if at < 0 {
		s.t.Fatalf("%s is not listed in %s", path, chat)
	}
	return all[at]
}

// loose adds site's files in a folder no work was started in.
func (s *artifactServer) loose(under string) []artifact.Artifact {
	return s.files(under, "index.html", "style.css", "script.js")
}

// files adds a page, a style, a script (by their names: in folders of
// their own too) and a picture in a folder no work was started in.
func (s *artifactServer) files(under, page, style, script string) []artifact.Artifact {
	s.t.Helper()
	dir := filepath.Join(s.dir, under)
	if under == "" {
		dir = filepath.Join(pathsec.Real(s.t.TempDir()), "Downloads") // as a file kept is
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.t.Fatal(err)
	}
	var out []artifact.Artifact
	for _, f := range []struct{ name, kind, title string }{
		{page, artifact.HTML, "Café"}, {style, artifact.Code, "Stile"},
		{script, artifact.Code, "Script"}, {"foto.png", artifact.Image, "Foto"},
	} {
		p := filepath.Join(dir, filepath.FromSlash(f.name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			s.t.Fatal(err)
		}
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
// file (a page's style renamed would break it), its folder with it
// (18/12); deleted, its texts go, every one, the picture stays the
// gallery's.
func TestWorkRenamedAndDeleted(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.site("cafe")
	if got := s.listedArtifacts(""); got != "1 Café:web" {
		t.Fatalf("one row: %s", got)
	}
	files = s.renamedWork(files, 1, "Café des Amis")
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

// Audit 13/12: files in a folder no work was started in are each alone,
// never renamed or deleted with their neighbours: elsewhere (Downloads, a
// repository), in the working folder itself, in a project's own folder,
// in a folder of a project's (14/12, Antonio: its reports), even one of
// the working folder.
func TestNoWorkOutOfItsFolder(t *testing.T) {
	for _, under := range []string{"", "Projects", "Projects/Dolce Forno", "Projects/Dolce Forno/report", "cafe"} {
		s := artifactAPI(t, true)
		files := s.loose(under)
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

// boilerplate starts a work, Café, in the working folder at under, its
// style and script in folders of their own (css/, js/), of chat1.
func (s *artifactServer) boilerplate(under string) []artifact.Artifact {
	s.t.Helper()
	files := s.files(under, "index.html", "css/style.css", "js/main.js")
	if err := s.arts.StartWork(context.Background(), filepath.Dir(files[0].Path), "Café"); err != nil {
		s.t.Fatal(err)
	}
	return files
}

// 16/12, Antonio: an HTML5 boilerplate (css/normalize.css, css/style.css,
// js/main.js) was four artifacts. A file in a folder of a work is the
// work's: one row, its folder said; renamed and deleted from any file,
// even one in a folder of it.
func TestAWorkOfFolders(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.boilerplate("cafe")
	if got := s.listedArtifacts(""); got != "1 Café:web" {
		t.Fatalf("one row: %s", got)
	}
	var css Artifact
	s.json("GET", "/v1/artifacts/"+files[1].ID, http.StatusOK, &css)
	if css.Work == nil || css.Work.Dir != filepath.Dir(files[0].Path) || css.Work.Files != 3 {
		t.Fatalf("the style is the work's: %+v", css.Work)
	}
	files = s.renamedWork(files, 1, "Café des Amis") // from its style
	s.json("DELETE", "/v1/artifacts/"+files[2].ID, http.StatusNoContent, nil)
	for i, a := range files {
		_, err := os.Stat(a.Path)
		if gone := os.IsNotExist(err); gone != (i < 3) {
			t.Errorf("%s: gone %v", a.Path, gone)
		}
	}
}

// T2: a .style.json at index 0 whose work has no other file in list must
// not slip through onePerWork via the map's zero value (0 == i).
func TestOnePerWorkDropsLoneStyleAtIndexZero(t *testing.T) {
	style := Artifact{
		Artifact: artifact.Artifact{ID: "st", Path: "/w/doc.style.json"},
		Work:     &Work{ID: "w1", Title: "Doc", Files: 1},
	}
	if got := onePerWork([]Artifact{style}); len(got) != 0 {
		t.Fatalf("expected empty, got %+v", got)
	}
}
