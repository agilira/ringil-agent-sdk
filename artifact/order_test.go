// order_test.go: a work's tabs in the order a person drags them (T3)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/agilira/go-errors"
)

// orderOf is the order the work of path has, as Works says it.
func orderOf(t *testing.T, l *Local, path string) []string {
	t.Helper()
	works, err := l.Works(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	w, ok := works.Of(path)
	if !ok {
		t.Fatalf("no work of %s", path)
	}
	return works.Order(w)
}

// folderBook is a folder work Libro of three documents.
func folderBook(t *testing.T) (*Local, string, []Artifact) {
	t.Helper()
	l, top, a := setUp(t, "libro/uno.md", "libro/due.md", "libro/tre.md")
	if err := l.StartWork(context.Background(), filepath.Join(top, "libro"), "Libro"); err != nil {
		t.Fatal(err)
	}
	return l, top, a
}

// T3 #20-#21 (Antonio 19/12: tabs are dragged): a folder's work keeps
// the order given, its files in it.
func TestOrderAFolderWork(t *testing.T) {
	l, top, a := folderBook(t)
	want := []string{a[2].Path, a[0].Path, a[1].Path}
	if err := l.OrderWork(context.Background(), FolderID(filepath.Join(top, "libro")), want); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, l, a[0].Path); !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

// T3 #21: a set's order is its files': the ones given first, in that
// order, the others after as they were.
func TestOrderASet(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "uno.md", "due.md", "tre.md")
	w, err := l.Gather(ctx, "Note", a[0].Path, a[1].Path, a[2].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.OrderWork(ctx, w.ID, []string{a[2].Path, a[0].Path}); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, l, a[0].Path); !slices.Equal(got, []string{a[2].Path, a[0].Path, a[1].Path}) {
		t.Fatalf("%v", got)
	}
}

// T3 #24: an order with a file of another work, one twice, one the
// index has not, or a path not clean, is refused, the order kept; a work
// unknown is none.
func TestOrderRefuses(t *testing.T) {
	ctx := context.Background()
	l, top, a := folderBook(t)
	id := FolderID(filepath.Join(top, "libro"))
	other := beside(t, top, "fuori.md")
	for name, paths := range map[string][]string{
		"another work's": {a[0].Path, other.Path},
		"twice":          {a[0].Path, a[0].Path},
		"unknown":        {filepath.Join(top, "libro", "mai.md")},
		"not clean":      {filepath.Join(top, "libro") + "/../libro/uno.md"},
		"none":           {},
	} {
		if err := l.OrderWork(ctx, id, paths); !errors.HasCode(err, ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := l.OrderWork(ctx, "d-nessuno", []string{a[0].Path}); !errors.HasCode(err, ErrNotFound) && !errors.HasCode(err, ErrInput) {
		t.Errorf("unknown work: %v", err)
	}
	if got := orderOf(t, l, a[0].Path); len(got) != 0 {
		t.Fatalf("changed: %v", got)
	}
}

// T3 #23: the order follows a file renamed, and its folder moved.
func TestOrderFollowsAMove(t *testing.T) {
	ctx := context.Background()
	l, top, a := folderBook(t)
	dir := filepath.Join(top, "libro")
	if err := l.OrderWork(ctx, FolderID(dir), []string{a[2].Path, a[0].Path}); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(dir, "Inizio.md")
	if _, err := l.MoveFile(ctx, a[0].Path, renamed, "Inizio"); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, l, renamed); !slices.Equal(got, []string{a[2].Path, renamed}) {
		t.Fatalf("renamed: %v", got)
	}
	to := filepath.Join(top, "romanzo")
	if _, err := l.MoveWork(ctx, dir, to); err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(to, "tre.md"), filepath.Join(to, "Inizio.md")}
	if got := orderOf(t, l, want[0]); !slices.Equal(got, want) {
		t.Fatalf("moved: %v", got)
	}
}

// A work forgotten forgets its order; a file no longer listed leaves it.
func TestOrderForgotten(t *testing.T) {
	ctx := context.Background()
	l, top, a := folderBook(t)
	dir := filepath.Join(top, "libro")
	if err := l.OrderWork(ctx, FolderID(dir), []string{a[2].Path, a[0].Path}); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, a[2].ID); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, l, a[0].Path); !slices.Equal(got, []string{a[0].Path}) {
		t.Fatalf("a file removed: %v", got)
	}
	for _, x := range a[:2] {
		if err := l.Remove(ctx, x.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.ForgetWork(ctx, FolderID(dir)); err != nil {
		t.Fatal(err)
	}
	idx := rawIndex(t, l)
	if _, ok := idx["orders"]; ok {
		t.Fatalf("an order kept: %s", idx["orders"])
	}
}
