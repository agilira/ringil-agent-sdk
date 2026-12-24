// capabilities_test.go: Ringil knows what the app does
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// All that the Canvas makes is known, and the block is said in the owner's
// chat only.
func TestCapabilities(t *testing.T) {
	var kinds []string
	for _, x := range readCapabilities().Canvas {
		kinds = append(kinds, x.Kind)
	}
	if !slices.Equal(kinds, agent.WorkKinds) {
		t.Fatalf("the Canvas makes %q", kinds)
	}
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("ok")}, func(h *harness, srv *serve.Server, _ appCall) {
		says(t, srv, "", "ciao")
		sent := saidJSON(h.script.Requests()[0])
		for _, does := range capabilities() {
			if !strings.Contains(sent, strings.TrimSuffix(strings.TrimPrefix(saidJSON(does), `"`), `"`)) {
				t.Errorf("not told: %s", does)
			}
		}
	})
	if (&cli{}).capabilitiesBlock() != "" {
		t.Error("told out of the app")
	}
}

// The brief: two questions, or the one not answered yet, bare.
func TestProjectQuestions(t *testing.T) {
	for want, q := range map[string]projectQuestions{
		"Fatto\n\n1. A?\n2. B?": {"Fatto", "A?", "B?"},
		"Fatto\n\nB?":           {"Fatto", " ", "B?"},
		"Fatto\n\nA?":           {"Fatto", "A?", ""},
	} {
		if got := q.text(); got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
}
