// works_test.go: a work's title, by its folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A work is titled by its folder: kept, in every chat's; a folder no
// artifact is in has none; the title goes when its last file does and
// its folder with it.
func TestWorkTitles(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, "cafe"), 0o700); err != nil {
		t.Fatal(err)
	}
	a, err := l.Add(ctx, made(t, top, "cafe/index.html", "x", "c1"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(a.Path)
	if err := l.StartWork(ctx, dir, "Café"); err != nil {
		t.Fatal(err)
	}
	if err := l.RenameWork(ctx, FolderID(filepath.Join(dir, "nope")), "x"); err == nil {
		t.Error("a folder of no artifact titled")
	}
	if err := l.RenameWork(ctx, FolderID(dir), "  "); err == nil {
		t.Error("an empty title")
	}
	if err := l.RenameWork(ctx, FolderID(dir), " Café des Amis "); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); w.Folders()[dir] != "Café des Amis" {
		t.Fatalf("%v", w)
	}
	goneWithItsFolder(t, l, a)
}

// goneWithItsFolder removes a's folder and a: its work's title goes.
func goneWithItsFolder(t *testing.T, l *Local, a Artifact) {
	t.Helper()
	ctx := context.Background()
	if err := os.RemoveAll(filepath.Dir(a.Path)); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); len(w.Folders()) != 0 {
		t.Fatalf("kept after its last file: %v", w)
	}
}

// 14/12, Antonio: a work is one an agent started, not any folder. Started,
// it is one before its first file, and stays while its folder is there.
func TestStartWork(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	dir := filepath.Join(t.TempDir(), "sito")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{{dir, " "}, {"sito", "Sito"}} {
		if l.StartWork(ctx, bad[0], bad[1]) == nil {
			t.Errorf("started %q", bad)
		}
	}
	if err := l.StartWork(ctx, dir, " Sito gelateria "); err != nil {
		t.Fatal(err)
	}
	other, err := l.Add(ctx, made(t, t.TempDir(), "x.md", "x", "c1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); w.Folders()[dir] != "Sito gelateria" {
		t.Fatalf("a work started, no file yet: %v", w)
	}
}

// Works the index cannot read are none, the artifacts kept; a folder is
// absolute on the system's own terms (C:\ on Windows).
func TestWorksUnreadable(t *testing.T) {
	dir := t.TempDir()
	key, _ := json.Marshal(dir)
	for _, raw := range []string{`[1]`, `{"rel/dir":"x"}`, `{` + string(key) + `:""}`, `{` + string(key) + `:" x "}`} {
		if w := readWorks(json.RawMessage(raw)); len(w) != 0 {
			t.Errorf("%s: %v", raw, w)
		}
	}
	if w := readWorks(json.RawMessage(`{` + string(key) + `:"Sito"}`)); w[dir] != "Sito" {
		t.Errorf("%v", w)
	}
}

// A work moved keeps its files' rows, every chat's, at their new place,
// a subfolder's too, and its title; another folder's stay where they are
// (13/12, Antonio: a work moved into a project).
func TestWorkMoved(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	top := t.TempDir()
	for _, d := range []string{"cafe/img", "cafeteria"} {
		if err := os.MkdirAll(filepath.Join(top, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	page, _ := l.Add(ctx, made(t, top, "cafe/index.html", "p", "c1"))
	again, _ := l.Add(ctx, made(t, top, "cafe/index.html", "p", "c2"))
	pic, _ := l.Add(ctx, made(t, top, "cafe/img/a.svg", "<svg/>", "c1"))
	other, _ := l.Add(ctx, made(t, top, "cafeteria/x.md", "x", "c1"))
	from := filepath.Dir(page.Path)
	if err := l.StartWork(ctx, from, "Café"); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(top, "Projects", "p", "cafe")
	if _, err := l.MoveWork(ctx, from, "rel/dir"); err == nil {
		t.Error("moved to a relative folder")
	}
	ids, err := l.MoveWork(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	assertWorkMovedRows(t, l, to, []string{page.ID, again.ID, pic.ID}, other)
	assertNewIDs(t, l, ids, []string{page.ID, again.ID, pic.ID})
	if w, _ := l.Works(ctx); w.Folders()[to] != "Café" || w.Folders()[from] != "" {
		t.Errorf("title not moved: %v", w)
	}
	if _, err := l.MoveWork(ctx, filepath.Join(top, "none"), to); err == nil {
		t.Error("moved a folder of no artifact")
	}
}

func assertWorkMovedRows(t *testing.T, l *Local, to string, oldIDs []string, other Artifact) {
	t.Helper()
	ctx := context.Background()
	list, _ := l.List(ctx, "")
	got := map[string]string{}
	for _, a := range list {
		got[a.Scope+" "+a.Path] = a.ID
	}
	for _, x := range []struct{ scope, path string }{
		{"c1", filepath.Join(to, "index.html")},
		{"c2", filepath.Join(to, "index.html")},
		{"c1", filepath.Join(to, "img", "a.svg")},
		{"c1", other.Path},
	} {
		if got[x.scope+" "+x.path] == "" {
			t.Errorf("%s %s not listed: %v", x.scope, x.path, got)
		}
	}
	if a, err := l.Get(ctx, other.ID); err != nil || a.Path != other.Path {
		t.Errorf("another folder's moved: %v %v", a, err)
	}
	for _, id := range oldIDs {
		if _, err := l.Get(ctx, id); err == nil {
			t.Errorf("%s kept its ID at a new place", id)
		}
	}
}

// assertNewIDs: MoveWork says, for each file moved, its ID before and the
// one it has now (16/12: the gallery's items follow them), nothing else.
func assertNewIDs(t *testing.T, l *Local, ids map[string]string, old []string) {
	t.Helper()
	if len(ids) != len(old) {
		t.Fatalf("ids %v, want those of %v", ids, old)
	}
	for _, id := range old {
		if _, err := l.Get(context.Background(), ids[id]); err != nil || ids[id] == id {
			t.Errorf("%s: now %q: %v", id, ids[id], err)
		}
	}
}

// A work moved keeps the places its files had, the latest last: its
// chat's history names them by those (13/12, Antonio: the cards went
// from the chat); added again at the new place, they stay.
func TestMovedKeepsItsPlaces(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, "cafe"), 0o700); err != nil {
		t.Fatal(err)
	}
	page, _ := l.Add(ctx, made(t, top, "cafe/index.html", "p", "c1"))
	mid, last := filepath.Join(top, "a"), filepath.Join(top, "b")
	for _, m := range [][2]string{{filepath.Dir(page.Path), mid}, {mid, last}} {
		if _, err := l.MoveWork(ctx, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := l.List(ctx, "c1")
	want := []string{page.Path, filepath.Join(mid, "index.html")}
	if len(list) != 1 || !slices.Equal(list[0].Before, want) {
		t.Fatalf("%+v", list)
	}
	again, err := l.Add(ctx, Artifact{Path: list[0].Path, Kind: page.Kind, Scope: "c1", Size: 1, SHA256: page.SHA256})
	if err != nil || !slices.Equal(again.Before, want) {
		t.Fatalf("added again: %v %v", again.Before, err)
	}
}

// The places kept are a few, the oldest dropped first.
func TestPlacesKeptAreAFew(t *testing.T) {
	full := make([]string, maxBefore)
	for i := range full {
		full[i] = fmt.Sprint("/w/", i)
	}
	got := keptBefore(full, "x")
	if len(got) != maxBefore || got[0] != "/w/1" || got[maxBefore-1] != "x" {
		t.Errorf("bounded, the oldest out: %v", got)
	}
}

// audit 14/12: an artifact added again keeps the call that made it, where
// its chat shows it.
func TestAddedAgainKeepsItsCall(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	top := t.TempDir()
	first := made(t, top, "index.html", "x", "c1")
	first.Call = "call-a"
	if _, err := l.Add(ctx, first); err != nil {
		t.Fatal(err)
	}
	again := first
	again.Call = "call-b"
	a, err := l.Add(ctx, again)
	if err != nil || a.Call != "call-a" {
		t.Fatalf("%q %v", a.Call, err)
	}
}

// audit 14/12, 16/12: a file in a folder of a work is the work's, at any
// depth; a folder beside it of a like name is not.
func TestWorkOf(t *testing.T) {
	works := NewWorks(map[string]string{filepath.FromSlash("/w/sito"): "Sito"}, nil, nil)
	for path, want := range map[string]string{
		"/w/sito/index.html":            "/w/sito",
		"/w/sito/img/logo.svg":          "/w/sito",
		"/w/sito/assets/css/normal.css": "/w/sito",
		"/w/altro/index.html":           "",
		"/w/sito-2/index.html":          "",
		"/w/index.html":                 "",
	} {
		if got, _ := works.Of(filepath.FromSlash(path)); got.Dir != filepath.FromSlash(want) {
			t.Errorf("Of(%s) = %q", path, got.Dir)
		}
	}
}

// 16/12: a work whose files are all in folders of it (css/, js/) is one:
// renamed, and kept while they are.
func TestAWorkOfFoldersOnly(t *testing.T) {
	ctx := context.Background()
	l := newStore(t)
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(top, "sito")
	if err := os.MkdirAll(filepath.Join(dir, "css"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := l.StartWork(ctx, dir, "Sito"); err != nil {
		t.Fatal(err)
	}
	a, err := l.Add(ctx, made(t, top, "sito/css/style.css", "x", "c1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.RenameWork(ctx, FolderID(dir), "Sito nuovo"); err != nil {
		t.Fatalf("renamed: %v", err)
	}
	keptWhileListed(t, l, a, dir)
}

// keptWhileListed: the work in dir, its folder gone, keeps its title
// while a, a file in a folder of it, is listed; a removed, it goes.
func keptWhileListed(t *testing.T, l *Local, a Artifact, dir string) {
	t.Helper()
	ctx := context.Background()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := l.RenameWork(ctx, FolderID(dir), "Sito"); err != nil {
		t.Fatalf("kept while its file is listed: %v", err)
	}
	if w, _ := l.Works(ctx); w.Folders()[dir] != "Sito" {
		t.Fatalf("%v", w)
	}
	if err := l.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); len(w.Folders()) != 0 {
		t.Fatalf("kept after its last file: %v", w)
	}
}

// A work is known by the scope it was begun in, until it is gone.
func TestBegunIn(t *testing.T) {
	dir, top := t.TempDir(), t.TempDir()
	a, b := filepath.Join(top, "a"), filepath.Join(top, "b")
	l := begun(t, dir, map[string]string{a: "c-1", b: "c-2"})
	in := func(scope string) []string {
		again, err := NewLocal(dir) // read from the disk
		if err != nil {
			t.Fatal(err)
		}
		works, err := again.Works(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return works.BegunIn(scope)
	}
	if got := in("c-1"); !slices.Equal(got, []string{a}) || in("") != nil {
		t.Errorf("%v", got)
	}
	if err := l.ForgetWork(t.Context(), FolderID(a)); err != nil {
		t.Fatal(err)
	}
	if in("c-1") != nil || len(in("c-2")) != 1 {
		t.Error("a work gone is still begun")
	}
}

// begun is a store in dir with a work begun in each folder's scope.
func begun(t *testing.T, dir string, scopes map[string]string) *Local {
	t.Helper()
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	for at, scope := range scopes {
		if err := l.StartWork(WithScope(t.Context(), scope), at, "Conti"); err != nil {
			t.Fatal(err)
		}
	}
	return l
}
