// works_test.go: a work's title, by its folder
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A work is titled by its folder: kept, in every chat's; a folder no
// artifact is in has none; the title goes when its last file does.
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
	if err := l.RenameWork(ctx, filepath.Join(dir, "nope"), "x"); err == nil {
		t.Error("a folder of no artifact titled")
	}
	if err := l.RenameWork(ctx, dir, "  "); err == nil {
		t.Error("an empty title")
	}
	if err := l.RenameWork(ctx, dir, " Café des Amis "); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); w[dir] != "Café des Amis" {
		t.Fatalf("%v", w)
	}
	if err := l.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if w, _ := l.Works(ctx); len(w) != 0 {
		t.Fatalf("kept after its last file: %v", w)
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
	if err := l.RenameWork(ctx, from, "Café"); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(top, "Projects", "p", "cafe")
	if err := l.MoveWork(ctx, from, "rel/dir"); err == nil {
		t.Error("moved to a relative folder")
	}
	if err := l.MoveWork(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	assertWorkMovedRows(t, l, to, []string{page.ID, again.ID, pic.ID}, other)
	if w, _ := l.Works(ctx); w[to] != "Café" || w[from] != "" {
		t.Errorf("title not moved: %v", w)
	}
	if err := l.MoveWork(ctx, filepath.Join(top, "none"), to); err == nil {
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
