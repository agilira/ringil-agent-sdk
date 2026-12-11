// update_test.go: what a session changed of what a project knows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// session is the session an update is written by.
var session = Session{Conversation: "conv-1", Who: "Ringil", At: day}

// update writes answer in dir as the project is now.
func update(t *testing.T, dir, answer string) (written, kept []string) {
	t.Helper()
	written, kept, err := WriteUpdate(dir, "Forno", false, ParseUpdate(answer), session, ReadKnown(dir, 32<<10, 4<<10))
	if err != nil {
		t.Fatal(err)
	}
	return written, kept
}

// An answer gives pages whole and cards (status, title, the session's
// lines); AGENTS.md, the index and the log are not the model's to write;
// nothing is an update with nothing.
func TestParseUpdate(t *testing.T) {
	u := ParseUpdate("=== AGENTS.md\nx\n=== wiki/prezzi.md\n# Prezzi\n- Pane: 4 euro\n=== wiki/log.md\n- all\n=== wiki/index.md\n# x\n" +
		"=== cards/post-natale.md\nstatus: done\nScritti i 10 post.\n" +
		"=== cards/menu.md\nTitle: \"Menu d'inverno\"\nstatus: doing\nBozza in menu.md.\n=== cards/x.md\nstatus: review\n")
	ok(t, names(u.Pages) == "prezzi" && len(u.Cards) == 3, "%+v", u)
	ok(t, u.Cards[0] == CardUpdate{Slug: "post-natale", Status: Done, Text: "Scritti i 10 post."}, "%+v", u.Cards[0])
	ok(t, u.Cards[1] == CardUpdate{Slug: "menu", Title: "Menu d'inverno", Status: Doing, Text: "Bozza in menu.md."}, "%+v", u.Cards[1])
	ok(t, u.Cards[2].Status == "", "a status not known taken: %+v", u.Cards[2])
	for _, none := range []string{"", "  \n", "Nothing changed.", "=== wiki/log.md\n- x\n", "=== wiki/index.md\n# x\n"} {
		ok(t, ParseUpdate(none).Empty(), "%q gave %+v", none, ParseUpdate(none))
	}
}

// An update writes a page over the one there, links a new one in the
// index, moves a card and adds the run's entry on it, makes a new one
// under its slug, and dates a line in the log naming what changed; a
// second run adds its entry, the first's stays.
func TestWriteUpdate(t *testing.T) {
	dir := t.TempDir()
	get(WriteDraft(dir, "Forno", Draft{Pages: []DraftFile{{Name: "prezzi", Text: "# Prezzi\n- Pane: 3 euro\n"}}, Cards: []DraftFile{{Name: "post-natale", Text: "# Post di Natale\n10 post.\n"}}}, false, day))(t)
	written, kept := update(t, dir, "=== wiki/prezzi.md\n# Prezzi\n- Pane: 4 euro\n=== wiki/orari.md\n# Orari\n- 9-13\n"+
		"=== cards/post-natale.md\nstatus: done\nScritti i 10 post.\n=== cards/menu.md\ntitle: Menu d'inverno\nBozza in menu.md.\n")
	ok(t, strings.Join(written, ",") == ".ringil/cards/menu.md,.ringil/cards/post-natale.md,.ringil/wiki/index.md,.ringil/wiki/log.md,.ringil/wiki/orari.md,.ringil/wiki/prezzi.md" && len(kept) == 0, "%v %v", written, kept)
	ok(t, read(t, dir, ".ringil/wiki/prezzi.md") == "# Prezzi\n- Pane: 4 euro\n", "the page not replaced")
	ok(t, strings.HasSuffix(read(t, dir, ".ringil/wiki/index.md"), "- [Orari](orari.md)\n") && strings.Count(read(t, dir, ".ringil/wiki/index.md"), "prezzi.md") == 1, "%s", read(t, dir, ".ringil/wiki/index.md"))
	ok(t, strings.HasSuffix(read(t, dir, ".ringil/wiki/log.md"), "- 2026-12-10: Prezzi, Orari, Post di Natale, Menu d'inverno\n"), "%s", read(t, dir, ".ringil/wiki/log.md"))
	done := get(ReadCard(dir, "post-natale"))(t)
	ok(t, done.Status == Done && strings.Contains(done.Text, "### 2026-12-10 09:00 · [Ringil](ringil://session/conv-1)\nScritti i 10 post."), "%+v", done)
	made := get(ReadCard(dir, "menu"))(t)
	ok(t, made.Status == Todo && made.Title == "Menu d'inverno" && strings.Contains(made.Text, "Bozza in menu.md."), "%+v", made)
	again, _ := update(t, dir, "=== cards/post-natale.md\nPubblicati.\n")
	done = get(ReadCard(dir, "post-natale"))(t)
	ok(t, len(again) == 2 && strings.Count(done.Text, "ringil://session/conv-1") == 1 && strings.Contains(done.Text, "Scritti i 10 post.") && strings.Contains(done.Text, "Pubblicati."), "the run's entry not added: %v %s", again, done.Text)
}

// What the model was not shown whole, or what changed since it was read,
// is left as it is: a page past the bound, a page or card changed since,
// a page whose slug is near another's or nested, one made since.
func TestWriteUpdateLeavesWhatItDidNotSee(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/wiki/index.md", "# Forno\n")
	writeIn(t, dir, ".ringil/wiki/storia.md", "# Storia\n"+strings.Repeat("x", 100))
	writeIn(t, dir, ".ringil/wiki/Price_List.md", "# Prezzi\n- Pane: 3 euro\n")
	writeIn(t, dir, ".ringil/wiki/sub/orari.md", "# Orari\n")
	writeIn(t, dir, ".ringil/wiki/tono.md", "# Tono\n")
	get(AddCard(dir, "Post", "", day))(t)
	k := ReadKnown(dir, 50, 50)
	ok(t, len(k.Pages) == 2 && k.Pages[0].Slug() == "price-list" && len(k.Hidden) == 2, "%+v", k)
	writeIn(t, dir, ".ringil/wiki/tono.md", "# Tono\n- caldo (a person's)\n")
	writeIn(t, dir, ".ringil/wiki/nuova.md", "# Nuova\n")
	get(AppendSession(dir, "post", Session{Conversation: "other", Text: "x", At: day}))(t)
	u := ParseUpdate("=== wiki/storia.md\n# S\n=== wiki/orari.md\n# O\n=== wiki/tono.md\n# T\n=== wiki/nuova.md\n# N\n=== wiki/price-list.md\n# Prezzi\n- Pane: 4 euro\n=== cards/post.md\nstatus: done\nFatto.\n")
	written, kept, err := WriteUpdate(dir, "Forno", false, u, session, k)
	ok(t, err == nil && strings.Join(kept, ",") == ".ringil/wiki/storia.md,.ringil/wiki/orari.md,.ringil/wiki/tono.md,.ringil/wiki/nuova.md,.ringil/cards/post.md", "%v %v", kept, err)
	ok(t, read(t, dir, ".ringil/wiki/Price_List.md") == "# Prezzi\n- Pane: 4 euro\n" && strings.Contains(strings.Join(written, ","), "Price_List.md"), "written under another name: %v", written)
	ok(t, read(t, dir, ".ringil/wiki/tono.md") == "# Tono\n- caldo (a person's)\n" && read(t, dir, ".ringil/wiki/nuova.md") == "# Nuova\n", "written over")
	post := get(ReadCard(dir, "post"))(t)
	ok(t, post.Status == Todo && strings.Contains(post.Text, "Fatto."), "a card changed since moved, or its entry lost: %+v", post)
	_, err = os.Stat(filepath.Join(dir, ".ringil", "wiki", "price-list.md"))
	ok(t, os.IsNotExist(err), "a near twice made")
}

// The log keeps its heading and its latest lines; an index or a log that
// cannot be read is left as it is, never made again.
func TestWriteUpdateLogAndIndex(t *testing.T) {
	dir := t.TempDir()
	var log strings.Builder
	log.WriteString("# Diario\n")
	for i := range logKept + 50 {
		log.WriteString("- ")
		log.WriteString(strconv.Itoa(i))
		log.WriteByte('\n')
	}
	writeIn(t, dir, ".ringil/wiki/log.md", log.String())
	update(t, dir, "=== wiki/a.md\n# A\n")
	got := read(t, dir, ".ringil/wiki/log.md")
	ok(t, strings.HasPrefix(got, "# Diario\n- 51\n") && strings.Count(got, "\n") == logKept+1 && strings.HasSuffix(got, ": A\n"), "%d lines: %.200s", strings.Count(got, "\n"), got)
	writeIn(t, dir, ".ringil/wiki/log.md", "# Diario\n"+strings.Repeat(strings.Repeat("y", 1<<10)+"\n", 300)) // past what is read whole
	update(t, dir, "=== wiki/b.md\n# B\n")
	got = read(t, dir, ".ringil/wiki/log.md")
	ok(t, strings.HasPrefix(got, "# Diario\nyyy") && len(got) <= logTail+100 && strings.HasSuffix(got, ": B\n"), "a big log not kept by its tail: %d bytes", len(got))
	ok(t, strings.Contains(read(t, dir, ".ringil/wiki/index.md"), "- [A](a.md)"), "the index not made")
	writeIn(t, dir, ".ringil/wiki/index.md", "# Mio\n"+strings.Repeat("z", maxPage))
	_, kept := update(t, dir, "=== wiki/c.md\n# C\n")
	ok(t, strings.HasPrefix(read(t, dir, ".ringil/wiki/index.md"), "# Mio\nzz") && strings.Join(kept, ",") == ".ringil/wiki/index.md", "an index too big made again: %v", kept)
}

// A page longer than one answer holds is shown by name only, never
// written again; of the cards done only the latest are read, the rest
// counted.
func TestReadKnownBounds(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/wiki/breve.md", "# Breve\n- uno\n")
	writeIn(t, dir, ".ringil/wiki/lunga.md", "# Lunga\n"+strings.Repeat("- riga\n", 100))
	for i := range doneShown + 4 {
		writeIn(t, dir, ".ringil/cards/d"+strconv.Itoa(i)+".md", "---\nstatus: done\n---\n")
	}
	get(AddCard(dir, "Aperta", "", day))(t)
	k := ReadKnown(dir, 32<<10, 200)
	ok(t, len(k.Pages) == 1 && k.Pages[0].Slug() == "breve" && len(k.Hidden) == 1 && k.Hidden[0].Title == "Lunga", "%+v", k)
	ok(t, len(k.Cards) == doneShown+1 && k.MoreDone == 4 && k.Cards[0].Slug == "aperta", "%d cards, %d more", len(k.Cards), k.MoreDone)
	_, kept, err := WriteUpdate(dir, "Forno", false, ParseUpdate("=== wiki/lunga.md\n# Lunga\n- poche\n"), session, k)
	ok(t, err == nil && strings.Join(kept, ",") == ".ringil/wiki/lunga.md", "%v %v", kept, err)
}

// A card that takes no change (read only, too big) is left as it is, the
// rest written, and the log names only what was.
func TestWriteUpdateRefusedCard(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("no file modes here")
	}
	dir := t.TempDir()
	get(AddCard(dir, "Ferma", "", day))(t)
	if err := os.Chmod(filepath.Join(dir, ".ringil", "cards", "ferma.md"), 0o444); err != nil {
		t.Fatal(err)
	}
	written, kept := update(t, dir, "=== cards/ferma.md\nstatus: done\nFatto.\n=== cards/nuova.md\ntitle: Nuova\nIniziata.\n")
	ok(t, strings.Join(kept, ",") == ".ringil/cards/ferma.md" && strings.Contains(strings.Join(written, ","), "nuova.md"), "%v %v", written, kept)
	ok(t, strings.HasSuffix(read(t, dir, ".ringil/wiki/log.md"), ": Nuova\n"), "%s", read(t, dir, ".ringil/wiki/log.md"))
}

// Nothing to change writes nothing, not even the log; a card named that
// changes nothing is not said changed.
func TestWriteUpdateNothing(t *testing.T) {
	dir := t.TempDir()
	w, _, err := WriteUpdate(dir, "Forno", false, Update{}, session, ReadKnown(dir, 1, 1))
	ok(t, err == nil && len(w) == 0, "written")
	get(AddCard(dir, "Post", "", day))(t)
	w, _ = update(t, dir, "=== cards/post.md\nstatus: todo\n")
	ok(t, len(w) == 0, "a card as it was said changed")
	if _, err := os.Stat(filepath.Join(dir, ".ringil", "wiki", "log.md")); err == nil {
		t.Fatal("a log line for nothing")
	}
}

// A page its owner made read only is left as it is: an error, nothing
// after it written.
func TestWriteUpdateReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("no file modes here")
	}
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/wiki/prezzi.md", "# Prezzi\n")
	if err := os.Chmod(filepath.Join(dir, ".ringil", "wiki", "prezzi.md"), 0o444); err != nil {
		t.Fatal(err)
	}
	_, _, err := WriteUpdate(dir, "Forno", false, ParseUpdate("=== wiki/prezzi.md\n# Prezzi\nx\n=== cards/a.md\ntitle: A\n"), session, ReadKnown(dir, 1<<10, 1<<10))
	wantCode(t, err, ErrInput, "a page read only")
	ok(t, read(t, dir, ".ringil/wiki/prezzi.md") == "# Prezzi\n", "written over")
	if cards, _ := Cards(dir); len(cards) != 0 {
		t.Fatal("written after the error")
	}
}

// AGENTS.md, while it is the map Ringil wrote (its sum kept), is made
// again from the folder as it is now, an empty update too, never when
// already current; changed since, it is the person's and never touched.
func TestWriteUpdateAgentsMap(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, "menu.pdf", "x")
	get(WriteDraft(dir, "Forno", Draft{Pages: []DraftFile{{Name: "tono", Text: "# Tono\n- Lei\n"}}}, true, day))(t)
	w := keepMap(t, dir, true)
	ok(t, len(w) == 0, "a current map written again")
	writeIn(t, dir, "post/natale.txt", "x")
	w = keepMap(t, dir, true)
	ok(t, strings.Join(w, ",") == ".ringil/agents.sha,AGENTS.md", "the map not made again: %v", w)
	wantText(t, dir, "AGENTS.md", "# Forno\n\n- menu.pdf\n- post/\n")
	writeIn(t, dir, "AGENTS.md", "# Forno\n\n- menu.pdf\n- post/\n- Dare del tu\n")
	writeIn(t, dir, "foto/a.png", "x")
	ok(t, len(keepMap(t, dir, true)) == 0, "a map changed since written over")
	wantText(t, dir, "AGENTS.md", "# Forno\n\n- menu.pdf\n- post/\n- Dare del tu\n")
}

// The person's AGENTS.md, a list as a map is, is never taken for
// Ringil's; in a folder Ringil did not make no map is written at all.
func TestWriteUpdateNoMap(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, "AGENTS.md", "# Regole\n\n- Dare del tu\n")
	get(WriteDraft(dir, "Forno", Draft{Pages: []DraftFile{{Name: "tono", Text: "# Tono\n"}}}, true, day))(t)
	writeIn(t, dir, "menu.pdf", "x")
	ok(t, len(keepMap(t, dir, true)) == 0, "the person's AGENTS.md written")
	wantText(t, dir, "AGENTS.md", "# Regole\n\n- Dare del tu\n")
	other := t.TempDir()
	writeIn(t, other, "menu.pdf", "x")
	get(WriteDraft(other, "Forno", Draft{Pages: []DraftFile{{Name: "tono", Text: "# Tono\n"}}}, false, day))(t)
	ok(t, len(keepMap(t, other, false)) == 0, "a map written")
	for _, rel := range []string{"AGENTS.md", ".ringil/agents.sha"} {
		if _, err := os.Stat(filepath.Join(other, rel)); err == nil {
			t.Fatalf("%s in a folder Ringil did not make", rel)
		}
	}
}

// keepMap is an empty update in dir: the files it wrote.
func keepMap(t *testing.T, dir string, made bool) []string {
	t.Helper()
	w, _, err := WriteUpdate(dir, "Forno", made, Update{}, session, ReadKnown(dir, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	return w
}
