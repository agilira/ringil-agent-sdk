// bashmoved_test.go: a file shown that a command moves stays shown, once
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// movingCli is showingCli with data of its own (the gallery's).
func movingCli(t *testing.T) (*cli, string) {
	t.Helper()
	c, work := showingCli(t)
	data := t.TempDir()
	c.dataDir = func() (string, error) { return data, nil }
	return c, work
}

// keptRows are the artifacts kept, by path from work.
func keptRows(t *testing.T, c *cli, work string) map[string]artifact.Artifact {
	t.Helper()
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	list, err := store.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]artifact.Artifact{}
	for _, a := range list {
		rel, err := filepath.Rel(pathsec.Real(work), a.Path)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.ToSlash(rel)] = a
	}
	return out
}

func rename(t *testing.T, work, from, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(work, to)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(work, from), filepath.Join(work, to)); err != nil {
		t.Fatal(err)
	}
}

// keepMugs makes n images in work's tazze, shown in the chat.
func keepMugs(t *testing.T, c *cli, work string, n int) {
	t.Helper()
	ctx := artifact.WithScope(context.Background(), "conv-1")
	for i := range n {
		name := fmt.Sprintf("tazze/t%02d.png", i)
		writeTexts(t, work, map[string]string{name: fmt.Sprintf("PNG-%02d", i)})
		if _, ok := c.keepOne(ctx, filepath.Join(work, name), "Mug"); !ok {
			t.Fatal("not kept")
		}
	}
}

// 27/12, «Prova tazze»: ten images made in a folder, moved beside the page
// with their folder removed: ten rows still, at the new place.
func TestImagesMovedByACommandStayShownOnce(t *testing.T) {
	c, work := movingCli(t)
	keepMugs(t, c, work, 12)
	got := callShell(t, c, work, func() {
		for i := range 12 {
			rename(t, work, fmt.Sprintf("tazze/t%02d.png", i), fmt.Sprintf("catalogo/t%02d.png", i))
		}
		if err := os.Remove(filepath.Join(work, "tazze")); err != nil {
			t.Fatal(err)
		}
	})
	if strings.Contains(got, "Shown to the user (") || !strings.HasSuffix(got, movedLine(12)) {
		t.Fatalf("output %q", got)
	}
	checkMugsMoved(t, keptRows(t, c, work))
}

// checkMugsMoved: rows are the twelve images, each once, at the new place.
func checkMugsMoved(t *testing.T, rows map[string]artifact.Artifact) {
	t.Helper()
	if len(rows) != 12 {
		t.Fatalf("%d rows", len(rows))
	}
	for i := range 12 {
		a, ok := rows[fmt.Sprintf("catalogo/t%02d.png", i)]
		if !ok || a.Title != "Mug" || len(a.Before) != 1 || filepath.Base(a.Before[0]) != filepath.Base(a.Path) {
			t.Fatalf("row %d: %+v", i, a)
		}
	}
}

// titles are the rows kept, as path=title, in order.
func titles(rows map[string]artifact.Artifact) string {
	var out []string
	for path, a := range rows {
		out = append(out, path+"="+a.Title)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// What a command does to files shown, and what is shown after.
func TestFilesShownAfterACommand(t *testing.T) {
	remove := func(t *testing.T, work, name string) {
		if err := os.Remove(filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, x := range map[string]struct {
		do   func(t *testing.T, work string)
		want string
	}{
		"to a folder": {func(t *testing.T, w string) { rename(t, w, "a.md", "d/a.md") }, "b.md=B c.xlsx=C d/a.md=A"},
		"renamed":     {func(t *testing.T, w string) { rename(t, w, "a.md", "z.md"); rename(t, w, "c.xlsx", "y.xlsx") }, "b.md=B y.xlsx=C z.md=A"},
		"swapped": {func(t *testing.T, w string) {
			rename(t, w, "a.md", "t")
			rename(t, w, "b.md", "a.md")
			rename(t, w, "t", "b.md")
		}, "a.md=B b.md=A c.xlsx=C"},
		"a chain": {func(t *testing.T, w string) { rename(t, w, "b.md", "z.md"); rename(t, w, "a.md", "b.md") }, "b.md=A c.xlsx=C z.md=B"},
		"over another": {func(t *testing.T, w string) {
			remove(t, w, "b.md")
			rename(t, w, "a.md", "b.md")
		}, "b.md=A c.xlsx=C"},
		"copied and deleted": {func(t *testing.T, w string) {
			writeTexts(t, w, map[string]string{"d/z.md": "text a"})
			remove(t, w, "a.md")
		}, "b.md=B c.xlsx=C d/z.md=A"},
		"moved and changed": {func(t *testing.T, w string) {
			rename(t, w, "a.md", "d/a.md")
			writeTexts(t, w, map[string]string{"d/a.md": "changed"})
		}, "b.md=B c.xlsx=C d/a.md=A"},
		"a copy kept, written again": {func(t *testing.T, w string) {
			rename(t, w, "a.md", "a.md.bak")
			writeTexts(t, w, map[string]string{"a.md": "anew"})
		}, "a.md=A b.md=B c.xlsx=C"},
		"deleted": {func(t *testing.T, w string) { remove(t, w, "a.md") }, "a.md=A b.md=B c.xlsx=C"},
	} {
		t.Run(name, func(t *testing.T) {
			c, work := movingCli(t)
			for name, title := range map[string]string{"a.md": "A", "b.md": "B", "c.xlsx": "C"} {
				writeTexts(t, work, map[string]string{name: "text " + name[:1]})
				if _, ok := c.keepOne(artifact.WithScope(context.Background(), "conv-1"), filepath.Join(work, name), title); !ok {
					t.Fatal("not kept")
				}
			}
			callShell(t, c, work, func() { x.do(t, work) })
			if got := titles(keptRows(t, c, work)); got != x.want {
				t.Fatalf("shown %s, want %s", got, x.want)
			}
		})
	}
}

// A command stopped half way has moved what it moved; another chat's
// command is not this one's.
func TestAMoveStoppedOrAnothers(t *testing.T) {
	c, work := movingCli(t)
	ctx, cancel := context.WithCancel(artifact.WithScope(context.Background(), "conv-1"))
	writeTexts(t, work, map[string]string{"a.md": "text"})
	c.keepOne(ctx, filepath.Join(work, "a.md"), "A")
	list := func() map[string]int64 {
		got, _ := listFiles(work, func(string) bool { return false })
		return got
	}
	before := list()
	shown := c.shownFiles(ctx, work, before)
	rename(t, work, "a.md", "b.md")
	if n := c.followMoves(ctx, shown, before, list(), func(string) bool { return false }); n != 0 {
		t.Fatalf("%d of another's taken", n)
	}
	cancel()
	if n := c.followMoves(ctx, shown, before, list(), func(string) bool { return true }); n != 1 || titles(keptRows(t, c, work)) != "b.md=A" {
		t.Fatalf("%d followed: %s", n, titles(keptRows(t, c, work)))
	}
}

// A started work's folder renamed is that work; its files taken out one by
// one are not.
func TestAWorksFolderMoved(t *testing.T) {
	c, work := movingCli(t)
	ctx := artifact.WithScope(context.Background(), "conv-1")
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	real := pathsec.Real(work)
	if err := store.StartWork(ctx, filepath.Join(real, "sito"), "Sito Rossi"); err != nil {
		t.Fatal(err)
	}
	callShell(t, c, work, func() { writeTexts(t, work, map[string]string{"sito/index.html": "<h1>x", "sito/img/a.png": "PNG"}) })
	callShell(t, c, work, func() { rename(t, work, "sito", "nuovo/sito2") })
	works, err := store.Works(ctx)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(real, "nuovo", "sito2")
	if w, ok := works.Of(filepath.Join(to, "index.html")); !ok || w.Title != "Sito Rossi" || !slices.Equal(works.BegunIn("conv-1"), []string{to}) {
		t.Fatalf("%+v %v", w, works.BegunIn("conv-1"))
	}
	callShell(t, c, work, func() { rename(t, work, "nuovo/sito2/index.html", "index.html") })
	if works, _ = store.Works(ctx); works.Folders()[real] != "" || works.Folders()[to] != "Sito Rossi" {
		t.Fatalf("%v", works.Folders())
	}
}

// A document's style goes with it, and Back finds its text by its new name.
func TestADocumentMovedKeepsStyleAndSteps(t *testing.T) {
	c, work := movingCli(t)
	real := pathsec.Real(work)
	callShell(t, c, work, func() { writeTexts(t, work, map[string]string{"a.md": "uno", "a.style.json": "{}"}) })
	shelf, from, to := c.appRevisions(), filepath.Join(real, "a.md"), filepath.Join(real, "d", "z.md")
	for i, text := range []string{"uno", "due"} {
		if err := shelf.Record(revision.KeyOf(from), revision.Author{By: "agent", Run: fmt.Sprint(i)}, nil, revision.Files{"a.md": text}); err != nil {
			t.Fatal(err)
		}
	}
	callShell(t, c, work, func() { rename(t, work, "a.md", "d/z.md") })
	if !there(filepath.Join(real, "d", "z.style.json")) || there(filepath.Join(real, "a.style.json")) {
		t.Fatal("the style stayed behind")
	}
	step, err := shelf.Back(revision.KeyOf(to), func(revision.Step) error { return nil })
	if err != nil || step.Files["z.md"] != "uno" {
		t.Fatalf("%v %v", step, err)
	}
}

func TestSwappedDocumentsSwapStyles(t *testing.T) {
	c, work := movingCli(t)
	real := pathsec.Real(work)
	callShell(t, c, work, func() {
		writeTexts(t, work, map[string]string{
			"a.md": "alpha", "a.style.json": `{"name":"A"}`,
			"b.md": "beta", "b.style.json": `{"name":"B"}`,
		})
	})
	callShell(t, c, work, func() {
		rename(t, work, "a.md", "tmp")
		rename(t, work, "b.md", "a.md")
		rename(t, work, "tmp", "b.md")
	})
	gotA, errA := os.ReadFile(revision.StyleOf(filepath.Join(real, "a.md")))
	gotB, errB := os.ReadFile(revision.StyleOf(filepath.Join(real, "b.md")))
	if errA != nil || errB != nil || string(gotA) != `{"name":"B"}` || string(gotB) != `{"name":"A"}` {
		t.Fatalf("styles did not swap: a=%q (%v) b=%q (%v)", gotA, errA, gotB, errB)
	}
}

// The command that moves the styles too has put them where they go: they
// are not moved again.
func TestStylesMovedByTheCommandStay(t *testing.T) {
	c, work := movingCli(t)
	callShell(t, c, work, func() {
		writeTexts(t, work, map[string]string{
			"a.md": "alpha", "a.style.json": "A", "b.md": "beta", "b.style.json": "B", // swapped, both with theirs
			"d.md": "delta", "d.style.json": "D", "e.md": "epsilon", // a chain, e has none
		})
	})
	callShell(t, c, work, func() {
		for _, m := range [][2]string{
			{"a.md", "t"}, {"b.md", "a.md"}, {"t", "b.md"},
			{"a.style.json", "t"}, {"b.style.json", "a.style.json"}, {"t", "b.style.json"},
			{"e.md", "f.md"}, {"d.md", "e.md"}, {"d.style.json", "e.style.json"},
		} {
			rename(t, work, m[0], m[1])
		}
	})
	for name, want := range map[string]string{"a": "B", "b": "A", "e": "D", "f": ""} {
		if got, _ := os.ReadFile(filepath.Join(work, name+".style.json")); string(got) != want {
			t.Errorf("%s has the style %q, want %q", name, got, want)
		}
	}
}

// Two works put together in a new folder: neither is that folder, and
// their files are followed.
func TestTwoWorksPutTogether(t *testing.T) {
	c, work := movingCli(t)
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	ctx, real := artifact.WithScope(context.Background(), "conv-1"), pathsec.Real(work)
	for _, dir := range []string{"uno", "due"} {
		if err := store.StartWork(ctx, filepath.Join(real, dir), dir); err != nil {
			t.Fatal(err)
		}
		callShell(t, c, work, func() { writeTexts(t, work, map[string]string{dir + "/" + dir + ".html": "<h1>" + dir}) })
	}
	callShell(t, c, work, func() {
		for _, dir := range []string{"uno", "due"} {
			rename(t, work, dir+"/"+dir+".html", "insieme/"+dir+".html")
			if err := os.Remove(filepath.Join(work, dir)); err != nil {
				t.Fatal(err)
			}
		}
	})
	rows := keptRows(t, c, work)
	if len(rows) != 2 || rows["insieme/uno.html"].ID == "" || rows["insieme/due.html"].ID == "" {
		t.Fatalf("%v", titles(rows))
	}
}
