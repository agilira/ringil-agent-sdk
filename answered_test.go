// answered_test.go: who answered, kept on the message
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// says answers as a router does: the model, where, and a switch.
type says struct{ agent.Provider }

func (s says) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	resp, err := s.Provider.Generate(ctx, req, sink)
	if err == nil {
		resp.Model, resp.Provider = "claude-x", "anthropic"
		resp.Switched = []agent.ModelSwitch{{From: "openai:gpt-x", To: "anthropic:claude-x", Reason: "down\x1b[31m", Said: "quota\x1b[0m"}}
	}
	return resp, err
}

// The message and the event say who answered and the switch on the way,
// controls dropped; a provider that says nothing is named by its Info.
func TestAnsweredBy(t *testing.T) {
	var model agent.Event
	cfg := agent.Config{Provider: says{fake.New(fake.Reply("hi"))}, Observers: []agent.Observer{func(ev agent.Event) {
		if ev.Kind == agent.EventModel {
			model = ev
		}
	}}}
	res, err := newAgent(t, cfg).Run(context.Background(), nil, agent.UserText("hi"))
	if err != nil {
		t.Fatal(err)
	}
	msg := res.Messages[len(res.Messages)-1]
	checkAnswer(t, "message", msg.Model, msg.Provider, msg.Switched)
	checkAnswer(t, "event", model.Model, model.Provider, model.Switched)
	res, err = newAgent(t, agent.Config{Provider: fake.NewWithInfo(agent.ModelInfo{Name: "plain"}, fake.Reply("x"))}).Run(context.Background(), nil, agent.UserText("hi"))
	if err != nil || res.Messages[len(res.Messages)-1].Model != "plain" || res.Messages[len(res.Messages)-1].Provider != "" {
		t.Fatalf("%+v %v", res, err)
	}
}

// The event of an answer that asks for calls has them all, before the
// first starts.
func TestAnswerSaysItsCalls(t *testing.T) {
	var said []string
	tool := agent.NewTool("note", "Notes.", func(context.Context, struct{}) (string, error) { return "ok", nil })
	tools, err := agent.NewRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	cfg := agent.Config{Tools: tools, Provider: fake.New(fake.Call("note", `{}`), fake.Reply("done")), Observers: []agent.Observer{func(ev agent.Event) {
		switch ev.Kind {
		case agent.EventModel:
			for _, c := range ev.Calls {
				said = append(said, "asked "+c.ID)
			}
		case agent.EventToolStart:
			said = append(said, "started "+ev.Call.ID)
		}
	}}}
	if _, err := newAgent(t, cfg).Run(context.Background(), nil, agent.UserText("hi")); err != nil {
		t.Fatal(err)
	}
	if len(said) != 2 || said[0] != strings.Replace(said[1], "started", "asked", 1) {
		t.Fatalf("%q", said)
	}
}

func checkAnswer(t *testing.T, where, model, provider string, switched []agent.ModelSwitch) {
	t.Helper()
	if model != "claude-x" || provider != "anthropic" || len(switched) != 1 || switched[0].Reason != "down[31m" || switched[0].Said != "quota[0m" {
		t.Fatalf("%s: %s %s %+v", where, model, provider, switched)
	}
}

// A session file whose who-answered is not an assistant's, too long or
// holding a control is refused; a good one, and one without, is not.
func TestAnsweredChecked(t *testing.T) {
	good := agent.AssistantText("ok")
	good.Model, good.Provider = "m", "p"
	good.Switched = []agent.ModelSwitch{{From: "a:b", To: "p:m", Reason: "down"}}
	good.Cost = 0.0137
	long := strings.Repeat("x", 257)
	for name, msgs := range map[string][]agent.Message{
		"user's":    {{Role: agent.RoleUser, Parts: []agent.Part{{Type: agent.PartText, Text: "hi"}}, Model: "m"}},
		"control":   {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Model: "m\n"}},
		"too long":  {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Provider: long}},
		"switch":    {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Switched: []agent.ModelSwitch{{From: "\x00"}}}},
		"switches":  {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Switched: make([]agent.ModelSwitch, 17)}},
		"cost":      {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Cost: -1}},
		"costly":    {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Cost: 2e6}},
		"nan":       {agent.UserText("hi"), {Role: agent.RoleAssistant, Parts: good.Parts, Cost: math.NaN()}},
		"user cost": {{Role: agent.RoleUser, Parts: []agent.Part{{Type: agent.PartText, Text: "hi"}}, Cost: 1}},
	} {
		var h agent.HistoryChecker
		if err := h.Add(msgs...); !errors.HasCode(err, agent.ErrSessionCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var h agent.HistoryChecker
	if err := h.Add(agent.UserText("hi"), good, agent.UserText("again"), agent.AssistantText("plain")); err != nil {
		t.Fatal(err)
	}
}

// costs answers as a priced provider does: what the call cost.
type costs struct {
	agent.Provider
	cost float64
}

func (c costs) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	resp, err := c.Provider.Generate(ctx, req, sink)
	if err == nil {
		resp.Usage.Cost = c.cost
	}
	return resp, err
}

// What an answer cost is kept on its message: known after the run, when
// the prices or the providers changed; none, a cost that is not one.
func TestAnswerKeepsItsCost(t *testing.T) {
	for cost, want := range map[float64]float64{0.0137: 0.0137, 0: 0, -3: 0, math.Inf(1): 0, 5e6: 1e6} {
		res, err := newAgent(t, agent.Config{Provider: costs{fake.New(fake.Reply("hi")), cost}}).Run(context.Background(), nil, agent.UserText("hi"))
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Messages[len(res.Messages)-1].Cost; got != want {
			t.Errorf("%v: kept %v, want %v", cost, got, want)
		}
	}
}
