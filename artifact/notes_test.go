package artifact

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/go-errors"
)

// 13/12, Antonio: the notes sent to an agent beside an artifact, kept
// with its file (the same in every chat that keeps it), the latest first.
func TestNotesKeptWithTheFile(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "index.html", "<h1>Natale</h1>", "c1"))
	b := a
	b.Scope = "c2"
	other := keep(t, s, b)
	n, err := s.Notes(t.Context(), a.ID)
	expect(t, err == nil && len(n.Sent) == 0, "none yet: %+v %v", n, err)
	archived(t, s, a.ID, "Titolo più grande")
	n, _ = s.NotesSent(t.Context(), other.ID, "Il bordo rosso")
	expect(t, len(n.Sent) == 2 && n.Sent[0].Text == "Il bordo rosso", "the latest first, the same file's: %+v", n)
	n, _ = s.Notes(t.Context(), a.ID)
	expect(t, len(n.Sent) == 2, "the same in the other chat: %+v", n)
}

// archived sends text from the artifact id: the first archived.
func archived(t *testing.T, s *Local, id, text string) {
	t.Helper()
	n, err := s.NotesSent(t.Context(), id, text)
	expect(t, err == nil && len(n.Sent) == 1 && n.Sent[0].Text == text && !n.Sent[0].At.IsZero(), "sent: %+v %v", n, err)
}

// The archive keeps the latest maxSent.
func TestNotesArchiveBounded(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "a.md", "# a", "c1"))
	for range maxSent + 3 {
		if _, err := s.NotesSent(t.Context(), a.ID, "nota"); err != nil {
			t.Fatal(err)
		}
	}
	n, _ := s.Notes(t.Context(), a.ID)
	expect(t, len(n.Sent) == maxSent, "kept %d", len(n.Sent))
}

// Notes are text, bounded, never empty; an artifact unknown has none.
func TestNotesRefused(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "a.md", "# a", "c1"))
	_, err := s.NotesSent(t.Context(), a.ID, strings.Repeat("x", maxNotes+1))
	expect(t, errors.HasCode(err, ErrInput), "too long: %v", err)
	_, err = s.NotesSent(t.Context(), a.ID, "\x01")
	expect(t, errors.HasCode(err, ErrInput), "not text: %v", err)
	_, err = s.NotesSent(t.Context(), a.ID, "  ")
	expect(t, errors.HasCode(err, ErrInput), "empty: %v", err)
	_, err = s.NotesSent(t.Context(), a.ID, "riga uno\n\triga due")
	expect(t, err == nil, "lines and tabs are text: %v", err)
	_, err = s.Notes(t.Context(), "nope")
	expect(t, errors.HasCode(err, ErrNotFound), "unknown: %v", err)
	_, err = s.NotesSent(t.Context(), "nope", "x")
	expect(t, errors.HasCode(err, ErrNotFound), "unknown sent: %v", err)
}

// The notes go with the file's last artifact: none left, none kept.
func TestNotesGoWithTheFile(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "index.html", "<h1>x</h1>", "c1"))
	b := a
	b.Scope = "c2"
	other := keep(t, s, b)
	archived(t, s, a.ID, "nota")
	if err := s.Remove(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	n, _ := s.Notes(t.Context(), other.ID)
	expect(t, len(n.Sent) == 1, "one left keeps them: %+v", n)
	if err := s.RemoveScope(t.Context(), "c2"); err != nil {
		t.Fatal(err)
	}
	again := keep(t, s, made(t, dir, "index.html", "<h1>x</h1>", "c3"))
	n, _ = s.Notes(t.Context(), again.ID)
	expect(t, len(n.Sent) == 0, "kept after the last went: %+v", n)
}

// A note the index cannot read is left out, the artifacts and the other
// notes read: one never blocks the others (13/12: a note of an older
// shape made every artifact unreadable). A draft of when drafts were
// kept, with nothing sent, is none.
func TestANoteUnreadBlocksNothing(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "a.md", "# a", "c1"))
	b := keep(t, s, made(t, dir, "b.md", "# b", "c1"))
	c := keep(t, s, made(t, dir, "c.md", "# c", "c1"))
	archived(t, s, b.ID, "buona")
	p := filepath.Join(s.dir, indexFile)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var idx map[string]any
	if err := json.Unmarshal(data, &idx); err != nil {
		t.Fatal(err)
	}
	notes := idx["notes"].(map[string]any)
	notes[a.Path] = map[string]any{"text": "vecchia", "sent": "2026-12-13T01:32:22Z"}
	notes[c.Path] = map[string]any{"text": "una bozza"}
	data, _ = json.Marshal(idx)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(t.Context(), "")
	expect(t, err == nil && len(list) == 3, "the artifacts: %v %v", len(list), err)
	n, _ := s.Notes(t.Context(), b.ID)
	expect(t, len(n.Sent) == 1 && n.Sent[0].Text == "buona", "the other notes: %+v", n)
	n, _ = s.Notes(t.Context(), a.ID)
	expect(t, len(n.Sent) == 0, "the one unread: %+v", n)
	snap, _ := s.snapshot(t.Context())
	_, there := snap.Notes[c.Path]
	expect(t, !there, "a draft with nothing sent is none")
}

// A note of the archive is deleted by when it was sent; the last one
// gone, there are none (13/12, Antonio).
func TestANoteSentForgotten(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "a.md", "# a", "c1"))
	first, _ := s.NotesSent(t.Context(), a.ID, "uno")
	second, _ := s.NotesSent(t.Context(), a.ID, "due")
	n, err := s.ForgetSent(t.Context(), a.ID, first.Sent[0].At)
	expect(t, err == nil && len(n.Sent) == 1 && n.Sent[0].Text == "due", "one gone: %+v %v", n, err)
	_, err = s.ForgetSent(t.Context(), a.ID, first.Sent[0].At)
	expect(t, errors.HasCode(err, ErrNotFound), "gone already: %v", err)
	n, err = s.ForgetSent(t.Context(), a.ID, second.Sent[0].At)
	expect(t, err == nil && len(n.Sent) == 0, "none left: %+v %v", n, err)
	idx, _ := s.snapshot(t.Context())
	_, there := idx.Notes[a.Path]
	expect(t, !there, "none left in the index")
}
