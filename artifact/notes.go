// notes.go: the notes a person sends an agent while looking at an artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package artifact

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// Notes are the notes a person sent an agent on an artifact's file, the
// latest first, each reopened to be sent again changed (13/12, Antonio).
// What is being written is never kept: quick notes, not a draft; one
// closed unsent is gone. The same in every chat that keeps the file.
type Notes struct {
	Sent []Sent `json:"sent,omitempty"`
}

// Sent is a note sent to an agent, and when.
type Sent struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

const (
	// maxNotes bounds a note, in bytes: the app's 16000 characters, of
	// up to 4 bytes each
	maxNotes = 64 << 10
	// maxSent bounds a file's archive: the latest kept.
	maxSent = 30
)

// Notes are the notes on the file of the artifact id names; none yet,
// empty.
func (l *Local) Notes(ctx context.Context, id string) (Notes, error) {
	idx, err := l.snapshot(ctx)
	if err != nil {
		return Notes{}, err
	}
	at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
	if at < 0 {
		return Notes{}, said(ErrNotFound, "The artifact is no longer there.")
	}
	return idx.Notes[idx.Artifacts[at].Path], nil
}

// NotesSent archives text as sent to an agent now, the latest first.
func (l *Local) NotesSent(ctx context.Context, id, text string) (Notes, error) {
	if err := checkNote(text); err != nil {
		return Notes{}, err
	}
	if strings.TrimSpace(text) == "" {
		return Notes{}, said(ErrInput, "The note is empty.")
	}
	return l.notes(ctx, id, func(n *Notes, now time.Time) {
		n.Sent = slices.Insert(n.Sent, 0, Sent{Text: text, At: now})
		if len(n.Sent) > maxSent {
			n.Sent = n.Sent[:maxSent]
		}
	})
}

// ForgetSent deletes the note of the archive sent at at.
func (l *Local) ForgetSent(ctx context.Context, id string, at time.Time) (Notes, error) {
	gone := false
	n, err := l.notes(ctx, id, func(n *Notes, _ time.Time) {
		before := len(n.Sent)
		n.Sent = slices.DeleteFunc(n.Sent, func(x Sent) bool { return x.At.Equal(at) })
		gone = len(n.Sent) != before
	})
	if err == nil && !gone {
		return Notes{}, said(ErrNotFound, "The note is no longer there.")
	}
	return n, err
}

// said is an error whose words are the person's too: the app shows them
// (audit 13/12: a note gone said "The run failed.")
func said(code errors.ErrorCode, message string) error {
	return errors.New(code, message).WithUserMessage(message)
}

// checkNote refuses a note that is not text, or too long.
func checkNote(text string) error {
	ok := utf8.ValidString(text) && strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
	}) < 0
	if len(text) > maxNotes || !ok {
		return said(ErrInput, "A note is text, 64 KiB at the most.")
	}
	return nil
}

// notes changes the notes on the file of the artifact id names with fn,
// under the lock; left empty, they are none.
func (l *Local) notes(ctx context.Context, id string, fn func(*Notes, time.Time)) (Notes, error) {
	var out Notes
	err := l.locked(ctx, func(idx *index) (bool, error) {
		at := slices.IndexFunc(idx.Artifacts, func(x Artifact) bool { return x.ID == id })
		if at < 0 {
			return false, said(ErrNotFound, "The artifact is no longer there.")
		}
		path := idx.Artifacts[at].Path
		n := idx.Notes[path]
		fn(&n, l.now().UTC())
		if idx.Notes == nil {
			idx.Notes = map[string]Notes{}
		}
		idx.Notes[path] = n
		if len(n.Sent) == 0 {
			delete(idx.Notes, path)
			n = Notes{}
		}
		out = n
		return true, nil
	})
	return out, err
}
