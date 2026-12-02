// rounds.go: the turns that called tools, kept as the model made them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import "sync"

// maxRounds bounds the rounds remembered: as many as agents share the
// provider at once, each in a round, with room to spare.
const maxRounds = 1024

// rounds keeps each turn that called tools, whole, by its first call's ID
// (the Interactions API's steps, Vertex's parts):
// the API wants its thought steps back as they came and where they were,
// which a message's parts (reasoning, then text and calls) do not keep
// when the model thought between its calls. A session resumed elsewhere
// goes back from the parts: in the common order, thought first, that is
// the same.
type rounds[T any] struct {
	mu    sync.Mutex
	byID  map[string][]T
	order []string
}

func newRounds[T any]() *rounds[T] {
	return &rounds[T]{byID: map[string][]T{}}
}

// keep remembers the turn whose first call is id.
func (r *rounds[T]) keep(id string, turn []T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[id]; !ok {
		r.order = append(r.order, id)
	}
	r.byID[id] = turn
	for len(r.order) > maxRounds {
		delete(r.byID, r.order[0])
		r.order[0] = ""
		r.order = r.order[1:]
	}
}

// turn is the turn whose first call is id, if kept.
func (r *rounds[T]) turn(id string) []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byID[id]
}
