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
