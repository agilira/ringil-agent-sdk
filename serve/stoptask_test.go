// stoptask_test.go: the person stops one worker of a run
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// stuck is a worker's model that answers only when its call ends.
type stuck struct{}

func (stuck) Info() agent.ModelInfo { return agent.ModelInfo{Name: "stuck"} }
func (stuck) Generate(ctx context.Context, _ *agent.Request, _ agent.TextSink) (*agent.Response, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestStopOneWorkerTheRunGoesOn(t *testing.T) {
	p := Profile{Name: "default", New: func(context.Context) (Instance, error) {
		crew, err := delegate.NewCrew(delegate.Team{Workers: []delegate.Worker{{Name: "w", Description: "w", Provider: stuck{}}}})
		if err != nil {
			return Instance{}, err
		}
		reg, err := agent.NewRegistry(crew.WorkerTools()...)
		if err != nil {
			return Instance{}, err
		}
		parent := fake.New(fake.Call("w", `{"task":"look","background":true}`), fake.Reply("waiting"), fake.Reply("it was stopped"))
		a, err := agent.New(agent.Config{Provider: parent, Tools: reg})
		return Instance{Agent: a, Crew: crew}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}})
	run := a.start(`{"profile":"default","input":"x"}`)
	if code, _ := a.do("POST", "/v1/runs/"+run.ID+"/tasks/nine/stop", ""); code != 400 {
		t.Fatalf("a task that is not a number: %d", code)
	}
	stopWhenRunning(t, a, run.ID)
	if done := a.until(run.ID, over); done.State != Completed || done.Text != "it was stopped" {
		t.Fatalf("the run after a worker was stopped: %+v", done)
	}
	if code, _ := a.do("POST", "/v1/runs/"+run.ID+"/tasks/1/stop", ""); code != 404 {
		t.Fatalf("a task no longer running: %d", code)
	}
	workerSeen(t, a, run.ID)
}

// workerSeen: the run's stream tells the worker's start and its end,
// stopped, with its task and the call that started it.
func workerSeen(t *testing.T, a *api, run string) {
	t.Helper()
	_, body := a.do("GET", "/v1/runs/"+run+"/events", "")
	seen := map[string]bool{}
	for _, ev := range workerEvents(body) {
		if ev.Kind == "failed" && ev.Error != nil && ev.Error.Code == "CANCELLED" {
			seen["stopped"] = true
		}
		seen[ev.Kind] = true
	}
	if !seen["started"] || !seen["stopped"] {
		t.Fatalf("the worker in the stream: %v\n%s", seen, body)
	}
}

// workerEvents are the events of task 1 of worker w in an event stream.
func workerEvents(body string) []wireEvent {
	var out []wireEvent
	for _, line := range strings.Split(body, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var ev wireEvent
		if json.Unmarshal([]byte(data), &ev) == nil && ev.Task == 1 && ev.Worker == "w" && ev.ParentCall != "" {
			out = append(out, ev)
		}
	}
	return out
}

// stopWhenRunning stops task 1 of the run as soon as it runs.
func stopWhenRunning(t *testing.T, a *api, run string) {
	t.Helper()
	eventually.True(t, "the worker was never there to stop", func() bool {
		code, _ := a.do("POST", "/v1/runs/"+run+"/tasks/1/stop", "")
		if code != 202 && code != 404 {
			t.Fatalf("stop: %d", code)
		}
		return code == 202
	})
}
