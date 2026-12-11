// wiki_test.go: a project's first wiki, from a model's answer to its files
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var day = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

// read is the file at rel in dir.
func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An answer's files are read by their "=== path" lines: text before the
// first, AGENTS.md (Ringil's), paths of another kind, bad slugs, Windows' device names, a file
// twice and empty files are left out; the folder's spelling (.ringil/)
// and names in capitals or with _ are taken.
func TestParseDraft(t *testing.T) {
	answer := "Sure, here it is:\r\n" +
		"=== AGENTS.md\n# Bakery\nWarm tone.\n" +
		"=== wiki/stato.md\n# Stato\nAppena partito.\n" +
		"=== `wiki/tono.md`\n# Tono\nIronico.\n" +
		"=== wiki/stato.md\n# Again\n" +
		"=== .ringil/wiki/Stato.md\n# Dup\n" +
		"=== wiki/../etc.md\nx\n" +
		"=== wiki/Upper.md\nx\n" +
		"=== .ringil/wiki/note_tono.md\n# Note\n" +
		"=== wiki/note-tono.md\n# Dup\n" +
		"=== ./wiki/con.md\nx\n" +
		"=== cards/aux.md\nx\n" +
		"=== notes/x.md\nx\n" +
		"=== cards/post-natale.md\n# Post di Natale\n10 post.\n" +
		"=== cards/vuota.md\n\n   \n"
	d, err := ParseDraft(answer)
	if err != nil {
		t.Fatal(err)
	}
	if names(d.Pages) != "stato,tono,upper,note-tono" || d.Pages[0].Text != "# Stato\nAppena partito.\n" {
		t.Fatalf("pages %+v", d.Pages)
	}
	if names(d.Cards) != "post-natale" {
		t.Fatalf("cards %+v", d.Cards)
	}
}

// An answer with no page of the wiki is refused: cards, instructions, an
// index and a log alone are not a wiki.
func TestParseDraftEmpty(t *testing.T) {
	for _, answer := range []string{"", "I cannot help with that.", "=== cards/a.md\n# A\n", "=== wiki/a.md\n\n", "=== AGENTS.md\n# A\n", "=== wiki/index.md\n# I\n=== wiki/log.md\n# L\n"} {
		_, err := ParseDraft(answer)
		wantCode(t, err, ErrInput, answer)
	}
}

// A draft is bounded: 10 wiki files, 8 cards, 32 KiB a file.
func TestParseDraftBounds(t *testing.T) {
	var b strings.Builder
	for i := range 20 {
		fmt.Fprintf(&b, "=== wiki/p%c.md\n# P\n=== cards/c%c.md\n# C\n", 'a'+i, 'a'+i)
	}
	d, err := ParseDraft(b.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) != maxDraftPages+2 || len(d.Cards) != maxDraftCards {
		t.Fatalf("pages %d cards %d", len(d.Pages), len(d.Cards))
	}
}

// A draft is written in the folder Ringil made: AGENTS.md, Ringil's map
// of the folder with no fact nor what the file tools hide, its sum kept, the cards with their title, status and day in front, the
// pages, a log and, last, an index of their titles when the model wrote
// none.
func TestWriteDraft(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, "menu.pdf", "foto/logo.png", ".hidden", "id_rsa", "server.pem", "CLAUDE.md", "ringil.yaml") // the last five never in the map
	d := Draft{
		Pages: []DraftFile{{Name: "stato", Text: "# Stato attuale\nNuovo.\n"}, {Name: "tono", Text: "Niente titolo.\n"}},
		Cards: []DraftFile{{Name: "post", Text: "# Post \"Natale\"\n10 post.\n"}, {Name: "menu", Text: "Il menu.\n"}},
	}
	written, err := WriteDraft(dir, "Forno\nRossi", d, true, day)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, dir, "AGENTS.md", "# Forno Rossi\n\n- foto/\n- menu.pdf\n")
	want := "AGENTS.md,.ringil/agents.sha,.ringil/cards/post.md,.ringil/cards/menu.md,.ringil/wiki/stato.md,.ringil/wiki/tono.md,.ringil/wiki/log.md,.ringil/wiki/index.md"
	if strings.Join(written, ",") != want {
		t.Fatalf("written %v", written)
	}
	if got := read(t, dir, ".ringil/wiki/index.md"); got != "# Forno Rossi\n\n- [Stato attuale](stato.md)\n- [tono](tono.md)\n- [Log](log.md)\n" {
		t.Fatalf("index %q", got)
	}
	if got := read(t, dir, ".ringil/wiki/log.md"); got != "# Log\n\n- 2026-12-10: Forno Rossi\n" {
		t.Fatalf("log %q", got)
	}
	if got := read(t, dir, ".ringil/cards/post.md"); got != "---\ntitle: \"Post \\\"Natale\\\"\"\nstatus: todo\ncreated: 2026-12-10\n---\n# Post \"Natale\"\n10 post.\n" {
		t.Fatalf("card %q", got)
	}
	if got := read(t, dir, ".ringil/cards/menu.md"); got != "---\ntitle: \"menu\"\nstatus: todo\ncreated: 2026-12-10\n---\n# menu\n\nIl menu.\n" {
		t.Fatalf("card without a title %q", got)
	}
	if !HasWiki(dir) || HasWiki(t.TempDir()) {
		t.Fatal("HasWiki")
	}
}

// The model's own index and log are kept as written.
func TestWriteDraftOwnIndex(t *testing.T) {
	dir := t.TempDir()
	d := Draft{Pages: []DraftFile{{Name: "index", Text: "# Mappa\n"}, {Name: "log", Text: "# Diario\n"}}}
	if _, err := WriteDraft(dir, "x", d, false, day); err != nil {
		t.Fatal(err)
	}
	if read(t, dir, ".ringil/wiki/index.md") != "# Mappa\n" || read(t, dir, ".ringil/wiki/log.md") != "# Diario\n" {
		t.Fatal("the model's index or log was replaced")
	}
}

// Nothing there is written over: the person's agents.md (any case), a
// page or a card of the same name.
func TestWriteDraftKeepsFiles(t *testing.T) {
	dir := t.TempDir()
	for rel, text := range map[string]string{"agents.md": "mine", ".ringil/wiki/stato.md": "my page", ".ringil/cards/post.md": "my card"} {
		writeIn(t, dir, rel, text)
	}
	d := Draft{Pages: []DraftFile{{Name: "stato", Text: "new"}}, Cards: []DraftFile{{Name: "post", Text: "new"}}}
	written, err := WriteDraft(dir, "x", d, false, day)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(written, ",") != ".ringil/wiki/log.md,.ringil/wiki/index.md" {
		t.Fatalf("written %v", written)
	}
	if read(t, dir, "agents.md") != "mine" || read(t, dir, ".ringil/wiki/stato.md") != "my page" || read(t, dir, ".ringil/cards/post.md") != "my card" {
		t.Fatal("a file of the person's was written over")
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil && read(t, dir, "AGENTS.md") != "mine" {
		t.Fatal("AGENTS.md written beside agents.md")
	}
}

// A folder that is not there is said, nothing made.
func TestWriteDraftNoFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	_, err := WriteDraft(dir, "x", Draft{}, false, day)
	wantCode(t, err, ErrStore, "no folder")
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the folder was made")
	}
}

// writeIn writes text at rel in dir, its folders made.
func writeIn(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A draft cut short by an error leaves no index: the wiki is not there,
// and is written again.
func TestWriteDraftCutShort(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/cards", "") // a file where the cards' folder goes
	d := Draft{Pages: []DraftFile{{Name: "stato", Text: "# Stato\n"}}, Cards: []DraftFile{{Name: "post", Text: "# Post\n"}}}
	_, err := WriteDraft(dir, "x", d, false, day)
	wantCode(t, err, ErrStore, "the cards' folder is a file")
	if HasWiki(dir) {
		t.Fatal("an index after an error")
	}
}

// names are the files' names, by commas.
func names(files []DraftFile) string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Name
	}
	return strings.Join(out, ",")
}

// wantText: rel in dir holds want.
func wantText(t *testing.T, dir, rel, want string) {
	t.Helper()
	if got := read(t, dir, rel); got != want {
		t.Fatalf("%s %q", rel, got)
	}
}

// writeFiles writes each of rels in dir.
func writeFiles(t *testing.T, dir string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		writeIn(t, dir, rel, "x")
	}
}
