// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package delegate

import (
	"context"
	"encoding/json"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// A worker's run is its own, its first run the turn's: what a turn may
// spend is counted once, whoever spends it.
func TestAWorkersFirstRunIsTheTurns(t *testing.T) {
	var runs, roots []string
	see := agent.NewTool("see", "", func(ctx context.Context, _ struct{}) (string, error) {
		runs, roots = append(runs, agent.RunID(ctx)), append(roots, agent.RootRunID(ctx))
		return "ok", nil
	}, agent.ReadOnly())
	calls := func(id, tool, in string) fake.Step {
		return fake.Step{Calls: []agent.ToolCall{{ID: id, Name: tool, Input: json.RawMessage(in)}}}
	}
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: fake.New(calls("a", "see", "{}"), fake.Reply("seen")), Tools: registryOf(t, see)}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	a, err := agent.New(agent.Config{Provider: fake.New(calls("b", "see", "{}"), calls("c", crew.Tool().Spec().Name, `{"worker":"w","task":"look"}`), fake.Reply("done")), Tools: registryOf(t, see, crew.Tool())})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(t.Context(), nil, agent.UserText("go")); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0] == runs[1] || roots[0] != runs[0] || roots[1] != runs[0] || agent.RootRunID(t.Context()) != "" {
		t.Fatalf("runs %v, first runs %v", runs, roots)
	}
}

func registryOf(t *testing.T, tools ...agent.Tool) agent.Registry {
	t.Helper()
	reg, err := agent.NewRegistry(tools...)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
