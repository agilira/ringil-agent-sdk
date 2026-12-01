// security_test.go: the router at its limits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package router

import (
	"context"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// FuzzOnlyToOneThatCan: whatever the candidates can do and whichever
// fail, a call is answered only by a candidate with everything it needs,
// named in the answer; with none, the call fails (never degraded).
func FuzzOnlyToOneThatCan(f *testing.F) {
	f.Add([]byte{3, 1, 2, 0, 3, 3}, true)
	f.Add([]byte{1, 1, 1}, false)
	f.Fuzz(func(t *testing.T, plan []byte, image bool) {
		if len(plan) == 0 || len(plan) > 32 {
			return
		}
		cands, caps := planned(plan)
		p, err := New(cands, Config{})
		if err != nil {
			t.Fatal(err)
		}
		msg := agent.UserText("x")
		if image {
			msg.Parts = append(msg.Parts, agent.Part{Type: agent.PartImage, MIME: "image/png", Data: []byte{1}})
		}
		need, _ := Needs(&agent.Request{Messages: []agent.Message{msg}})
		resp, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{msg}}, nil)
		if err == nil {
			checkCan(t, resp, caps, need)
		}
	})
}

// planned are candidates of plan: bit 0, it sees images; bit 1, it is
// down.
func planned(plan []byte) ([]Candidate, map[string]catalog.Set) {
	cands := make([]Candidate, len(plan))
	caps := map[string]catalog.Set{}
	for i, b := range plan {
		c := catalog.SetOf(catalog.Text)
		if b&1 != 0 {
			c |= catalog.SetOf(catalog.Images)
		}
		step := fake.Reply("ok")
		if b&2 != 0 {
			step = fake.Fail(down)
		}
		model := string(rune('a' + i))
		cands[i] = Candidate{Name: "p", Model: model, Provider: named(model, step), Caps: c}
		caps["p:"+model] = c
	}
	return cands, caps
}

// checkCan: the answer and every switch went to a model that can.
func checkCan(t *testing.T, resp *agent.Response, caps map[string]catalog.Set, need catalog.Set) {
	t.Helper()
	if c, ok := caps[resp.Provider+":"+resp.Model]; !ok || c&need != need {
		t.Fatalf("answered by %s:%s (%v), needing %v", resp.Provider, resp.Model, c.List(), need.List())
	}
	for _, s := range resp.Switched {
		if caps[s.To]&need != need {
			t.Fatalf("handed to %q, which cannot", s.To)
		}
	}
}
