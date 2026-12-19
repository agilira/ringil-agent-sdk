// tabs_test.go: a work's file added beside another, moved, named (T2)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// beside writes name in top (a new document, empty) as an artifact of
// chat c1.
func beside(t *testing.T, top, name string) Artifact {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(top, name)), 0o700); err != nil {
		t.Fatal(err)
	}
	return made(t, top, name, "", "c1")
}

// listedAt are the rows at path, every chat's.
func listedAt(t *testing.T, l *Local, path string) []Artifact {
	t.Helper()
	all, err := l.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(a Artifact) bool { return a.Path != path })
}

// T2 #1: a file added beside a folder's work's file is of that work,
// listed in the chat it is added to.
func TestAddBesideAFolderWork(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "libro/uno.md")
	dir := filepath.Join(top, "libro")
	if err := l.StartWork(ctx, dir, "Libro"); err != nil {
		t.Fatal(err)
	}
	got, err := l.AddBeside(ctx, beside(t, top, "libro/Senza titolo.md"), a[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == "" || got.Scope != "c1" || len(listedAt(t, l, got.Path)) != 1 {
		t.Fatalf("not listed: %+v", got)
	}
	if w, ok := workOf(t, l, got.Path); !ok || w.ID != FolderID(dir) || w.Title != "Libro" {
		t.Fatalf("not the work's: %+v %v", w, ok)
	}
}

// T2 #1: beside a folder's work, a file out of its folder is none of
// it: refused, nothing listed.
func TestAddBesideAFolderWorkStaysInIt(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "libro/uno.md")
	if err := l.StartWork(ctx, filepath.Join(top, "libro"), "Libro"); err != nil {
		t.Fatal(err)
	}
	out := beside(t, top, "fuori.md")
	if _, err := l.AddBeside(ctx, out, a[0].ID); !errors.HasCode(err, ErrInput) {
		t.Fatalf("added out of the work's folder: %v", err)
	}
	if rows := listedAt(t, l, out.Path); len(rows) != 0 {
		t.Fatalf("listed: %+v", rows)
	}
}

// T2 #2: a file added beside a set's file joins the set, last.
func TestAddBesideASet(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "cv.md", "lettera.md")
	w, err := l.Gather(ctx, "Candidatura", a[0].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.AddBeside(ctx, beside(t, top, "Senza titolo.md"), a[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	setPaths(t, l, a[0].Path, a[1].Path, got.Path)
	if of, _ := workOf(t, l, got.Path); of.ID != w.ID || of.Title != "Candidatura" {
		t.Fatalf("%+v", of)
	}
}

// T2 #3: beside a file of no work, the two are a set, titled as that
// file is.
func TestAddBesideMakesASet(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "cv.md")
	if _, err := l.Rename(ctx, a[0].ID, "Il mio CV"); err != nil {
		t.Fatal(err)
	}
	got, err := l.AddBeside(ctx, beside(t, top, "Senza titolo.md"), a[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	setPaths(t, l, a[0].Path, got.Path)
	if w, _ := workOf(t, l, a[0].Path); w.Title != "Il mio CV" || w.Dir != "" {
		t.Fatalf("%+v", w)
	}
}

// T2 #7, #8, #9: refused, nothing listed: beside a picture, a picture
// added, an anchor no longer listed (its set deleted meanwhile), a set
// full.
func TestAddBesideRefuses(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "cv.md", "foto.png", "via.md")
	if err := l.Remove(ctx, a[2].ID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, anchor string
		code         errors.ErrorCode
	}{
		{"accanto.md", a[1].ID, ErrInput},    // beside a picture
		{"foto2.png", a[0].ID, ErrInput},     // a picture added
		{"accanto.md", a[2].ID, ErrNotFound}, // the anchor gone
		{"accanto.md", "nessuno", ErrNotFound},
	} {
		n := beside(t, top, c.name)
		if _, err := l.AddBeside(ctx, n, c.anchor); !errors.HasCode(err, c.code) {
			t.Errorf("%s beside %s: %v", c.name, c.anchor, err)
		}
		if rows := listedAt(t, l, n.Path); len(rows) != 0 {
			t.Errorf("%s listed", c.name)
		}
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Errorf("a set made: %+v", all.Sets())
	}
}

// T2 #8: a set has 100 files at most: the 101st is refused, unlisted.
func TestAddBesideAFullSet(t *testing.T) {
	ctx := context.Background()
	names := make([]string, maxSet)
	for i := range names {
		names[i] = filepath.Join("d", strings.Repeat("a", i+1)+".md")
	}
	l, top, a := setUp(t, names...)
	paths := make([]string, len(a))
	for i, x := range a {
		paths[i] = x.Path
	}
	if _, err := l.Gather(ctx, "Pieno", paths...); err != nil {
		t.Fatal(err)
	}
	n := beside(t, top, "d/uno di troppo.md")
	if _, err := l.AddBeside(ctx, n, a[0].ID); !errors.HasCode(err, ErrInput) {
		t.Fatalf("the 101st: %v", err)
	}
	if rows := listedAt(t, l, n.Path); len(rows) != 0 {
		t.Fatal("listed")
	}
}

// T2 #21: a set whose files are listed still is not forgotten: one
// rule for both forms (a tab deleted forgets its work only when it was
// the last).
func TestForgetWorkKeepsASetWithFiles(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "cv.md", "lettera.md")
	w, err := l.Gather(ctx, "Candidatura", a[0].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, a[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := l.ForgetWork(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	setPaths(t, l, a[1].Path)
	if err := l.Remove(ctx, a[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := l.ForgetWork(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Fatalf("%+v", all.Sets())
	}
}

// T2 #12: a file moved (renamed) moves its rows, every chat's, each its
// ID of the new place, titled; its set's path follows.
func TestMoveFile(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "cv.md", "lettera.md")
	other, err := l.Add(ctx, made(t, top, "cv.md", "x cv.md", "c2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "Candidatura", a[0].Path, a[1].Path); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(top, "Curriculum.md")
	ids, err := l.MoveFile(ctx, a[0].Path, to, "Curriculum")
	if err != nil {
		t.Fatal(err)
	}
	movedTo(t, l, ids, map[string]string{"c1": a[0].ID, "c2": other.ID}, a[0].Path, to, "Curriculum")
	setPaths(t, l, to, a[1].Path)
}

// movedTo: the rows of from, by their chats' old IDs, are at to, titled
// title, each the ID of its place, ids says each by its old.
func movedTo(t *testing.T, l *Local, ids, old map[string]string, from, to, title string) {
	t.Helper()
	rows := listedAt(t, l, to)
	if len(rows) != len(old) || len(ids) != len(old) || len(listedAt(t, l, from)) != 0 {
		t.Fatalf("rows %+v, ids %v", rows, ids)
	}
	for _, r := range rows {
		if r.Title != title || r.ID != idOf(r.Scope, to) || ids[old[r.Scope]] != r.ID {
			t.Errorf("%+v", r)
		}
	}
}

// T2 #13c: a file moved with no title keeps its rows' (a document's
// style follows it so).
func TestMoveFileKeepsItsTitle(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "doc.style.json")
	to := filepath.Join(top, "nuovo.style.json")
	if _, err := l.MoveFile(ctx, a[0].Path, to, ""); err != nil {
		t.Fatal(err)
	}
	if rows := listedAt(t, l, to); len(rows) != 1 || rows[0].Title != a[0].Title {
		t.Fatalf("%+v", rows)
	}
}

// T2 #13b, #13g: a move onto a listed path, from one not listed, to a
// path not clean, is refused and changes nothing.
func TestMoveFileRefuses(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "uno.md", "due.md")
	for _, c := range []struct {
		from, to string
		code     errors.ErrorCode
	}{
		{a[0].Path, a[1].Path, ErrInput},
		{filepath.Join(top, "nessuno.md"), filepath.Join(top, "x.md"), ErrNotFound},
		{a[0].Path, "relativo.md", ErrInput},
		{a[0].Path, top + "/../x.md", ErrInput},
	} {
		if _, err := l.MoveFile(ctx, c.from, c.to, "T"); !errors.HasCode(err, c.code) {
			t.Errorf("%s → %s: %v", c.from, c.to, err)
		}
	}
	if len(listedAt(t, l, a[0].Path)) != 1 || len(listedAt(t, l, a[1].Path)) != 1 {
		t.Fatal("changed")
	}
}

// T2: a file renamed in its folder's work stays the work's.
func TestMoveFileInAFolderWork(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "libro/uno.md")
	dir := filepath.Join(top, "libro")
	if err := l.StartWork(ctx, dir, "Libro"); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(dir, "Inizio.md")
	if _, err := l.MoveFile(ctx, a[0].Path, to, "Inizio"); err != nil {
		t.Fatal(err)
	}
	if w, ok := workOf(t, l, to); !ok || w.ID != FolderID(dir) {
		t.Fatalf("%+v", w)
	}
}

// T2 (Antonio 18/12: a title is the file's name): the name a title
// makes, the same on the three systems: nothing a system refuses, no
// hidden file, no name of a device (before its first dot, as Windows
// reads it: audit 19/12), one way of writing each letter (NFC: "é" is
// one file, never two that look alike), no mark that turns the text
// round (U+202E), bounded; none when nothing is left.
func TestFileName(t *testing.T) {
	for _, c := range []struct{ title, want string }{
		{"Senza titolo", "Senza titolo.md"},
		{"  Capitolo 1  ", "Capitolo 1.md"},
		{"Café — è già qui", "Café — è già qui.md"},
		{"note.md", "note.md"},
		{"NOTE.MD", "NOTE.MD"},
		{"a/b\\c", "a b c.md"},
		{`x:*?"<>|y`, "x y.md"},
		{"riga\nnuova\ttab", "riga nuova tab.md"},
		{"fine.", "fine.md"},
		{"fine. . ", "fine.md"},
		{".nascosto", "nascosto.md"},
		{"../../fuori", "fuori.md"},
		{"CON", "CON_.md"},
		{"nul", "nul_.md"},
		{"com1", "com1_.md"},
		{"LPT9", "LPT9_.md"},
		{"Com1.txt", "Com1_.txt.md"},
		{"aux.tar", "aux_.tar.md"},
		{"COM\u00b9", "COM\u00b9_.md"},
		{"lpt\u00b3", "lpt\u00b3_.md"},
		{"Console", "Console.md"},
		{"COM10", "COM10.md"},
		{"e\u0301", "\u00e9.md"},
		{"a\u202eb\u2066c", "a b c.md"},
		{"", ""},
		{"   ", ""},
		{"..", ""},
		{"/", ""},
		{`:*?`, ""},
		{"\u202e", ""},
	} {
		if got := FileName(c.title, ".md", 0); got != c.want {
			t.Errorf("%q: %q, want %q", c.title, got, c.want)
		}
	}
}

// A name is 255 bytes at most, room left for what goes beside it (a
// document's style, 8 bytes more: audit 19/12, it could not be saved),
// cut at a character's start.
func TestFileNameBound(t *testing.T) {
	for room, want := range map[int]int{0: 255, 8: 247} {
		name := FileName(strings.Repeat("è", 300), ".md", room)
		if len(name) > want || len(name) < want-1 || !utf8.ValidString(name) || !strings.HasSuffix(name, ".md") {
			t.Errorf("room %d: %d", room, len(name))
		}
	}
}

// Numbered, the same: its number kept whole, the name cut.
func TestNumbered(t *testing.T) {
	roomy := FileName(strings.Repeat("è", 300), ".md", 8)
	n := Numbered(roomy, 12, 8)
	if len(n) > 247 || !strings.HasSuffix(n, " 12.md") || !utf8.ValidString(n) {
		t.Errorf("numbered: %d %q", len(n), n[len(n)-12:])
	}
	if got := Numbered("Senza titolo.md", 2, 0); got != "Senza titolo 2.md" {
		t.Errorf("%q", got)
	}
	if got := Numbered("Libro", 3, 0); got != "Libro 3" {
		t.Errorf("%q", got)
	}
}

// T2: an extension (or room + extension) that leaves no room for a base
// name returns "" instead of panicking or making a dotfile.
func TestBoundedWithNoRoom(t *testing.T) {
	longExt := "." + strings.Repeat("e", maxName)
	if got := FileName("note", longExt, 0); got != "" {
		t.Errorf("FileName long ext: %q", got)
	}
	if got := FileName("note", ".md", maxName-3); got != "" {
		t.Errorf("FileName zero room: %q", got)
	}
	if got := Numbered("a"+longExt, 2, 0); got != "" {
		t.Errorf("Numbered long ext: %q", got)
	}
}
