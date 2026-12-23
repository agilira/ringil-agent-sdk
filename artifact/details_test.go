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

// savedPicture is a's work given a picture and a note, its details.
func savedPicture(t *testing.T, l *Local, id string) Details {
	t.Helper()
	return setDetails(t, l, id, "", nil,
		NewContext{Name: "/foto/logo.png", Data: []byte("pixels"), MediaType: "image/png"},
		NewContext{Name: "note.txt", Data: []byte("n"), Text: "n"})
}

// copyOf is ContextCopy, its failure the test's.
func copyOf(t *testing.T, l *Local, id string) string {
	t.Helper()
	p, err := l.ContextCopy(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A picture is kept as its copy alone, its media type said and kept, no
// text.
func TestDetailsPicture(t *testing.T) {
	l, _, a := folderBook(t)
	d := savedPicture(t, l, a[0].ID)
	pic := d.Context[0]
	if pic.MediaType != "image/png" || pic.Name != "logo.png" || pic.Size != 6 || d.Context[1].MediaType != "" {
		t.Fatalf("%+v", d.Context)
	}
	if n := len(contextFiles(t, l)); n != 3 { // the picture's copy; the note's copy and text
		t.Fatalf("%d files: %v", n, contextFiles(t, l))
	}
	if data, err := os.ReadFile(copyOf(t, l, pic.ID)); err != nil || string(data) != "pixels" {
		t.Fatalf("%q %v", data, err)
	}
	if again, _ := l.DetailsOf(context.Background(), a[0].ID); again.Context[0].MediaType != "image/png" {
		t.Fatalf("its media type not kept: %+v", again.Context)
	}
}

// Dropped, a picture's copy goes; a copy is asked by an ID alone.
func TestDetailsPictureDropped(t *testing.T) {
	l, _, a := folderBook(t)
	d := savedPicture(t, l, a[0].ID)
	copyPath := copyOf(t, l, d.Context[0].ID)
	if _, err := l.ContextCopy("../index"); !errors.HasCode(err, ErrInput) {
		t.Fatalf("%v", err)
	}
	setDetails(t, l, a[0].ID, "", []string{d.Context[1].ID})
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Fatalf("the picture outlived its place: %v", err)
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
		"not a kind kept":  {a[0].ID, "", nil, []NewContext{{Name: "v.avi", Data: []byte("v"), MediaType: "video/x-msvideo"}}, ErrInput},
		"picture as text":  {a[0].ID, "", nil, []NewContext{{Name: "p.png", Data: []byte("p"), MediaType: "image/png", Text: "p"}}, ErrInput},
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

// Regression: keeping the same context ID twice is refused in both
// SetDetails and Relink.
func TestDuplicateKeepIDRefused(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "uno.md")
	d, err := l.SetDetails(ctx, a[0].ID, "", nil, []NewContext{{Name: "c.txt", Data: []byte("c")}})
	if err != nil {
		t.Fatal(err)
	}
	id := d.Context[0].ID
	if _, err := l.SetDetails(ctx, a[0].ID, "", []string{id, id}, nil); !errors.HasCode(err, ErrInput) {
		t.Fatalf("SetDetails accepted duplicate keep ID: %v", err)
	}
	if _, err := Relink(d.Context, []string{id, id}, nil); !errors.HasCode(err, ErrInput) {
		t.Fatalf("Relink accepted duplicate keep ID: %v", err)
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

// 23/12, Antonio: a context refers to what is in the library or in the
// gallery, never a copy of it: nothing is written, the same thing once.
func TestDetailsRefer(t *testing.T) {
	l, _, a := folderBook(t)
	doc := Ref{Artifact: filepath.Join(t.TempDir(), "listino.md")}
	pic := Ref{Gallery: "g1"}
	d := setDetails(t, l, a[0].ID, "", nil, NewContext{Name: "Listino", Ref: doc}, NewContext{Name: "Forno", MediaType: "image/png", Ref: pic}, NewContext{Name: "Listino", Ref: doc})
	if len(d.Context) != 2 || d.Context[0].Ref != doc || d.Context[1].Ref != pic || len(contextFiles(t, l)) != 0 {
		t.Fatalf("%+v %v", d.Context, contextFiles(t, l))
	}
	d = setDetails(t, l, a[0].ID, "", []string{d.Context[1].ID}, NewContext{Name: "Forno", Ref: pic})
	if len(d.Context) != 1 || d.Context[0].MediaType != "image/png" {
		t.Fatalf("%+v", d.Context)
	}
}

// What a context refers to is followed where it goes: renamed alone, or
// moved with its folder.
func TestDetailsReferAfterAMove(t *testing.T) {
	l, top, a := setUp(t, "libro/uno.md", "nota.md")
	book := filepath.Join(top, "libro")
	if err := l.StartWork(context.Background(), book, "Libro"); err != nil {
		t.Fatal(err)
	}
	setDetails(t, l, a[1].ID, "", nil, NewContext{Name: "Uno", Ref: Ref{Artifact: a[0].Path}})
	at := func() string {
		d, err := l.DetailsOf(context.Background(), a[1].ID)
		if err != nil || len(d.Context) != 1 {
			t.Fatalf("%+v %v", d, err)
		}
		return d.Context[0].Artifact
	}
	next := filepath.Join(book, "primo.md")
	if _, err := l.MoveFile(context.Background(), a[0].Path, next, ""); err != nil {
		t.Fatal(err)
	}
	if at() != next {
		t.Fatalf("%s, want %s", at(), next)
	}
	if _, err := l.MoveWork(context.Background(), book, book+"-2"); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(book+"-2", "primo.md"); at() != want {
		t.Fatalf("%s, want %s", at(), want)
	}
}

func TestDetailsReferRefused(t *testing.T) {
	l, _, a := folderBook(t)
	whole := filepath.Join(t.TempDir(), "a.md")
	for name, c := range map[string]NewContext{
		"two things":    {Name: "x", Ref: Ref{Artifact: whole, Gallery: "g"}},
		"a copy":        {Name: "x", Data: []byte("x"), Ref: Ref{Gallery: "g"}},
		"its text":      {Name: "x", Text: "x", Ref: Ref{Gallery: "g"}},
		"no whole path": {Name: "x", Ref: Ref{Artifact: "a.md"}},
		"no name":       {Ref: Ref{Gallery: "g"}},
	} {
		if _, err := l.SetDetails(context.Background(), a[0].ID, "", nil, []NewContext{c}); !errors.HasCode(err, ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
