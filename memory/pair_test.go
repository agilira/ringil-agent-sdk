// pair_test.go: a project's memory beside the person's
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package memory

import (
	"context"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

func TestPairKeepsAProjectsFactsApart(t *testing.T) {
	general, project := newMemory(t), newMemory(t)
	p := Pair(general, project).(agent.MemoryRecaller)
	for _, rec := range []agent.MemoryRecord{{Content: "chiuso il lunedì"}, {Content: "celiaca, il lunedì corre", Always: true}} {
		if _, err := p.Put(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
	}
	if g, w := contents(t, general), contents(t, project); len(g) != 1 || len(w) != 1 || w[0] != "chiuso il lunedì" {
		t.Fatal(g, w)
	}
	if got, err := p.Recall(t.Context(), "lunedì", 1); err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	checkUpdates(t, p, general, project)
	checkForgets(t, p)
}

// updatingMem wraps a Memory and implements updater + MemoryRecaller
// (like sqlite.Store).
type updatingMem struct{ agent.Memory }

func (u updatingMem) Update(ctx context.Context, id, content string, always *bool) (agent.MemoryRecord, error) {
	recs, err := u.Search(ctx, "", 100)
	if err != nil {
		return agent.MemoryRecord{}, err
	}
	for _, r := range recs {
		if r.ID != id {
			continue
		}
		if err := u.Delete(ctx, id); err != nil {
			return agent.MemoryRecord{}, err
		}
		if always != nil {
			r.Always = *always
		}
		return u.Put(ctx, agent.MemoryRecord{Content: content, Always: r.Always})
	}
	return agent.MemoryRecord{}, agent.ToolError(agent.ErrMemoryNotFound, "No memory with that ID.")
}

func (u updatingMem) Recall(ctx context.Context, query string, limit int) ([]agent.MemoryRecord, error) {
	all, err := u.Search(ctx, "", 100)
	if err != nil {
		return nil, err
	}
	var out []agent.MemoryRecord
	for _, r := range all {
		if r.Always {
			out = append(out, r)
		}
	}
	about, err := u.Search(ctx, query, limit)
	return append(out, about...), err
}

func mustPut(t *testing.T, m agent.Memory, rec agent.MemoryRecord) agent.MemoryRecord {
	t.Helper()
	got, err := m.Put(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPairUpdatePreservesAlwaysAndRecallKeepsAllAlways(t *testing.T) {
	general, project := updatingMem{newMemory(t)}, updatingMem{newMemory(t)}
	p := Pair(general, project).(agent.MemoryRecaller)
	person := mustPut(t, p, agent.MemoryRecord{Content: "celiaca", Always: true})
	mustPut(t, p, agent.MemoryRecord{Content: "chiuso il lunedì"})
	mustPut(t, p, agent.MemoryRecord{Content: "apre il martedì"})
	if _, err := update(t.Context(), p, rememberIn{ID: person.ID, Content: "celiaca grave"}); err != nil {
		t.Fatal(err)
	}
	assertOnlyPerson(t, general, "celiaca grave")
	got, err := p.Recall(t.Context(), "lunedì", 1)
	if err != nil || len(got) != 2 || !got[0].Always || got[1].Always {
		t.Fatalf("recall truncated Always: %+v %v", got, err)
	}
}

func assertOnlyPerson(t *testing.T, m agent.Memory, want string) {
	t.Helper()
	recs, err := m.Search(t.Context(), "", 10)
	if err != nil || len(recs) != 1 || !recs[0].Always || recs[0].Content != want {
		t.Fatalf("general lost Always: %+v %v", recs, err)
	}
}

// checkUpdates: a fact changed stays in the memory it was in.
func checkUpdates(t *testing.T, p, general, project agent.Memory) {
	t.Helper()
	for content, m := range map[string]agent.Memory{"chiuso il lunedì mattina": project, "corre il lunedì sera": general} {
		recs, err := m.Search(t.Context(), "", 1)
		if err != nil || len(recs) != 1 {
			t.Fatal(recs, err)
		}
		if _, err := update(t.Context(), p, rememberIn{ID: recs[0].ID, Content: content}); err != nil {
			t.Fatal(err)
		}
		if got := contents(t, m); len(got) != 1 || got[0] != content {
			t.Errorf("%q", got)
		}
	}
}

// checkForgets: every fact of m is found and deleted, once.
func checkForgets(t *testing.T, m agent.Memory) {
	t.Helper()
	recs, err := m.Search(t.Context(), "lunedì", 9)
	if err != nil || len(recs) != 2 {
		t.Fatal(recs, err)
	}
	for _, r := range recs {
		if err := m.Delete(t.Context(), r.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Delete(t.Context(), recs[0].ID); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatal(err)
	}
}
