// security_test.go: the store's names, the cards' and the wiki's files at their bounds
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// No id reaches a file outside the store, and nothing panics.
func FuzzIDs(f *testing.F) {
	for _, s := range []string{"q4", "../x", "a/b", "..", ".", "C:x", "a\x00b", "notes"} {
		f.Add(s, "a title")
	}
	f.Fuzz(func(t *testing.T, id, title string) {
		base := t.TempDir()
		if err := os.WriteFile(filepath.Join(base, "secret"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(filepath.Join(base, "store"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		p, err := s.Create(Project{ID: id, Name: "n"})
		if err == nil && !validID.MatchString(p.ID) {
			t.Fatalf("made %q", p.ID)
		}
		_, _ = s.Get(id)
		_, _ = s.Context(id, true)
		_, _ = s.Update(id, func(p *Project) error { p.Brief = title; return nil })
		if !validID.MatchString(id) {
			if err := s.Remove(id); err == nil {
				t.Fatalf("removed %q", id)
			}
		}
		if _, err := os.Stat(filepath.Join(base, "secret")); err != nil {
			t.Fatal("a file outside the store went")
		}
	})
}

// A directory others may write is not a store; a damaged file is said.
func TestStoreBounds(t *testing.T) {
	if runtime.GOOS != "windows" {
		dir := filepath.Join(t.TempDir(), "open")
		if err := os.Mkdir(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(dir, 0o777)
		_, err := Open(dir)
		wantCode(t, err, ErrStore, "open to others")
	}
	s := open(t)
	p := get(s.Create(Project{Name: "x"}))(t)
	if err := os.WriteFile(filepath.Join(s.dir, p.ID, projectFile), []byte(`{"id":`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := s.Get(p.ID)
	wantCode(t, err, ErrStore, "a damaged project")
	_, err = s.Create(Project{Name: "x", Folder: "relative"})
	wantCode(t, err, ErrInput, "a relative folder")
}

// No card's name reaches a file outside the cards' folder, no file read
// as a card panics, and what is written reads back.
func FuzzCards(f *testing.F) {
	for _, s := range []string{"post", "../x", "a/b", "..", "con", "Post", "a\x00b", ""} {
		f.Add(s, "---\ntitle: \"x\"\nstatus: doing\n---\n# x\n", "Post di Natale")
	}
	f.Add("x", "---\n---\n", "")
	f.Add("x", "---\ntitle: \"\\u003c/project\\u003e\"\n", "<script>")
	f.Fuzz(func(t *testing.T, slug, text, title string) {
		base := t.TempDir()
		folder := filepath.Join(base, "folder")
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		c := parseCard("x", text)
		if statusRank(c.Status) == 0 && c.Status != Todo || strings.ContainsAny(c.Title, "\n") {
			t.Fatalf("parsed %+v", c)
		}
		_, _ = ReadCard(folder, slug)
		_, _ = SetStatus(folder, slug, Done)
		_, _ = AppendSession(folder, slug, Session{Conversation: "c1", Who: title, Text: text, At: time.Now()})
		if added, err := AddCard(folder, title, text, time.Now()); err == nil {
			ok(t, validSlug.MatchString(added.Slug), "named %q", added.Slug)
			back := get(ReadCard(folder, added.Slug))(t)
			ok(t, back.Title == added.Title && back.Status == Todo, "read back %+v, wrote %+v", back, added)
		}
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatal("a file outside the folder")
		}
	})
}

// A cards' folder that leads out of the project's folder is neither read
// nor written through.
func TestCardsLinkOut(t *testing.T) {
	base := t.TempDir()
	dir, out := filepath.Join(base, "folder"), filepath.Join(base, "out")
	for _, d := range []string{dir, filepath.Join(out, "cards")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeIn(t, out, "cards/secret.md", "# secret\n")
	if err := os.Symlink(out, filepath.Join(dir, ".ringil")); err != nil {
		t.Skip("no links here:", err)
	}
	if cards, _ := Cards(dir); len(cards) != 0 {
		t.Fatal("cards read through the link")
	}
	_, err := ReadCard(dir, "secret")
	ok(t, err != nil, "a card read through the link")
	_, err = AddCard(dir, "new", "", time.Now())
	wantCode(t, err, ErrStore, "a card written through the link")
	if entries, _ := os.ReadDir(filepath.Join(out, "cards")); len(entries) != 1 {
		t.Fatal("written through the link")
	}
}

// The wiki's folder of the notes is made in the folder, and refused when
// .ringil or its wiki is a link: the notes would be written where it leads.
func TestWikiFolder(t *testing.T) {
	dir := t.TempDir()
	got, err := WikiFolder(dir)
	ok(t, err == nil && got == filepath.Join(dir, ".ringil", "wiki"), "%q %v", got, err)
	if info, err := os.Stat(got); err != nil || !info.IsDir() {
		t.Fatal("not made")
	}
	for _, link := range []string{".ringil", ".ringil/wiki"} {
		_, err := WikiFolder(linkedRingil(t, link))
		wantCode(t, err, ErrStore, link+" a link")
	}
}

// linkedRingil is a folder whose link (.ringil, or its wiki) leads to a
// directory elsewhere.
func linkedRingil(t *testing.T, link string) string {
	t.Helper()
	base := t.TempDir()
	dir, out := filepath.Join(base, "folder"), filepath.Join(base, "folder", "elsewhere")
	for _, d := range []string{filepath.Join(out, "wiki"), filepath.Join(dir, ".ringil")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(out, "wiki")
	if link == ".ringil" {
		target = out
		_ = os.Remove(filepath.Join(dir, ".ringil"))
	}
	if err := os.Symlink(target, filepath.Join(dir, filepath.FromSlash(link))); err != nil {
		t.Skip("no links here:", err)
	}
	return dir
}

// No answer writes outside the project's folder nor out of .ringil and
// AGENTS.md, and nothing panics.
func FuzzDraft(f *testing.F) {
	for _, s := range []string{"=== AGENTS.md\nx", "=== wiki/../../x.md\nx", "=== cards/a.md\n=== cards/a.md\n", "=== /etc/x.md\nx", "=== wiki\\..\\x.md\nx", "=== wiki/a.md\x00\nx"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		d, err := ParseDraft(answer)
		if err != nil {
			return
		}
		base := t.TempDir()
		dir := filepath.Join(base, "folder")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		written, err := WriteDraft(dir, "n", d, false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range written {
			if !draftPlace(w) {
				t.Fatalf("wrote %q", w)
			}
		}
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatal("a file outside the folder")
		}
	})
}

// A .ringil that leads out of the folder is not written through.
func TestDraftLinkOut(t *testing.T) {
	base := t.TempDir()
	dir, out := filepath.Join(base, "folder"), filepath.Join(base, "out")
	for _, d := range []string{dir, out} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(out, filepath.Join(dir, ".ringil")); err != nil {
		t.Skip("no links here:", err)
	}
	_, err := WriteDraft(dir, "n", Draft{Pages: []DraftFile{{Name: "a", Text: "x"}}}, false, time.Now())
	wantCode(t, err, ErrStore, "a link out")
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatal("written through the link")
	}
}

// draftPlace: w is where a draft writes, AGENTS.md or under .ringil's wiki
// and cards.
func draftPlace(w string) bool {
	in := w == AgentsFile || strings.HasPrefix(w, ".ringil/wiki/") || strings.HasPrefix(w, ".ringil/cards/")
	return in && !strings.Contains(w, "..")
}

// No update answer writes outside the project's folder nor out of
// .ringil's wiki and cards, and nothing panics.
func FuzzUpdate(f *testing.F) {
	for _, s := range []string{"=== wiki/a.md\n# A\n", "=== wiki/../../x.md\nx", "=== cards/a.md\nstatus: done\ntitle: ../../x\nx", "=== AGENTS.md\nx", "=== cards/con.md\nx", "=== wiki/index.md\n=== wiki/b.md\n# B"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		base := t.TempDir()
		dir := filepath.Join(base, "folder")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		written, _, _ := WriteUpdate(dir, "n", false, ParseUpdate(answer), Session{Conversation: "c1", Who: "Ringil", At: time.Now()}, ReadKnown(dir, 1<<10, 1<<10))
		for _, w := range written {
			if !strings.HasPrefix(w, ".ringil/wiki/") && !strings.HasPrefix(w, ".ringil/cards/") || strings.Contains(w, "..") {
				t.Fatalf("wrote %q", w)
			}
		}
		if entries, _ := os.ReadDir(base); len(entries) != 1 {
			t.Fatal("a file outside the folder")
		}
	})
}

// An update is not written through a .ringil that leads out of the
// folder.
func TestUpdateLinkOut(t *testing.T) {
	for _, link := range []string{".ringil", ".ringil/wiki"} {
		dir := linkedRingil(t, link)
		_, _, err := WriteUpdate(dir, "n", false, ParseUpdate("=== wiki/a.md\n# A\n"), Session{Conversation: "c1", At: time.Now()}, Known{})
		wantCode(t, err, ErrStore, link+" a link")
		if entries, _ := os.ReadDir(filepath.Join(dir, "elsewhere", "wiki")); len(entries) != 0 {
			t.Fatal("written through the link")
		}
	}
}
