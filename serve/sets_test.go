// sets_test.go: a work of files kept together, as the app sees it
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
	"reflect"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// set keeps the page and the script of files (a folder no work was
// started in) as one work, Insieme.
func (s *artifactServer) set(files []artifact.Artifact) artifact.Work {
	s.t.Helper()
	w, err := s.arts.Gather(context.Background(), "Insieme", files[0].Path, files[2].Path)
	if err != nil {
		s.t.Fatal(err)
	}
	return w
}

// 18/12, Antonio: a set is one work for the app: one row, its title;
// each file says its ID and no folder (the app tells a work's files by
// its ID); it moves into no project.
func TestASetIsOneWork(t *testing.T) {
	s, _ := projectsAPI(t)
	files := s.loose("cafe")
	w := s.set(files)
	if got := s.listedArtifacts("sort=name"); got != "2 Insieme:web,Stile:code" {
		t.Fatalf("one row for the set: %s", got)
	}
	code, body := s.do("GET", "/v1/artifacts/"+files[2].ID, "")
	if code != http.StatusOK || strings.Contains(body, `"dir"`) || strings.Contains(body, `"moves"`) {
		t.Fatalf("%d %s", code, body)
	}
	var script Artifact
	if err := json.Unmarshal([]byte(body), &script); err != nil {
		t.Fatal(err)
	}
	// its order its files' (T3: a set's is kept in it)
	want := Work{ID: w.ID, Title: "Insieme", Files: 2, Main: files[0].Path, Order: []string{files[0].Path, files[2].Path}}
	if script.Work == nil || !reflect.DeepEqual(*script.Work, want) || script.Named() != "Insieme" {
		t.Fatalf("%+v", script.Work)
	}
}

// Renamed from any file, the set's title changes, the file keeps its own.
func TestASetRenamed(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.loose("cafe")
	w := s.set(files)
	if code, body := s.do("PATCH", "/v1/artifacts/"+files[2].ID, `{"title":"CV e lettera"}`); code != http.StatusOK || !strings.Contains(body, `"id":"`+w.ID+`","title":"CV e lettera","files":2`) {
		t.Fatalf("rename: %d %s", code, body)
	}
	var page Artifact
	s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &page)
	if page.Title != "Café" || page.Named() != "CV e lettera" {
		t.Fatalf("the file keeps its own: %+v", page)
	}
}

// #18: a set's file moves into no project, and stays where it is.
func TestASetMovesNowhere(t *testing.T) {
	s, _ := projectsAPI(t)
	files := s.loose("cafe")
	s.set(files)
	if code, _ := s.do("POST", "/v1/artifacts/"+files[0].ID+"/move", `{"project":"natale"}`); code != http.StatusConflict {
		t.Fatalf("moved: %d", code)
	}
	if _, err := os.Stat(files[0].Path); err != nil {
		t.Fatalf("not where it was: %v", err)
	}
	own, err := s.srv.ownWorks(context.Background(), "chat1")
	if err != nil || len(own) != 0 {
		t.Fatalf("a set moved with its chat: %v %v", own, err)
	}
}

// #17: a page of a set reads its own folder's files alone, never a
// folder above its files (it would read the home): a style the page
// names in another folder of the set is not put in it.
func TestASetsPageReadsItsOwnFolder(t *testing.T) {
	s := artifactAPI(t, true)
	top := filepath.Join(s.dir, "lavoro")
	for name, text := range map[string]string{
		"a/index.html": `<link rel="stylesheet" href="../b/style.css"><link rel="stylesheet" href="mine.css"><h1>Hi</h1>`,
		"b/style.css":  "body{color:red}",
		"a/mine.css":   "h1{color:blue}",
	} {
		p := filepath.Join(top, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	add := func(name, kind string) artifact.Artifact {
		a, err := s.arts.Add(context.Background(), artifact.Artifact{Path: filepath.Join(top, filepath.FromSlash(name)), Kind: kind, Scope: "chat1", SHA256: strings.Repeat("a", 64)})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	page, style := add("a/index.html", artifact.HTML), add("b/style.css", artifact.Code)
	if _, err := s.arts.Gather(context.Background(), "Sito", page.Path, style.Path); err != nil {
		t.Fatal(err)
	}
	got := body(s.raw("GET", "/v1/artifacts/"+page.ID+"/content?view", "Authorization", "Bearer "+token))
	if strings.Contains(got, "color:red") {
		t.Fatalf("read a file above the page's folder: %s", got)
	}
	if !strings.Contains(got, "color:blue") {
		t.Fatalf("its own folder's file not read: %s", got)
	}
}

// F1 (until F2 deletes a tab's file alone): a set deleted from a file
// is its files, each, never a neighbour of their folder.
func TestASetDeleted(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.loose("cafe")
	s.set(files)
	s.json("DELETE", "/v1/artifacts/"+files[0].ID, http.StatusNoContent, nil)
	for i, a := range files {
		_, err := os.Stat(a.Path)
		if gone := os.IsNotExist(err); gone != (i == 0 || i == 2) {
			t.Errorf("%s: gone %v", a.Path, gone)
		}
	}
	if all, _ := s.arts.Works(context.Background()); len(all.Sets()) != 0 {
		t.Errorf("the set kept: %+v", all.Sets())
	}
}

// Two sets, no folder either: two works, never one by their folder ("").
func TestTwoSetsAreTwoWorks(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.loose("cafe")
	if _, err := s.arts.Gather(context.Background(), "Uno", files[0].Path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.arts.Gather(context.Background(), "Due", files[1].Path, files[2].Path); err != nil {
		t.Fatal(err)
	}
	if got := s.listedArtifacts("sort=name"); got != "2 Due:code,Uno:web" {
		t.Fatalf("%s", got)
	}
	var one Artifact
	s.json("GET", "/v1/artifacts/"+files[0].ID, http.StatusOK, &one)
	if one.Work == nil || one.Work.Files != 1 {
		t.Fatalf("%+v", one.Work)
	}
}

// Audit 18/12: a folder's work deleted is forgotten, its folder still
// there (a set's file in it stays the set's): a file written there later
// is no deleted work's.
func TestAFolderWorkDeletedIsForgotten(t *testing.T) {
	s := artifactAPI(t, true)
	files := s.loose("cafe")
	ctx := context.Background()
	if _, err := s.arts.Gather(ctx, "Insieme", files[2].Path); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(files[0].Path)
	if err := s.arts.StartWork(ctx, dir, "Sito"); err != nil {
		t.Fatal(err)
	}
	s.json("DELETE", "/v1/artifacts/"+files[0].ID, http.StatusNoContent, nil)
	all, _ := s.arts.Works(ctx)
	if len(all.Folders()) != 0 {
		t.Fatalf("the deleted work kept: %v", all.Folders())
	}
	if len(all.Sets()) != 1 || all.Sets()[0].Paths[0] != files[2].Path {
		t.Fatalf("the set's file went with it: %+v", all.Sets())
	}
	if _, err := os.Stat(files[2].Path); err != nil {
		t.Fatalf("the set's file deleted: %v", err)
	}
}
