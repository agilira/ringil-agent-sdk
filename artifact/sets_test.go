// sets_test.go: a work of files kept together, its every case
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// setUp is a store with the files names written in a folder of their
// own (a workspace's: no work of a folder), added in chat c1.
func setUp(t *testing.T, names ...string) (*Local, string, []Artifact) {
	t.Helper()
	l := newStore(t)
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var out []Artifact
	for _, n := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(top, n)), 0o700); err != nil {
			t.Fatal(err)
		}
		a, err := l.Add(context.Background(), made(t, top, n, "x "+n, "c1"))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return l, top, out
}

// workOf is the work of the file at path, as the store says now.
func workOf(t *testing.T, l *Local, path string) (Work, bool) {
	t.Helper()
	w, err := l.Works(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return w.Of(path)
}

// A set is made of files of no work, titled, its ID one of a set's;
// each file says it; another file of the folder is none of it (#15:
// read back at once, no lock).
func TestGatherMakesASet(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "cv.md", "lettera.md", "altro.md")
	w, err := l.Gather(ctx, " CV e lettera ", a[0].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !setID(w.ID) || w.Title != "CV e lettera" || w.Dir != "" {
		t.Fatalf("%+v", w)
	}
	ofWork(t, l, w, a[0].Path, a[1].Path)
	if _, ok := workOf(t, l, a[2].Path); ok {
		t.Error("a file not gathered is of the set")
	}
	setPaths(t, l, a[0].Path, a[1].Path)
}

// ofWork: each file at paths is of the work w.
func ofWork(t *testing.T, l *Local, w Work, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if got, ok := workOf(t, l, p); !ok || got != w {
			t.Errorf("%s: %+v %v", p, got, ok)
		}
	}
}

// setPaths: the store has one set, of paths in their order.
func setPaths(t *testing.T, l *Local, paths ...string) {
	t.Helper()
	all, _ := l.Works(context.Background())
	if s := all.Sets(); len(s) != 1 || !slices.Equal(s[0].Paths, paths) {
		t.Errorf("%+v, want %v", s, paths)
	}
}

// A set needs files and, new, a title.
func TestGatherNeeds(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "cv.md")
	if _, err := l.Gather(ctx, "T"); err == nil {
		t.Error("a set of no files")
	}
	if _, err := l.Gather(ctx, "  ", a[0].Path); err == nil {
		t.Error("a new set of no title")
	}
	if _, err := l.Gather(ctx, "T", "relative.md"); err == nil {
		t.Error("a relative path")
	}
}

// #1: a file removed (before, under the lock) is refused, and nothing
// is kept of the set.
func TestGatherARemovedFile(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "cv.md", "lettera.md")
	if err := l.Remove(ctx, a[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "T", a[0].Path, a[1].Path); err == nil {
		t.Fatal("gathered a file removed")
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Errorf("half a set kept: %+v", all.Sets())
	}
}

// #2: a file of a folder's work is kept by its folder.
func TestGatherAFolderWorksFile(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "sito/index.html", "nota.md")
	if err := l.StartWork(ctx, filepath.Join(top, "sito"), "Sito"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "T", a[1].Path, a[0].Path); err == nil {
		t.Fatal("a folder work's file gathered")
	}
}

// #3: a folder's work started over a set's file: the file stays the
// set's (its exact path first); the folder's other files are the
// folder's.
func TestASetsFileInAFolderMadeAWork(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "docs/cv.md", "docs/lettera.md", "docs/altro.md")
	w, err := l.Gather(ctx, "CV", a[0].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.StartWork(ctx, filepath.Join(top, "docs"), "Docs"); err != nil {
		t.Fatal(err)
	}
	if got, _ := workOf(t, l, a[0].Path); got.ID != w.ID {
		t.Errorf("the set's file taken by the folder: %+v", got)
	}
	if got, _ := workOf(t, l, a[2].Path); got.Dir != filepath.Join(top, "docs") {
		t.Errorf("the folder's file: %+v", got)
	}
}

// #4: files of two sets are refused; #5: a set and a new file: the same
// set, the file last, its title kept.
func TestGatherIntoASet(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "a.md", "b.md", "c.md", "d.md", "e.md")
	one, _ := l.Gather(ctx, "Uno", a[0].Path, a[1].Path)
	two, _ := l.Gather(ctx, "Due", a[2].Path, a[3].Path)
	if one.ID == two.ID {
		t.Fatal("two sets of one ID")
	}
	if _, err := l.Gather(ctx, "T", a[0].Path, a[2].Path); err == nil {
		t.Error("files of two sets gathered")
	}
	got, err := l.Gather(ctx, "ignored", a[4].Path, a[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if got != one {
		t.Errorf("not the same set: %+v %+v", got, one)
	}
	all, _ := l.Works(ctx)
	if s := all.Sets()[0]; !slices.Equal(s.Paths, []string{a[0].Path, a[1].Path, a[4].Path}) {
		t.Errorf("%+v", s.Paths)
	}
}

// A set has at most maxSet files.
func TestASetsBound(t *testing.T) {
	ctx := context.Background()
	names := make([]string, maxSet+1)
	for i := range names {
		names[i] = filepath.Join("d", string(rune('a'+i/26))+string(rune('a'+i%26))+".md")
	}
	l, _, a := setUp(t, names...)
	paths := make([]string, len(a))
	for i, x := range a {
		paths[i] = x.Path
	}
	if _, err := l.Gather(ctx, "T", paths...); err == nil {
		t.Fatal("a set past its bound")
	}
	if _, err := l.Gather(ctx, "T", paths[:maxSet]...); err != nil {
		t.Fatal(err)
	}
}

// #6: a file removed leaves its set, the others stay; #7: the last one
// takes the set with it.
func TestASetPrunedFileByFile(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "a.md", "b.md")
	w, _ := l.Gather(ctx, "T", a[0].Path, a[1].Path)
	if err := l.Remove(ctx, a[0].ID); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Works(ctx)
	if s := all.Sets(); len(s) != 1 || s[0].ID != w.ID || !slices.Equal(s[0].Paths, []string{a[1].Path}) {
		t.Fatalf("%+v", s)
	}
	if err := l.Remove(ctx, a[1].ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Errorf("an empty set kept: %+v", all.Sets())
	}
}

// #8: a file of two chats stays in its set when one chat is deleted;
// #10: added again (its ID the same) it stays.
func TestASetsFileOfTwoChats(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "a.md", "b.md")
	w, _ := l.Gather(ctx, "T", a[0].Path, a[1].Path)
	if _, err := l.Add(ctx, made(t, top, "a.md", "x a.md", "c2")); err != nil {
		t.Fatal(err)
	}
	if err := l.RemoveScope(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := workOf(t, l, a[0].Path); got.ID != w.ID {
		t.Errorf("a file listed still left its set: %+v", got)
	}
	if _, ok := workOf(t, l, a[1].Path); ok {
		t.Error("a file of no chat kept")
	}
	if _, err := l.Add(ctx, made(t, top, "a.md", "y", "c2")); err != nil {
		t.Fatal(err)
	}
	if got, _ := workOf(t, l, a[0].Path); got.ID != w.ID {
		t.Errorf("added again, left its set: %+v", got)
	}
}

// #9: a file forgotten past MaxArtifacts leaves its set.
func TestASetsFileForgotten(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "a.md", "b.md")
	l.MaxArtifacts = 2
	if _, err := l.Gather(ctx, "T", a[0].Path, a[1].Path); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(ctx, made(t, top, "c.md", "c", "c1")); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Works(ctx)
	if s := all.Sets(); len(s) != 1 || !slices.Equal(s[0].Paths, []string{a[1].Path}) {
		t.Errorf("%+v", s)
	}
}

// #11: a folder's work moved takes a set's file in it along; #12: the
// folder's old ID renames nothing (the app reads the works again).
func TestAFolderMovedTakesASetsFile(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "docs/cv.md", "docs/altro.md", "fuori.md")
	w, _ := l.Gather(ctx, "CV", a[0].Path, a[2].Path)
	from, to := filepath.Join(top, "docs"), filepath.Join(top, "progetto", "docs")
	if err := l.StartWork(ctx, from, "Docs"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.MoveWork(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(to, "cv.md")
	if got, _ := workOf(t, l, moved); got.ID != w.ID {
		t.Errorf("the set lost its file: %+v", got)
	}
	if err := l.RenameWork(ctx, FolderID(from), "X"); err == nil {
		t.Error("renamed by the folder's old ID")
	}
	if err := l.RenameWork(ctx, FolderID(to), "Docs 2"); err != nil {
		t.Errorf("by its new one: %v", err)
	}
}

// A set is renamed by its ID; a title as an artifact's; its ID stays.
func TestRenameASet(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "a.md", "b.md")
	w, _ := l.Gather(ctx, "T", a[0].Path, a[1].Path)
	if err := l.RenameWork(ctx, w.ID, "  "); err == nil {
		t.Error("an empty title")
	}
	if err := l.RenameWork(ctx, w.ID, " Nuovo "); err != nil {
		t.Fatal(err)
	}
	if got, _ := workOf(t, l, a[1].Path); got.ID != w.ID || got.Title != "Nuovo" {
		t.Errorf("%+v", got)
	}
	if err := l.RenameWork(ctx, newSetID(), "X"); err == nil {
		t.Error("a set of no files renamed")
	}
}

// #13: an index of before (no sets) is read, its titles kept, and
// written with none.
func TestSetsOfBefore(t *testing.T) {
	l, top, _ := setsIndex(t)
	idx := rawIndex(t, l)
	if _, ok := idx["sets"]; ok {
		t.Fatal("an index of no sets writes some")
	}
	if got := keptWith(t, l, top, idx, nil); len(got.Sets()) != 0 {
		t.Errorf("%+v", got.Sets())
	}
}

// #14: sets the index cannot read are none, never its artifacts or its
// titles; a file in two sets is the first's; a set of bad paths, a bad
// ID or title, gone.
func TestSetsRead(t *testing.T) {
	l, top, a := setsIndex(t)
	idx := rawIndex(t, l)
	if got := keptWith(t, l, top, idx, json.RawMessage(`"not a list"`)); len(got.Sets()) != 0 {
		t.Errorf("unreadable sets read: %+v", got.Sets())
	}
	id1, id2 := newSetID(), newSetID()
	// paths as JSON says them (Windows': backslashes, CI 18/12)
	sets, _ := json.Marshal([]Set{
		{ID: id1, Title: "Uno", Paths: []string{a[1].Path}},
		{ID: id2, Title: "Due", Paths: []string{a[1].Path, a[2].Path}},
		{ID: "bad", Title: "X", Paths: []string{a[2].Path}},
		{ID: newSetID(), Title: " untrimmed", Paths: []string{a[0].Path}},
		{ID: newSetID(), Title: "Rel", Paths: []string{"rel.md"}},
	})
	got := keptWith(t, l, top, idx, sets).Sets()
	if len(got) != 2 || got[0].ID != id1 || !slices.Equal(got[0].Paths, []string{a[1].Path}) ||
		got[1].ID != id2 || !slices.Equal(got[1].Paths, []string{a[2].Path}) {
		t.Errorf("%+v", got)
	}
}

// setsIndex is a store of a folder's work (sito, Sito) and two files of
// none.
func setsIndex(t *testing.T) (*Local, string, []Artifact) {
	t.Helper()
	l, top, a := setUp(t, "sito/index.html", "a.md", "b.md")
	if err := l.StartWork(context.Background(), filepath.Join(top, "sito"), "Sito"); err != nil {
		t.Fatal(err)
	}
	return l, top, a
}

// rawIndex is l's index file, by its fields.
func rawIndex(t *testing.T, l *Local) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(l.dir, indexFile))
	if err != nil {
		t.Fatal(err)
	}
	var idx map[string]json.RawMessage
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	return idx
}

// keptWith writes idx with sets (none: no field) and reads the works:
// the folder's title and the three artifacts are kept, whatever sets is.
func keptWith(t *testing.T, l *Local, top string, idx map[string]json.RawMessage, sets json.RawMessage) Works {
	t.Helper()
	ctx := context.Background()
	delete(idx, "sets")
	if sets != nil {
		idx["sets"] = sets
	}
	data, _ := json.Marshal(idx)
	if err := os.WriteFile(filepath.Join(l.dir, indexFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := l.Works(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if all.Folders()[filepath.Join(top, "sito")] != "Sito" {
		t.Errorf("%s: the folders' titles lost", sets)
	}
	if list, _ := l.List(ctx, ""); len(list) != 3 {
		t.Errorf("%s: artifacts lost: %d", sets, len(list))
	}
	return all
}

// Works given out are copies: changing one changes nothing kept.
func TestWorksAreCopies(t *testing.T) {
	ctx := context.Background()
	l, _, a := setUp(t, "a.md", "b.md")
	if _, err := l.Gather(ctx, "T", a[0].Path, a[1].Path); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Works(ctx)
	all.Sets()[0].Paths[0] = "/elsewhere"
	all.Sets()[0].Title = "X"
	if got, _ := workOf(t, l, a[0].Path); got.Title != "T" {
		t.Errorf("kept changed through a copy: %+v", got)
	}
}

// A picture is made, an SVG written.
func TestWritten(t *testing.T) {
	if Written(Artifact{Kind: Image, Path: "/w/a.png"}) || !Written(Artifact{Kind: SVG, Path: "/w/a.svg"}) {
		t.Fatal("a picture is made, an SVG written")
	}
}

// Audit 18/12: a picture is the gallery's, never a set's file (a member
// no list showed, it kept its set alive once the rest was gone).
func TestGatherRefusesAPicture(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "cv.md")
	pic := made(t, top, "foto.png", "png", "c1")
	if _, err := l.Add(ctx, pic); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "T", a[0].Path, pic.Path); err == nil {
		t.Fatal("a picture gathered")
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Errorf("%+v", all.Sets())
	}
}

// A work forgotten is gone when no file of it is listed: a folder's
// started, none written yet (its folder there or not); one gone, one of
// no ID, is nothing to do. A set's with a file listed stays (T2 #21:
// TestForgetWorkKeepsASetWithFiles).
func TestForgetWork(t *testing.T) {
	ctx := context.Background()
	l, top, _ := setUp(t, "cv.md")
	dir := filepath.Join(top, "sito") // started, no file of it listed
	if err := l.StartWork(ctx, dir, "Sito"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{FolderID(dir), FolderID(dir), newSetID(), ""} {
		if err := l.ForgetWork(ctx, id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if all, _ := l.Works(ctx); len(all.Folders()) != 0 {
		t.Errorf("kept: %v", all.Folders())
	}
	if list, _ := l.List(ctx, ""); len(list) != 1 {
		t.Errorf("its files are the caller's to delete: %d", len(list))
	}
}

// A set left out (past its bound) takes none of its files from a later
// set: the later one keeps them.
func TestASetLeftOutTakesNoFiles(t *testing.T) {
	root := t.TempDir() // absolute on every system (CI 18/12: "/w" is none on Windows)
	paths := make([]string, maxSet+1)
	for i := range paths {
		paths[i] = filepath.Join(root, strings.Repeat("a", i+1)+".md")
	}
	id1, id2 := newSetID(), newSetID()
	raw, _ := json.Marshal([]Set{{ID: id1, Title: "Big", Paths: paths}, {ID: id2, Title: "Small", Paths: paths[:1]}})
	got := readSets(raw)
	if len(got) != 1 || got[0].ID != id2 || !slices.Equal(got[0].Paths, paths[:1]) {
		t.Fatalf("%+v", got)
	}
}

// Audit 18/12 (round 2): a set keeps a file while a written row is at
// its path: a path written in one chat and a picture in another, the
// written row removed, leaves the set; a member added again as a picture
// too.
func TestASetKeepsWrittenFilesOnly(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "dati", "b.md")
	pic := made(t, top, "dati", "x dati", "c2")
	pic.Kind = Image
	pic, err := l.Add(ctx, pic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "T", a[0].Path, a[1].Path); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, a[0].ID); err != nil {
		t.Fatal(err)
	}
	setPaths(t, l, a[1].Path)
	again := made(t, top, "b.md", "x b.md", "c1")
	again.Kind = Image
	if _, err := l.Add(ctx, again); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, pic.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Works(ctx); len(all.Sets()) != 0 {
		t.Errorf("a set of pictures kept: %+v", all.Sets())
	}
}

// Audit 18/12 (round 2): a folder's work whose file is listed again (an
// agent wrote one while it was being deleted) is not forgotten; a
// picture or a set's file in it keeps nothing.
func TestForgetWorkKeepsAWorkWritten(t *testing.T) {
	ctx := context.Background()
	l, top, a := setUp(t, "sito/cv.md", "sito/index.html")
	pic := made(t, top, "sito/foto.png", "png", "c1")
	if _, err := l.Add(ctx, pic); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Gather(ctx, "CV", a[0].Path); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(top, "sito")
	if err := l.StartWork(ctx, dir, "Sito"); err != nil {
		t.Fatal(err)
	}
	if err := l.ForgetWork(ctx, FolderID(dir)); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Works(ctx); all.Folders()[dir] != "Sito" {
		t.Fatal("forgotten with its page listed")
	}
	if err := l.Remove(ctx, a[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := l.ForgetWork(ctx, FolderID(dir)); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Works(ctx); len(all.Folders()) != 0 {
		t.Errorf("kept by a picture or a set's file: %v", all.Folders())
	}
}

// Audit 18/12 (round 3): a work in a folder of another's: the outer one
// forgotten, the inner one's file keeps nothing of it; the inner one
// stays.
func TestForgetANestingWork(t *testing.T) {
	ctx := context.Background()
	l, top, _ := setUp(t, "sito/blog/index.html")
	outer, inner := filepath.Join(top, "sito"), filepath.Join(top, "sito", "blog")
	for dir, title := range map[string]string{outer: "Sito", inner: "Blog"} {
		if err := l.StartWork(ctx, dir, title); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.ForgetWork(ctx, FolderID(outer)); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Works(ctx)
	if _, kept := all.Folders()[outer]; kept || all.Folders()[inner] != "Blog" {
		t.Errorf("%v", all.Folders())
	}
}
