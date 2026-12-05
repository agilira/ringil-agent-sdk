// plan_test.go: plan mode in a chat, through ringil serve
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

func startPlanning(t *testing.T, call appCall, conversation string) string {
	t.Helper()
	var sn serve.Snapshot
	_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"`+conversation+`","mode":"plan","input":"plan it"}`, http.StatusCreated)), &sn)
	return sn.ID
}

// In plan mode a write is refused, the plan is asked about, and a yes
// moves the conversation to the mode its chats start with: the write that
// follows runs without asking.
func TestAPlanApprovedIsCarriedOut(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	steps := []fake.Step{write, fake.Call(planTool, `{"plan":"1. write notes/a.txt"}`), write, fake.Reply("done")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		id := startPlanning(t, call, "p1")
		sn := settled(t, call, id)
		if len(sn.Pending) != 1 || sn.Pending[0].Tool != planTool || sn.Pending[0].Rule != "" || !strings.Contains(string(sn.Pending[0].Input), "notes/a.txt") {
			t.Fatalf("the plan was not asked about: %+v", sn)
		}
		answer(t, call, id, sn.Pending[0].ID, `{"allow":true}`)
		if end := settled(t, call, id); end.State == serve.Waiting || end.Error != nil {
			t.Fatalf("the plan was not carried out: %+v", end)
		}
		if l, _ := h.c.labels.Labels(t.Context(), "p1"); l.Mode != agent.ModeAcceptEdits {
			t.Fatalf("still %q after the yes", l.Mode)
		}
		carriedOut(t, h)
	})
}

// carriedOut: the write refused in plan mode, the plan approved, the
// write then run; the model was told it planned.
func carriedOut(t *testing.T, h *harness) {
	t.Helper()
	r := toolResults(h)
	if len(r) != 3 || !strings.Contains(r[0], "Plan mode") || !strings.Contains(r[1], "approved") || strings.Contains(r[2], "Plan mode") {
		t.Fatalf("the calls: %q", r)
	}
	if !strings.Contains(firstContext(h), "Plan mode: the user chose to plan") {
		t.Fatal("the model was not told it plans")
	}
}

// "Keep planning" with words: the model is told them, the conversation
// stays in plan mode.
func TestKeepPlanning(t *testing.T) {
	steps := []fake.Step{fake.Call(planTool, `{"plan":"1. a"}`), fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		id := startPlanning(t, call, "p2")
		sn := settled(t, call, id)
		if len(sn.Pending) != 1 {
			t.Fatalf("not asked: %+v", sn)
		}
		answer(t, call, id, sn.Pending[0].ID, `{"allow":false,"message":"add the tests"}`)
		settled(t, call, id)
		if l, _ := h.c.labels.Labels(t.Context(), "p2"); l.Mode != agent.ModePlan {
			t.Fatalf("left plan mode: %q", l.Mode)
		}
		if r := toolResults(h); len(r) != 1 || !strings.Contains(r[0], "add the tests") {
			t.Fatalf("the words did not reach the model: %q", r)
		}
	})
}

// Outside plan mode present_plan asks nothing and the plan mode is never
// said.
func TestNoPlanOutsidePlanMode(t *testing.T) {
	steps := []fake.Step{fake.Call(planTool, `{"plan":"1. a"}`), fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		if end := settled(t, call, startIn(t, call, "p3")); end.State == serve.Waiting {
			t.Fatalf("asked outside plan mode: %+v", end)
		}
		if r := toolResults(h); len(r) != 1 || !strings.Contains(r[0], "not in plan mode") {
			t.Fatalf("%q", r)
		}
		if ctx := firstContext(h); strings.Contains(ctx, "Plan mode:") || !strings.Contains(ctx, "Plan mode is off") {
			t.Fatalf("the mode said outside plan: %q", ctx)
		}
	})
}

// toolResults are the tool results the model was sent, in order.
func toolResults(h *harness) []string {
	var out []string
	reqs := h.script.Requests()
	if len(reqs) == 0 {
		return nil
	}
	for _, m := range reqs[len(reqs)-1].Messages {
		if m.Result != nil {
			out = append(out, m.Result.Content)
		}
	}
	return out
}

// firstContext is the host's context with the run's first message.
func firstContext(h *harness) string {
	reqs := h.script.Requests()
	if len(reqs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range reqs[0].Messages {
		for _, p := range m.Parts {
			if p.Type == agent.PartContext {
				b.WriteString(p.Text)
			}
		}
	}
	return b.String()
}

// A plan approved in a chat that acted in Manual goes back to Manual, not
// to the mode chats start with (Auto), chosen maybe in another chat; and
// planning again there says plan mode to the model again.
func TestAPlanGoesBackToTheChatsMode(t *testing.T) {
	read := fake.Call("read_file", `{"path":"x.txt"}`)
	present := fake.Call(planTool, `{"plan":"1. a"}`)
	steps := []fake.Step{read, fake.Reply("ok"), present, fake.Reply("ok"), fake.Reply("ok"), fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"p4","mode":"default","input":"look"}`, http.StatusCreated)), &sn)
		settled(t, call, sn.ID)
		must(t, call, "PATCH", "/v1/conversations/p4", `{"mode":"plan"}`, http.StatusNoContent)
		id := startIn(t, call, "p4")
		sn = settled(t, call, id)
		if len(sn.Pending) != 1 {
			t.Fatalf("not asked: %+v", sn)
		}
		answer(t, call, id, sn.Pending[0].ID, `{"allow":true}`)
		settled(t, call, id)
		if l, _ := h.c.labels.Labels(t.Context(), "p4"); l.Mode != agent.ModeDefault {
			t.Fatalf("went to %q, not back to Manual", l.Mode)
		}
		settled(t, call, startIn(t, call, "p4")) // out of plan: said once
		must(t, call, "PATCH", "/v1/conversations/p4", `{"mode":"plan"}`, http.StatusNoContent)
		settled(t, call, startIn(t, call, "p4"))
		reqs := h.script.Requests()
		last := reqs[len(reqs)-1].Messages
		if got := lastMode(last); got != planOn {
			t.Fatalf("planning again, the model holds %q", got)
		}
	})
}

// lastMode is the mode block in force in msgs: the latest.
func lastMode(msgs []agent.Message) string {
	out := ""
	for _, m := range msgs {
		for _, p := range m.Parts {
			if p.Type == agent.PartContext && strings.HasSuffix(p.Source, ":mode") {
				out = p.Text
			}
		}
	}
	return out
}

// Plan mode set where Ringil was started is not lifted by a yes: the plan
// is not asked about, the model is told to give it as its answer.
func TestTheHostsPlanIsNotAsked(t *testing.T) {
	steps := []fake.Step{fake.Call(planTool, `{"plan":"1. a"}`), fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\npermissions:\n  mode: plan\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		if end := settled(t, call, startIn(t, call, "p5")); end.State == serve.Waiting {
			t.Fatalf("asked under the host's plan: %+v", end)
		}
		if r := toolResults(h); len(r) != 1 || !strings.Contains(r[0], "where Ringil was started") {
			t.Fatalf("%q", r)
		}
	})
}
