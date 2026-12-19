// details_test.go: what a person says of a work, kept with it (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agilira/go-errors"
)

// contextFiles are the files in the store's folder of contexts.
func contextFiles(t *testing.T, l *Local) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(l.dir, contextDir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// setDetails is SetDetails, its failure the test's.
func setDetails(t *testing.T, l *Local, id, description string, keep []string, add ...NewContext) Details {
	t.Helper()
	d, err := l.SetDetails(context.Background(), id, description, keep, add)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// said is d in a line: its description, then its files' names and sizes.
func said(d Details) string {
	out := d.Description
	for _, c := range d.Context {
		out += fmt.Sprintf("|%s:%d", c.Name, c.Size)
	}
	return out
}

// detailsOf is DetailsOf in a line (said), its failure the test's.
func detailsOf(t *testing.T, l *Local, id string) string {
	t.Helper()
	d, err := l.DetailsOf(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return said(d)
}

// textOf is ContextText, its failure the test's.
func textOf(t *testing.T, l *Local, id string) string {
	t.Helper()
	text, err := l.ContextText(id)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// T3b #3, #10, #15: a work's details are kept by its work: any of its
// files reads them, its context's text with them.
func TestDetailsOfAWork(t *testing.T) {
	l, _, a := folderBook(t)
	d := setDetails(t, l, a[0].ID, "Un libro di ricette", nil, NewContext{Name: "/home/x/appunti.txt", Data: []byte("uova"), Text: "uova"})
	if got := said(d); got != "Un libro di ricette|appunti.txt:4" {
		t.Fatal(got)
	}
	if got := detailsOf(t, l, a[2].ID); got != said(d) {
		t.Fatal(got)
	}
	if text := textOf(t, l, d.Context[0].ID); text != "uova" {
		t.Fatal(text)
	}
}

// T3b #11: the files of a context kept, in the order given, the others
// gone from the disk; none at all, the details gone.
func TestDetailsKeepAndDrop(t *testing.T) {
	l, _, a := folderBook(t)
	d := setDetails(t, l, a[0].ID, "", nil, NewContext{Name: "a.txt", Data: []byte("a")}, NewContext{Name: "b.csv", Data: []byte("b")})
	if n := len(contextFiles(t, l)); n != 4 { // each its copy and its text
		t.Fatalf("%d files", n)
	}
	if got := said(setDetails(t, l, a[0].ID, "x", []string{d.Context[1].ID})); got != "x|b.csv:1" {
		t.Fatal(got)
	}
	if files := contextFiles(t, l); len(files) != 2 || !strings.HasPrefix(files[0], d.Context[1].ID) {
		t.Fatalf("%v", files)
	}
	setDetails(t, l, a[0].ID, "", nil)
	if got := detailsOf(t, l, a[0].ID); got != "" || len(contextFiles(t, l)) != 0 {
		t.Fatalf("%q %v", got, contextFiles(t, l))
	}
}

// T3b #3, #7: refused whole: nothing changed, no file left.
func TestDetailsRefused(t *testing.T) {
	ctx := context.Background()
	l, _, a := folderBook(t)
	if _, err := l.SetDetails(ctx, a[0].ID, "prima", nil, nil); err != nil {
		t.Fatal(err)
	}
	many := make([]NewContext, MaxContext+1)
	for i := range many {
		many[i] = NewContext{Name: "f.txt"}
	}
	for name, c := range map[string]struct {
		id, desc string
		keep     []string
		add      []NewContext
		code     errors.ErrorCode
	}{
		"too long":         {a[0].ID, strings.Repeat("x", MaxDescription+1), nil, nil, ErrInput},
		"not text":         {a[0].ID, "\xff", nil, nil, ErrInput},
		"too many":         {a[0].ID, "", nil, many, ErrInput},
		"no name":          {a[0].ID, "", nil, []NewContext{{Name: "/"}}, ErrInput},
		"kept unknown":     {a[0].ID, "", []string{strings.Repeat("a", 24)}, []NewContext{{Name: "n.txt"}}, ErrInput},
		"kept not an ID":   {a[0].ID, "", []string{"../index"}, nil, ErrInput},
		"no such artifact": {"nessuno", "", nil, []NewContext{{Name: "n.txt"}}, ErrNotFound},
	} {
		if _, err := l.SetDetails(ctx, c.id, c.desc, c.keep, c.add); !errors.HasCode(err, c.code) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, _ := l.DetailsOf(ctx, a[0].ID); got.Description != "prima" || len(contextFiles(t, l)) != 0 {
		t.Fatalf("%+v %v", got, contextFiles(t, l))
	}
}

// T3b #10: they follow a folder renamed, and a file of no work renamed.
func TestDetailsFollowAMove(t *testing.T) {
	ctx := context.Background()
	l, top, a := folderBook(t)
	if _, err := l.SetDetails(ctx, a[0].ID, "libro", nil, nil); err != nil {
		t.Fatal(err)
	}
	ids, err := l.MoveWork(ctx, filepath.Join(top, "libro"), filepath.Join(top, "ricette"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := l.DetailsOf(ctx, ids[a[1].ID]); err != nil || got.Description != "libro" {
		t.Fatalf("%+v %v", got, err)
	}
	l2, top2, b := setUp(t, "sola.md")
	if _, err := l2.SetDetails(ctx, b[0].ID, "sola", nil, nil); err != nil {
		t.Fatal(err)
	}
	moved, err := l2.MoveFile(ctx, b[0].Path, filepath.Join(top2, "altra.md"), "altra")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := l2.DetailsOf(ctx, moved[b[0].ID]); err != nil || got.Description != "sola" {
		t.Fatalf("%+v %v", got, err)
	}
}

// T3b #11: a work forgotten takes its details and their files with it.
func TestDetailsGoWithTheirWork(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "uno.md", "due.md")
	w, err := l.Gather(ctx, "Note", a[0].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.SetDetails(ctx, a[0].ID, "note", nil, []NewContext{{Name: "c.txt", Data: []byte("c")}}); err != nil {
		t.Fatal(err)
	}
	for _, x := range a {
		if err := l.Remove(ctx, x.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.ForgetWork(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	idx, err := l.snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Details) != 0 || len(contextFiles(t, l)) != 0 {
		t.Fatalf("%v %v", idx.Details, contextFiles(t, l))
	}
}

// A context's text past its bound is kept cut, on a letter's edge.
func TestContextTextBounded(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "uno.md")
	long := "a" + strings.Repeat("è", MaxContextText) // its bound inside a letter
	d, err := l.SetDetails(ctx, a[0].ID, "", nil, []NewContext{{Name: "lungo.txt", Text: long}})
	if err != nil {
		t.Fatal(err)
	}
	text, err := l.ContextText(d.Context[0].ID)
	if err != nil || len(text) != MaxContextText-1 || !strings.HasSuffix(text, "è") {
		t.Fatalf("%d %v", len(text), err)
	}
	if _, err := l.ContextText("../index"); !errors.HasCode(err, ErrInput) {
		t.Fatalf("%v", err)
	}
}

// T3b #11: a folder's work forgotten, its folder still there, takes its
// details with it (the set's go with the set: keepWorks).
func TestDetailsGoWithTheirFolder(t *testing.T) {
	ctx := context.Background()
	l, top, a := folderBook(t)
	if _, err := l.SetDetails(ctx, a[0].ID, "libro", nil, []NewContext{{Name: "c.txt"}}); err != nil {
		t.Fatal(err)
	}
	for _, x := range a {
		if err := l.Remove(ctx, x.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.ForgetWork(ctx, FolderID(filepath.Join(top, "libro"))); err != nil {
		t.Fatal(err)
	}
	idx, err := l.snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Details) != 0 || len(contextFiles(t, l)) != 0 {
		t.Fatalf("%v %v", idx.Details, contextFiles(t, l))
	}
}

// Regression: concurrent SetDetails and ForgetWork/SetDetails serialize
// under the index lock so a sweep never deletes newly written context files.
func TestDetailsConcurrentSetAndForget(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "uno.md", "due.md")
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	wg.Go(func() {
		for i := range 20 {
			d, err := l.SetDetails(ctx, a[0].ID, fmt.Sprintf("v%d", i), nil, []NewContext{
				{Name: "nota.txt", Data: []byte("ciao"), Text: fmt.Sprintf("testo-%d", i)},
			})
			if err != nil {
				errs <- err
				return
			}
			got, err := l.ContextText(d.Context[0].ID)
			if err != nil || got != fmt.Sprintf("testo-%d", i) {
				errs <- fmt.Errorf("iter %d: got %q err %v", i, got, err)
				return
			}
		}
	})
	wg.Go(func() {
		for i := range 20 {
			if _, err := l.SetDetails(ctx, a[1].ID, fmt.Sprintf("b%d", i), nil, []NewContext{
				{Name: "altro.txt", Data: []byte("ok"), Text: fmt.Sprintf("altro-%d", i)},
			}); err != nil {
				errs <- err
				return
			}
			if _, err := l.SetDetails(ctx, a[1].ID, "", nil, nil); err != nil {
				errs <- err
				return
			}
		}
	})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// Regression: removing a standalone file or an entire scope sweeps its
// orphaned context files from disk.
func TestDetailsSweptOnRemoveAndRemoveScope(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "sola.md", "scoped.md")
	if _, err := l.SetDetails(ctx, a[0].ID, "sola", nil, []NewContext{{Name: "a.txt", Data: []byte("a"), Text: "a"}}); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, a[0].ID); err != nil {
		t.Fatal(err)
	}
	if files := contextFiles(t, l); len(files) != 0 {
		t.Fatalf("after Remove: %v", files)
	}
	if _, err := l.SetDetails(ctx, a[1].ID, "scoped", nil, []NewContext{{Name: "b.txt", Data: []byte("b"), Text: "b"}}); err != nil {
		t.Fatal(err)
	}
	if err := l.RemoveScope(ctx, a[1].Scope); err != nil {
		t.Fatal(err)
	}
	if files := contextFiles(t, l); len(files) != 0 {
		t.Fatalf("after RemoveScope: %v", files)
	}
}

// Regression: moveDetails builds a fresh map so moving a folder into a
// child path never re-visits and double-moves a newly inserted key.
func TestMoveDetailsDoesNotDoubleMove(t *testing.T) {
	top := t.TempDir()
	from := filepath.Join(top, "a")
	to := filepath.Join(from, "sub")
	other := filepath.Join(top, "other")
	idx := &index{
		Details: map[string]Details{
			from:                          {Description: "root"},
			filepath.Join(from, "doc.md"): {Description: "child"},
			other:                         {Description: "other"},
		},
	}
	for range 20 {
		idx.Details = map[string]Details{
			from:                          {Description: "root"},
			filepath.Join(from, "doc.md"): {Description: "child"},
			other:                         {Description: "other"},
		}
		idx.moveDetails(from, to)
		if len(idx.Details) != 3 ||
			idx.Details[to].Description != "root" ||
			idx.Details[filepath.Join(to, "doc.md")].Description != "child" ||
			idx.Details[other].Description != "other" {
			t.Fatalf("unexpected details after move: %+v", idx.Details)
		}
	}
}

// Regression: MaxDescription counts Unicode characters (runes), matching
// the frontend textarea maxLength, not raw UTF-8 bytes.
func TestDescriptionLimitIsInRunes(t *testing.T) {
	ctx := context.Background()
	l, _, a := folderBook(t)
	exact := strings.Repeat("è", MaxDescription) // 8000 bytes, 4000 runes
	if _, err := l.SetDetails(ctx, a[0].ID, exact, nil, nil); err != nil {
		t.Fatalf("4000 runes refused: %v", err)
	}
	if got, _ := l.DetailsOf(ctx, a[0].ID); got.Description != exact {
		t.Fatalf("description mismatch: %d runes", len([]rune(got.Description)))
	}
	if _, err := l.SetDetails(ctx, a[0].ID, exact+"x", nil, nil); !errors.HasCode(err, ErrInput) {
		t.Fatalf("4001 runes not refused: %v", err)
	}
}
