// pair.go: a project's memory beside the person's
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package memory

import (
	"context"
	stderrors "errors"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/memory/local"
)

// Pair is a memory in a project, for a store that does not tell projects
// apart: what is about the person is kept in general, the rest in
// project, a store of its own; both are searched.
func Pair(general, project agent.Memory) agent.Memory { return pair{general, project} }

// General is m as it is outside any project.
func General(m agent.Memory) agent.Memory {
	if p, ok := m.(pair); ok {
		return p.general
	}
	return m
}

type pair struct{ general, project agent.Memory }

func (p pair) Put(ctx context.Context, rec agent.MemoryRecord) (agent.MemoryRecord, error) {
	if rec.Always {
		return p.general.Put(ctx, rec)
	}
	return p.project.Put(ctx, rec)
}

// Update keeps the fact where it is, unless it is now about the person.
func (p pair) Update(ctx context.Context, id, content string, always *bool) (agent.MemoryRecord, error) {
	if always != nil && *always {
		err := p.project.Delete(ctx, id)
		if err == nil {
			return p.general.Put(ctx, agent.MemoryRecord{Content: content, Always: true})
		}
		if !errors.HasCode(err, agent.ErrMemoryNotFound) {
			return agent.MemoryRecord{}, err
		}
		return changed(ctx, p.general, id, content, always)
	}
	rec, err := changed(ctx, p.project, id, content, always)
	if errors.HasCode(err, agent.ErrMemoryNotFound) {
		return changed(ctx, p.general, id, content, always)
	}
	return rec, err
}

func (p pair) Delete(ctx context.Context, id string) error {
	err := p.project.Delete(ctx, id)
	if errors.HasCode(err, agent.ErrMemoryNotFound) {
		return p.general.Delete(ctx, id)
	}
	return err
}

// Search is what both found; one that fails leaves the other's, in part.
func (p pair) Search(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	return both(ctx, p.project.Search, p.general.Search, query, limit, false)
}

// Recall is what each gives by itself (agent.MemoryRecaller): all facts
// about the person plus up to limit facts about query.
func (p pair) Recall(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	return both(ctx, recallOf(p.project), recallOf(p.general), query, limit, true)
}

type find func(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error)

func recallOf(m agent.Memory) find {
	if r, ok := m.(agent.MemoryRecaller); ok {
		return r.Recall
	}
	return m.Search
}

func both(ctx context.Context, a, b find, query string, limit int, keepAlways bool) ([]agent.MemoryRecord, error) {
	own, err := a(ctx, query, limit)
	general, gerr := b(ctx, query, limit)
	var found []agent.MemoryRecord
	if keepAlways {
		found = mergeRecall(own, general, max(limit, 0))
	} else {
		found = local.Fuse(own, general, max(limit, 0))
	}
	if err = stderrors.Join(err, gerr); err == nil || len(found) == 0 {
		return found, err
	}
	return found, errors.Wrap(err, agent.ErrMemoryPartial, "found in part: "+err.Error())
}

// mergeRecall keeps every Always record (general first, deduplicated) and
// fuses only the non-Always records up to limit.
func mergeRecall(own, general []agent.MemoryRecord, limit int) []agent.MemoryRecord {
	always, seen := collectAlways(general, own)
	fused := local.Fuse(withoutAlways(own), withoutAlways(general), limit)
	for _, r := range fused {
		if !seen[r.ID] {
			always = append(always, r)
		}
	}
	return always
}

func collectAlways(groups ...[]agent.MemoryRecord) ([]agent.MemoryRecord, map[string]bool) {
	seen := map[string]bool{}
	var out []agent.MemoryRecord
	for _, list := range groups {
		for _, r := range list {
			if r.Always && !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
	}
	return out, seen
}

func withoutAlways(recs []agent.MemoryRecord) []agent.MemoryRecord {
	var out []agent.MemoryRecord
	for _, r := range recs {
		if !r.Always {
			out = append(out, r)
		}
	}
	return out
}
