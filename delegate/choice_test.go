// choice_test.go: a task on a model the agent picks, and a worker forked
// from the conversation.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package delegate

import (
	"context"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestTaskOnAModelPicked(t *testing.T) {
	cheap := fake.New(fake.Reply("from cheap"))
	crew, err := NewCrew(Team{
		Workers: []Worker{{Name: "w", Description: "w", Provider: fake.New(fake.Reply("from own"))}},
		Models:  []string{"p:cheap"},
		Model: func(_ context.Context, name string) (agent.Provider, error) {
			return cheap, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	if !strings.Contains(crew.Tool().Spec().Description, "p:cheap") {
		t.Fatal("the models are not offered")
	}
	out, err := crew.call(bg, taskIn{Worker: "w", Task: "x", Model: "p:cheap"})
	if err != nil || !strings.Contains(out, "from cheap") {
		t.Fatalf("on the model picked: %q %v", out, err)
	}
	if _, err := crew.call(bg, taskIn{Worker: "w", Task: "x", Model: "p:other"}); !errors.HasCode(err, agent.ErrToolInput) || !strings.Contains(err.Error(), "p:cheap") {
		t.Fatalf("a model not listed: %v", err)
	}
	out, err = crew.call(bg, taskIn{Worker: "w", Task: "x"})
	if err != nil || !strings.Contains(out, "from own") {
		t.Fatalf("without a model: %q %v", out, err)
	}
}

func TestForkGivesTheConversation(t *testing.T) {
	worker := fake.New(fake.Reply("done"))
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: worker}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	reg, err := agent.NewRegistry(crew.WorkerTools()...)
	if err != nil {
		t.Fatal(err)
	}
	parent := fake.New(fake.Reply("noted"), fake.Call("w", `{"task":"go on","fork":true}`), fake.Reply("ok"))
	a, err := agent.New(agent.Config{Provider: parent, Tools: reg})
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation()
	for _, in := range []string{"the code word is plum", "hand it on"} {
		if _, err := a.Run(bg, conv, agent.UserText(in)); err != nil {
			t.Fatal(err)
		}
	}
	reqs := worker.Requests()
	if len(reqs) != 1 {
		t.Fatalf("worker requests %d", len(reqs))
	}
	checkFork(t, reqs[0].Messages)
}

// checkFork: the worker saw the talk, valid, without the parent's calls,
// its task last.
func checkFork(t *testing.T, msgs []agent.Message) {
	t.Helper()
	if err := agent.ValidateHistory(msgs); err != nil {
		t.Fatalf("the forked history is not valid: %v", err)
	}
	var said []string
	for _, m := range msgs {
		said = append(said, string(m.Role)+":"+m.Text())
		if len(m.Calls) > 0 {
			t.Fatalf("a call in the fork: %+v", m)
		}
	}
	got := strings.Join(said, "|")
	if !strings.Contains(got, "plum") || !strings.HasSuffix(got, "user:go on") {
		t.Fatalf("the fork: %s", got)
	}
}

// A worker with a model of its own (another agent) runs on it, made when
// it works, with its own rules.
func TestWorkerOfItsOwnModel(t *testing.T) {
	own := fake.New(fake.Reply("mine"))
	made := 0
	crew, err := NewCrew(Team{
		Config:  agent.Config{Provider: fake.New(fake.Reply("team")), Instructions: "the parent's rules"},
		Workers: []Worker{{Name: "sales", Description: "s", Model: "p:own", Instructions: "the agent's rules"}},
		Model: func(_ context.Context, name string) (agent.Provider, error) {
			made++
			return own, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	if made != 0 {
		t.Fatal("the model was made before any work")
	}
	out, err := crew.call(bg, taskIn{Worker: "sales", Task: "x"})
	if err != nil || !strings.Contains(out, "mine") {
		t.Fatalf("on its own model: %q %v", out, err)
	}
	if sys := own.Requests()[0].System; !strings.Contains(sys, "the agent's rules") || strings.Contains(sys, "the parent's rules") {
		t.Fatalf("its rules: %q", sys)
	}
	if _, err := NewCrew(Team{Workers: []Worker{{Name: "x", Description: "x", Model: "p:m"}}}); err == nil {
		t.Fatal("a model named and none made: accepted")
	}
}

// model and fork are for a new task; a fork needs a conversation.
func TestModelAndForkOnlyForANewTask(t *testing.T) {
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: fake.New(fake.Reply("a"), fake.Reply("b"))}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	if _, err := crew.call(bg, taskIn{Worker: "w", Task: "x"}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []taskIn{{ContinueTask: 1, Task: "y", Fork: true}, {ContinueTask: 1, Task: "y", Model: "m"}, {Worker: "w", Task: "y", Fork: true}} {
		if _, err := crew.call(bg, in); !errors.HasCode(err, agent.ErrToolInput) {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

// With no model to name, the tools ask for none: one asked made the model
// invent a name (24/12).
func TestNoModelAskedWithNoneToName(t *testing.T) {
	for _, models := range [][]string{nil, {"p:cheap"}} {
		crew, err := NewCrew(Team{
			Workers: []Worker{{Name: "w", Description: "x", Instructions: "x", Provider: fake.New()}},
			Models:  models,
			Model:   func(context.Context, string) (agent.Provider, error) { return fake.New(), nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range append(crew.WorkerTools(), crew.Tool()) {
			if s := tool.Spec(); strings.Contains(string(s.InputSchema), `"model"`) != (models != nil) || !strings.Contains(string(s.InputSchema), `"continue_task"`) {
				t.Errorf("%s with %v: %s", s.Name, models, s.InputSchema)
			}
		}
	}
}
