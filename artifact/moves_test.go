// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// In order, each move finds its place empty, and all end where they go.
func TestInOrder(t *testing.T) {
	for _, moved := range []map[string]string{
		{"a": "b", "b": "c", "c": "d"}, {"a": "b", "b": "a"}, {"a": "b", "b": "c", "c": "a", "x": "y"}, {"a": "a"}, {"d": "c", "c": "b", "b": "a"}, nil,
	} {
		at, want := map[string]string{}, map[string]string{}
		for from, to := range moved {
			at[from], want[to] = from, from
		}
		for _, m := range InOrder(moved) {
			if at[m.To] != "" || at[m.From] == "" {
				t.Fatalf("%v: %v over another, or of none", moved, m)
			}
			at[m.To] = at[m.From]
			delete(at, m.From)
		}
		if !maps.Equal(at, want) {
			t.Fatalf("%v: %v", moved, at)
		}
	}
}

// A swap keeps each its title, its place in a set and what was said of it;
// a bad path moves nothing.
func TestMoveFiles(t *testing.T) {
	l, at := threeFiles(t)
	if _, err := l.MoveFiles(t.Context(), map[string]string{at("a.md"): "x"}); err == nil {
		t.Fatal("a relative path taken")
	}
	if _, err := l.MoveFiles(t.Context(), map[string]string{at("a.md"): at("c.md"), at("b.md"): at("c.md")}); err == nil {
		t.Fatal("duplicate destination accepted")
	}
	ids, err := l.MoveFiles(t.Context(), map[string]string{at("a.md"): at("b.md"), at("b.md"): at("a.md")})
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	list, _ := l.List(t.Context(), "s")
	for _, a := range list {
		if want := map[string]string{at("a.md"): "b.md", at("b.md"): "a.md", at("c.md"): "c.md"}[a.Path]; a.Title != want || a.ID != idOf("s", a.Path) {
			t.Fatalf("%+v", a)
		}
	}
}

// One moved over another is in its stead, in the set too.
func TestMoveFilesOver(t *testing.T) {
	l, at := threeFiles(t)
	if _, err := l.MoveFiles(t.Context(), map[string]string{at("a.md"): at("c.md")}); err != nil {
		t.Fatal(err)
	}
	works, _ := l.Works(t.Context())
	if list, _ := l.List(t.Context(), "s"); len(list) != 2 || len(works.Sets()[0].Paths) != 2 {
		t.Fatalf("%+v %+v", list, works.Sets())
	}
}

// threeFiles are a.md, b.md and c.md of a set, by their paths.
func threeFiles(t *testing.T) (*Local, func(string) string) {
	t.Helper()
	l, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	for _, n := range []string{"a.md", "b.md", "c.md"} {
		if _, err := l.Add(WithScope(t.Context(), "s"), Artifact{Scope: "s", Title: n, Path: at(n), Kind: Markdown, SHA256: strings.Repeat("a", 64), Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Gather(t.Context(), "Insieme", at("a.md"), at("b.md"), at("c.md")); err != nil {
		t.Fatal(err)
	}
	return l, at
}
