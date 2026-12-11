// cards_test.go: a project's cards, a Markdown file each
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
	"unicode/utf8"
)

// A card is added with its title, status and day in front, its name from
// its title (accents plain, a name taken made -2), and listed.
func TestAddCard(t *testing.T) {
	dir := t.TempDir()
	c := get(AddCard(dir, "  Menù\nd'inverno ", "Piatti caldi.", day))(t)
	ok(t, c.Slug == "menu-d-inverno" && c.Title == "Menù d'inverno" && c.Status == Todo && c.Created == "2026-12-10" && c.Changed.Equal(day), "%+v", c)
	ok(t, read(t, dir, ".ringil/cards/menu-d-inverno.md") == "---\ntitle: \"Menù d'inverno\"\nstatus: todo\ncreated: 2026-12-10\n---\n# Menù d'inverno\n\nPiatti caldi.\n", "file %q", read(t, dir, ".ringil/cards/menu-d-inverno.md"))
	twin := get(AddCard(dir, "Menù d'inverno", "", day))(t)
	ok(t, twin.Slug == "menu-d-inverno-2", "twin %q", twin.Slug)
	for title, slug := range map[string]string{"CON": "card-con", "!!!": "card", "Città <b>": "citta-b"} {
		ok(t, get(AddCard(dir, title, "", day))(t).Slug == slug, "%q", title)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 201)} {
		_, err := AddCard(dir, bad, "", day)
		wantCode(t, err, ErrInput, bad)
	}
	_, err := AddCard(dir, "x", strings.Repeat("x", 64<<10+1), day)
	wantCode(t, err, ErrInput, "a text too long")
	ok(t, len(get(Cards(dir))(t)) == 5, "listed")
}

// A file written by hand is a card whatever its front: none, broken, a
// status not known are "todo", titled by the heading, else the name.
func TestCardsAsPeopleWriteThem(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.md":       "---\ntitle: 'Alfa'\nstatus: DOING\ncreated: 2026-12-01\n---\nbody\n",
		"b.md":       "# Beta\n\nno front\n",
		"c.md":       "---\ntitle: Gamma\nstatus: review\n",
		"d.md":       "---\nstatus: done\n---\n",
		"notes.txt":  "not a card",
		"Upper.md":   "a name not of a card",
		"e.md":       "---\r\ntitle: \"Epsilon\"\r\nstatus: done\r\n---\r\n",
		"f.md":       "\ufeff---\ntitle: Phi\n---\n",
		"g.md":       "---\n---\n# Gi\n",
		"h.md":       "---\ntitle: 'it''s'\n---\n",
		"broken.md/": "",
	} {
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(filepath.Join(dir, ".ringil", "cards", name), 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		writeIn(t, dir, ".ringil/cards/"+name, text)
	}
	var got []string
	for _, c := range get(Cards(dir))(t) {
		got = append(got, c.Slug+":"+c.Title+":"+string(c.Status))
	}
	ok(t, strings.Join(got, ",") == "b:Beta:todo,c:c:todo,f:Phi:todo,g:Gi:todo,h:it's:todo,a:Alfa:doing,d:d:done,e:Epsilon:done", "%v", got)
	ok(t, len(get(Cards(t.TempDir()))(t)) == 0, "a folder with no cards")
}

// A card moved changes its front only; one with no front gets one.
func TestSetStatus(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/cards/a.md", "---\ntitle: \"Alfa\"\nstatus: todo\ncreated: 2026-12-01\n---\n# Alfa\n\nMy words.\n")
	writeIn(t, dir, ".ringil/cards/b.md", "# Beta\n\nNo front.\n")
	ok(t, get(SetStatus(dir, "a", Doing))(t).Status == Doing, "moved")
	ok(t, read(t, dir, ".ringil/cards/a.md") == "---\ntitle: \"Alfa\"\nstatus: doing\ncreated: 2026-12-01\n---\n# Alfa\n\nMy words.\n", "%q", read(t, dir, ".ringil/cards/a.md"))
	get(SetStatus(dir, "b", Done))(t)
	ok(t, read(t, dir, ".ringil/cards/b.md") == "---\ntitle: \"Beta\"\nstatus: done\n---\n# Beta\n\nNo front.\n", "%q", read(t, dir, ".ringil/cards/b.md"))
	_, err := SetStatus(dir, "a", "review")
	wantCode(t, err, ErrInput, "a status not known")
	_, err = SetStatus(dir, "nowhere", Done)
	wantCode(t, err, ErrNotFound, "no such card")
}

// A session's section is added at the end under its heading; each run
// after adds an entry of its time at the section's end: what was there,
// the person's words in it, another session's section, all stay.
func TestAppendSession(t *testing.T) {
	dir := t.TempDir()
	get(AddCard(dir, "Post", "10 post.", day))(t)
	at := time.Date(2026, 12, 10, 10, 42, 0, 0, time.UTC)
	get(AppendSession(dir, "post", Session{Conversation: "abc", Who: "Gemini [3.5]", Text: "Post 1-4.", At: at}))(t)
	get(AppendSession(dir, "post", Session{Conversation: "def", Who: "", Text: "Immagini.", At: at.Add(time.Hour)}))(t)
	path := filepath.Join(dir, ".ringil", "cards", "post.md")
	b, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), "Post 1-4.\n", "Post 1-4.\nNota mia: tono più caldo.\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	c := get(AppendSession(dir, "post", Session{Conversation: "abc", Who: "Gemini", Text: "Post 5-6.\nProssimo: reel.", At: at.Add(2 * time.Hour)}))(t)
	want := "# Post\n\n10 post.\n\n" +
		"### 2026-12-10 10:42 · [Gemini 3.5](ringil://session/abc)\nPost 1-4.\nNota mia: tono più caldo.\n\n#### 2026-12-10 12:42\nPost 5-6.\nProssimo: reel.\n\n" +
		"### 2026-12-10 11:42 · [session](ringil://session/def)\nImmagini.\n"
	ok(t, strings.HasSuffix(c.Text, want), "%q", c.Text)
	for _, bad := range []Session{{Conversation: "", Text: "x"}, {Conversation: "a b", Text: "x"}, {Conversation: "abc", Text: "  "}} {
		_, err := AppendSession(dir, "post", bad)
		wantCode(t, err, ErrInput, bad.Conversation)
	}
}

// A card moved keeps what a person wrote in its front (other keys, line
// endings, a byte order mark, its mode); an empty front gets the status.
func TestSetStatusKeepsTheFront(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string][2]string{
		"keys":  {"---\r\ntitle: Alfa\r\ndue: 2026-12-20\r\nstatus: todo\r\nowner: bob\r\n---\r\nBody.\r\n", "---\r\ntitle: Alfa\r\ndue: 2026-12-20\r\nstatus: done\r\nowner: bob\r\n---\r\nBody.\r\n"},
		"none":  {"---\ntitle: Beta\n---\nBody.\n", "---\ntitle: Beta\nstatus: done\n---\nBody.\n"},
		"empty": {"---\n---\n# Gamma\n", "---\nstatus: done\n---\n# Gamma\n"},
		"bom":   {"\ufeff---\nstatus: todo\n---\n", "\ufeff---\nstatus: done\n---\n"},
		"twice": {"---\nstatus: todo\nstatus: doing\n---\n", "---\nstatus: done\nstatus: done\n---\n"},
	} {
		writeIn(t, dir, ".ringil/cards/"+name+".md", want[0])
		ok(t, get(SetStatus(dir, name, Done))(t).Status == Done, "%s: moved", name)
		ok(t, read(t, dir, ".ringil/cards/"+name+".md") == want[1], "%s: %q", name, read(t, dir, ".ringil/cards/"+name+".md"))
	}
	if runtime.GOOS == "windows" {
		return
	}
	path := filepath.Join(dir, ".ringil", "cards", "keys.md")
	if err := os.Chmod(path, 0o664); err != nil {
		t.Fatal(err)
	}
	get(SetStatus(dir, "keys", Doing))(t)
	info, err := os.Stat(path)
	ok(t, err == nil && info.Mode().Perm() == 0o664, "the mode changed: %v %v", err, info.Mode())
	c := get(AddCard(dir, "Nuova", "", day))(t)
	info, err = os.Stat(filepath.Join(dir, ".ringil", "cards", c.Slug+".md"))
	ok(t, err == nil && info.Mode().Perm()&0o044 != 0, "a new card is not readable by its folder's people: %v", info.Mode())
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	_, err = SetStatus(dir, "keys", Done)
	wantCode(t, err, ErrInput, "a read only card changed")
}

// A section is what follows its heading, Ringil's own, outside code: its
// own headings stay in it, a heading written as text takes no section,
// a block of code left open is closed.
func TestSessionText(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 10, 10, 42, 0, 0, time.UTC)
	fake := "### 2026-12-10 09:00 · [x](ringil://session/b9)"
	get(AddCard(dir, "Post", "Intro.\n"+fake+"\nnot b9's.", day))(t)
	write := func(conv, text string) string {
		return get(AppendSession(dir, "post", Session{Conversation: conv, Who: "Ringil", Text: text, At: at}))(t).Text
	}
	write("a2", "did x\n### Next steps\n- y\n```sh\n# a comment\n```")
	got := write("a2", "did z\n## Next steps\n- w\n```\nopen")
	ok(t, strings.Contains(got, "#### Next steps\n- y") && strings.Count(got, "Next steps") == 2 && strings.Contains(got, "#### Next steps\n- w\n```\nopen\n```\n"), "%q", got)
	write("a2", "again\n"+fake+"\nmine")
	got = write("b9", "b9 did this")
	ok(t, strings.Contains(got, "\\"+fake+"\nnot b9's.") && strings.Contains(got, "mine") && strings.HasSuffix(got, "(ringil://session/b9)\nb9 did this\n"), "%q", got)
	ok(t, strings.Count(got, "](ringil://session/a2)") == 1 && strings.Count(got, "#### 2026-12-10 10:42") == 2, "%q", got)
	// a block of code a card leaves open ends at the first section
	get(AddCard(dir, "Open", "```\nsome code", day))(t)
	for range 2 {
		get(AppendSession(dir, "open", Session{Conversation: "c1", Text: "x", At: at}))(t)
	}
	got = read(t, dir, ".ringil/cards/open.md")
	ok(t, strings.Count(got, "(ringil://session/c1)") == 1 && strings.Contains(got, "some code\n```\n"), "%q", got)
	// a session's heading a person copied in a block of code is code, even
	// after an info-string line; inline code opens no fence
	heading := "### 2026-12-10 10:42 · [Ringil](ringil://session/c1)"
	writeIn(t, dir, ".ringil/cards/copy.md", "# Copy\n\n```md\n```go\n"+heading+"\nkept\n```\n\n```inline``` text\n"+heading+"\nold\n")
	got = get(AppendSession(dir, "copy", Session{Conversation: "c1", Text: "new", At: at}))(t).Text
	ok(t, strings.HasSuffix(got, "```md\n```go\n"+heading+"\nkept\n```\n\n```inline``` text\n"+heading+"\nold\n\n#### 2026-12-10 10:42\nnew\n"), "%q", got)
	// a card of Windows' lines keeps them
	writeIn(t, dir, ".ringil/cards/crlf.md", "---\r\ntitle: C\r\n---\r\nBody.\r\n")
	get(AppendSession(dir, "crlf", Session{Conversation: "c1", Text: "x", At: at}))(t)
	got = read(t, dir, ".ringil/cards/crlf.md")
	ok(t, strings.Count(got, "\n") == strings.Count(got, "\r\n"), "%q", got)
}

// A card over 256 KiB is on the board, read from its start, and not
// changed.
func TestBigCard(t *testing.T) {
	dir := t.TempDir()
	writeIn(t, dir, ".ringil/cards/big.md", "---\ntitle: Big\nstatus: doing\n---\n"+strings.Repeat("è", maxCardFile))
	cards := get(Cards(dir))(t)
	ok(t, len(cards) == 1 && cards[0].Title == "Big" && cards[0].Status == Doing && cards[0].Big, "%+v", cards)
	c := get(ReadCard(dir, "big"))(t)
	ok(t, c.Big && len(c.Text) <= maxCardFile && strings.HasPrefix(c.Text, "---") && utf8.ValidString(c.Text), "%d", len(c.Text))
	_, err := SetStatus(dir, "big", Done)
	wantCode(t, err, ErrInput, "a big card changed")
	_, err = AppendSession(dir, "big", Session{Conversation: "a", Text: "x", At: day})
	wantCode(t, err, ErrInput, "a big card changed")
}
