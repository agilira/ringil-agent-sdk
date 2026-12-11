// conversations_batch.go: several conversations changed at once (the
// app's selection: pin, archive, delete)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxBatch bounds the conversations a batch names one by one.
const maxBatch = 1000

// ConversationBatch is one change to several conversations: those named
// (IDs), or all those a list shows (All: its words, archived or not).
type ConversationBatch struct {
	// Action is pin, unpin, archive, unarchive or delete.
	Action string   `json:"action"`
	IDs    []string `json:"ids,omitempty"`
	All    *struct {
		Q        string `json:"q,omitempty"`
		Archived bool   `json:"archived,omitempty"`
		// Project, given, keeps those of that project ("" those of none),
		// as the list's ?project=
		Project *string `json:"project,omitempty"`
	} `json:"all,omitempty"`
}

// BatchDone says what a batch did: how many it changed, and those it
// could not, with why (one gone meanwhile, one running).
type BatchDone struct {
	Done int `json:"done"`
	// IDs are those it changed (an app leaves one deleted that it shows).
	IDs    []string      `json:"ids"`
	Failed []BatchFailed `json:"failed"`
}

// BatchFailed is a conversation a batch could not change: why, in the
// words and code of every answer of the API, never the inner error.
type BatchFailed struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Error string `json:"error"`
}

// present says a conversation is there, from the list a batch read.
type present = func(context.Context, string) bool

// batchActions are the changes a batch makes, by action.
var batchActions = map[string]func(*Server, context.Context, string, present) error{
	"pin":       labelWith(func(c *ConversationChange, b *bool) { c.Pinned = b }, true),
	"unpin":     labelWith(func(c *ConversationChange, b *bool) { c.Pinned = b }, false),
	"archive":   labelWith(func(c *ConversationChange, b *bool) { c.Archived = b }, true),
	"unarchive": labelWith(func(c *ConversationChange, b *bool) { c.Archived = b }, false),
	"delete":    (*Server).deleteConversationIf,
}

// labelWith is the action that sets one label of a conversation to on.
func labelWith(set func(*ConversationChange, *bool), on bool) func(*Server, context.Context, string, present) error {
	return func(s *Server, ctx context.Context, id string, has present) error {
		var c ConversationChange
		set(&c, &on)
		return s.changeConversationIf(ctx, id, c, has)
	}
}

// check: b knows its action and chooses something, one way only.
func (b ConversationBatch) check() error {
	switch {
	case batchActions[b.Action] == nil:
		return fail(ErrInput, "action is pin, unpin, archive, unarchive or delete")
	case (len(b.IDs) == 0) == (b.All == nil):
		return fail(ErrInput, "give the ids, or all")
	case len(b.IDs) > maxBatch:
		return fail(ErrInput, "at most "+strconv.Itoa(maxBatch)+" ids")
	}
	for _, id := range b.IDs {
		if err := agent.ValidateSessionID(id); err != nil {
			return err
		}
	}
	return nil
}

// chosen are the ids b names, or all those its list shows that are
// stored (a new one whose run is going is not yet: nothing to change).
func (s *Server) chosen(ctx context.Context, b ConversationBatch) ([]string, present, error) {
	has, err := s.presence(ctx)
	if err != nil {
		return nil, nil, err
	}
	if b.All == nil {
		return uniqueIDs(b.IDs), has, nil
	}
	list, err := s.Conversations(ctx)
	if err != nil {
		return nil, nil, err
	}
	q := url.Values{"q": {b.All.Q}}
	if b.All.Archived {
		q.Set("archived", "true")
	}
	if b.All.Project != nil {
		q.Set("project", *b.All.Project)
	}
	list, _ = filterConversations(list, q)
	ids := make([]string, 0, len(list))
	for _, c := range list {
		if has(ctx, c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids, has, nil
}

// uniqueIDs keeps each id once, in order.
func uniqueIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// presence says a conversation is stored, asked once it is held (one
// deleted meanwhile is gone, its labels are never written again): the
// store's own look at one, else its list read once (a thousand chosen
// would read it a thousand times).
func (s *Server) presence(ctx context.Context) (present, error) {
	if h, ok := s.cfg.Store.(storeHas); ok {
		return func(ctx context.Context, id string) bool {
			there, err := h.Has(ctx, id)
			return err == nil && there
		}, nil
	}
	stored := map[string]bool{}
	if s.cfg.Store != nil {
		infos, err := s.cfg.Store.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, i := range infos {
			stored[i.ID] = true
		}
	}
	return func(_ context.Context, id string) bool { return stored[id] }, nil
}

// storeHas is a store that tells one session is there without listing
// them all (session/file: one stat).
type storeHas interface {
	Has(ctx context.Context, id string) (bool, error)
}

// ChangeConversations makes b's change to each conversation it chooses,
// one after the other: one that fails is said, the others still change.
func (s *Server) ChangeConversations(ctx context.Context, b ConversationBatch) (BatchDone, error) {
	out := BatchDone{IDs: []string{}, Failed: []BatchFailed{}}
	if err := b.check(); err != nil {
		return out, err
	}
	ids, has, err := s.chosen(ctx, b)
	if err != nil {
		return out, err
	}
	do := batchActions[b.Action]
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if err := do(s, ctx, id, has); err != nil {
			info := errorInfo(err)
			out.Failed = append(out.Failed, BatchFailed{ID: id, Code: info.Code, Error: info.Message})
			continue
		}
		out.Done++
		out.IDs = append(out.IDs, id)
	}
	return out, nil
}

func (s *Server) batchConversations(w http.ResponseWriter, r *http.Request) {
	var in ConversationBatch
	if !readJSON(w, r, &in) {
		return
	}
	done, err := s.ChangeConversations(r.Context(), in)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusOK, done)
}
