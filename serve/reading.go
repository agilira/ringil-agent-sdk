// reading.go: a stored conversation read, one reader at a time
//
// The store opens a session for one alone, and refuses another at once:
// two reads of the same chat together (its history, its files, one asked
// twice) failed as busy, now and then (audit 29/12). They wait here.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"strings"
	"sync"

	agent "github.com/agilira/ringil-agent-sdk"
)

// queues gives each key to one at a time. Its zero value is ready.
type queues struct {
	mu   sync.Mutex
	keys map[string]*queue
}

type queue struct {
	free chan struct{} // holds one while it is taken
	n    int           // who has it or waits for it
}

// take waits for key, or for ctx's end. The caller calls done.
func (t *queues) take(ctx context.Context, key string) (done func(), err error) {
	t.mu.Lock()
	k := t.keys[key]
	if k == nil {
		if t.keys == nil {
			t.keys = map[string]*queue{}
		}
		k = &queue{free: make(chan struct{}, 1)}
		t.keys[key] = k
	}
	k.n++
	t.mu.Unlock()
	left := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if k.n--; k.n == 0 {
			delete(t.keys, key)
		}
	}
	select {
	case k.free <- struct{}{}:
		return func() { <-k.free; left() }, nil
	case <-ctx.Done():
		left()
		return nil, ctx.Err()
	}
}

// stored are the messages of the stored conversation id, no run on it.
func (s *Server) stored(ctx context.Context, id string) ([]agent.Message, error) {
	release, err := s.hold(id, holdRead)
	if err != nil {
		return nil, err
	}
	defer release()
	done, err := s.reading.take(ctx, strings.ToLower(id))
	if err != nil {
		return nil, err
	}
	defer done()
	if !s.exists(ctx, id) { // Open would create it
		return nil, fail(ErrNotFound, "no conversation "+id)
	}
	sess, err := s.cfg.Store.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()
	return sess.Messages(), nil
}
