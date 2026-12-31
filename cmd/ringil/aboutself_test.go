// aboutself_test.go: what Ringil is told of itself
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"regexp"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/baseprompt"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// madeBy are the makers and the models nothing Ringil reads may name: what
// it does not know it cannot tell (24/12).
var madeBy = regexp.MustCompile(`(?i)\b(?:openai|anthropic|claude|gpt-?[0-9]*|gemini|deepseek|qwen|glm|z\.ai|mistral|llama|grok|openrouter|replicate|flux|kimi|minimax|fake-model)\b`)

// readBy is all a model reads in req, by where it is.
func readBy(req *agent.Request) map[string]string {
	texts := map[string]string{"system": req.System}
	for _, tool := range req.Tools {
		texts[tool.Name] = tool.Description + string(tool.InputSchema)
	}
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			texts["context "+p.Source] += p.Text
		}
	}
	delete(texts, "import_memory") // names the assistants the user comes from
	return texts
}

// (what the first request holds: the tools fetched later are not in it)
func TestNoModelIsNamedToTheModel(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two"), fake.Reply("three")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		overRun(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"who are you?","conversation":"c-who"}`, 201)))
		req := h.script.Requests()[0]
		if len(req.Tools) < 10 || !strings.Contains(req.System, "## About yourself") {
			t.Fatalf("%d tools: the test proves nothing", len(req.Tools))
		}
		texts := readBy(req)
		if m := texts["context host:app-map"]; !strings.Contains(m, `"Library" ("Libreria" in Italian), in the sidebar: `) || !strings.Contains(m, `"General" (`) {
			t.Errorf("the app's pages not told: %q", m)
		}
		for where, text := range texts {
			if at := madeBy.FindStringIndex(text); at != nil {
				t.Errorf("%s names one: …%s…", where, text[max(0, at[0]-60):min(len(text), at[1]+40)])
			}
		}
	})
}

// What it may do alone and what needs a yes is told (Antonio, 24/12).
func TestToldWhatNeedsAYes(t *testing.T) {
	for _, want := range []string{"wait for the user's yes", "The app asks the user for approval", "you choose the most suitable model for each job", "developed by Ringil Technologies", "only what you have the tools for"} {
		if !strings.Contains(baseprompt.Text+commandsTold, want) {
			t.Errorf("%q not in the base prompt", want)
		}
	}
}
