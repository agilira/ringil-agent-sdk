// recall.go: what a conversation is given without asking
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sqlite

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/memory/local"
)

// Bounds of what is always recalled, the newest first: the rest of a
// long memory of the person is found when it is about the question.
const (
	maxAlways      = 20
	maxAlwaysBytes = 2 << 10
	maxOneBytes    = 1 << 10
)

// Recall is what is about the person, whatever the question, and up to
// limit records about it (agent.MemoryRecaller). With an embedder a record
// must be near the question: a word in common ("per", "una") brings none.
func (s *Store) Recall(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	if err := cmp.Or(ctx.Err(), s.open()); err != nil || limit <= 0 {
		return nil, err
	}
	out, err := s.always(ctx)
	if err != nil {
		return nil, err
	}
	about, err := s.about(ctx, agent.MemoryText(query), limit+len(out))
	if err != nil && !errors.HasCode(err, agent.ErrMemoryPartial) {
		return nil, err
	}
	return unseen(out, about, len(out)+limit), err
}

func (s *Store) always(ctx context.Context) ([]agent.MemoryRecord, error) {
	seen, args := s.seen()
	recs, err := s.query(ctx, `SELECT id, content, created, project, always FROM records WHERE always = 1 AND `+seen+
		` ORDER BY created DESC, rowid DESC LIMIT ?`, append(args, maxAlways)...)
	size := 0
	return slices.DeleteFunc(recs, func(r agent.MemoryRecord) bool {
		n := min(len(r.Content), maxOneBytes) // what the model is shown of it
		if size+n > maxAlwaysBytes {
			return true // a long one never hides the others
		}
		size += n
		return false
	}), err
}

// about is the records about query: by meaning, those holding its words
// too first; by words alone without an embedder, or one that is down.
func (s *Store) about(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	if query == "" {
		return nil, nil
	}
	telling := strings.Join(local.TellingWords(query), " ")
	if s.gate == nil {
		return s.byWords(ctx, telling, limit)
	}
	near, err := s.byMeaning(ctx, query, max(limit*4, 20))
	if errors.HasCode(err, agent.ErrEmbed) {
		words, werr := s.byWords(ctx, telling, limit)
		if werr != nil {
			return nil, werr
		}
		return words, errors.Wrap(err, agent.ErrMemoryPartial, "found by words only: "+err.Error())
	}
	if err != nil || len(near) == 0 {
		return nil, err
	}
	words, err := s.byWords(ctx, query, max(limit*4, 20))
	if err != nil {
		return nil, err
	}
	return local.FuseNear(words, near, limit), nil
}
