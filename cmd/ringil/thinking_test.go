// thinking_test.go: an agent's thinking level
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// Each provider is told the level in its own words.
func TestThinkingInEachProvidersWords(t *testing.T) {
	for _, c := range []struct {
		kind, model, level, want string
		reasons                  bool
	}{
		{providers.Anthropic, "claude-opus-5-5", "max", "max", true},
		{providers.Anthropic, "claude-opus-5-5", "extra", "xhigh", true},
		{providers.Anthropic, "claude-haiku-4-5", "high", "", true},
		{providers.Gemini, "gemini-3.5-flash", "max", "high", true},
		{providers.Vertex, "gemini-3.5-pro", "extra", "high", true},
		{providers.Gemini, "gemini-2.5-pro", "max", "", true},
		{providers.Vertex, "gemini-2.5-flash", "high", "", true},
		{providers.ChatGPT, "gpt-5.6", "extra", "xhigh", true},
		{"openai", "o5", "max", "high", true},
		{"openai", "gpt-4o", "high", "", false},
		{providers.Anthropic, "claude-opus-5-5", "", "", true},
		{providers.Gemini, "gemini-3.5-flash", "auto", "", true},
		{"openai", "o5", "huge", "", true},
	} {
		if got := effortFor(c.kind, c.model, c.level, c.reasons); got != c.want {
			t.Errorf("%s %s %s: %q", c.kind, c.model, c.level, got)
		}
	}
	for _, bad := range []string{"xhigh", "Low", "none"} {
		if checkThinking(bad) == "" {
			t.Errorf("%q taken", bad)
		}
	}
}

// The app sets an agent's level and the main agent's; a level that is
// not one is refused.
func TestAppAgentsThinking(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{}, func(h *harness, srv *serve.Server, call appCall) {
		must(t, call, "PUT", "/v1/settings/profiles/writer", `{"description":"w","thinking":"high"}`, http.StatusNoContent)
		must(t, call, "PUT", "/v1/settings/profiles/default", `{"thinking":"max"}`, http.StatusNoContent)
		must(t, call, "PUT", "/v1/settings/profiles/writer", `{"description":"w","thinking":"huge"}`, http.StatusBadRequest)
		waitFor(t, func() bool { return hasProfile(srv, "writer") })
		var list []ProfileOut
		waitFor(t, func() bool {
			_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/profiles", "", http.StatusOK)), &list)
			return len(list) == 2 && list[0].Thinking == "max" && list[1].Thinking == "high"
		})
		fileHas(t, filepath.Join(h.dir, "ringil", "ringil.yaml"), "thinking: high", "thinking: max")
	})
}

// A model no one chose a level for thinks the least it says it takes, at
// OpenRouter alone; a level chosen is kept (24/12).
func TestTheLeastEffort(t *testing.T) {
	or, err := catalog.ParseOpenRouter([]byte(`{"data":[
		{"id":"a/off","architecture":{"output_modalities":["text"]},"supported_parameters":["reasoning"],"reasoning":{"supported_efforts":["high","low","none"]}},
		{"id":"a/always","architecture":{"output_modalities":["text"]},"supported_parameters":["reasoning"],"reasoning":{"supported_efforts":["max","low"]}},
		{"id":"a/odd","architecture":{"output_modalities":["text"]},"supported_parameters":["reasoning"],"reasoning":true},
		{"id":"a/silent","architecture":{"output_modalities":["text"]},"supported_parameters":["reasoning"]},
		{"id":"a/plain","architecture":{"output_modalities":["text"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	appAPI(t, "models: [openai:m]\n", []fake.Step{}, func(h *harness, _ *serve.Server, _ appCall) {
		h.c.caps = &savedCaps{at: time.Now(), known: catalog.Known{OpenRouter: or}}
		here := providers.Endpoint{Name: "openrouter", Base: "https://openrouter.ai/api/v1"}
		for _, x := range []struct{ base, model, level, want string }{
			{here.Base, "a/off", "", "none"}, {here.Base, "a/always", "", "low"}, {here.Base, "a/silent", "", ""}, {here.Base, "a/odd", "", ""}, {here.Base, "a/plain", "", ""},
			{here.Base, "a/off", "high", "high"}, {here.Base, "a/off", "auto", "none"}, {"https://api.example.com/v1", "a/off", "", ""},
		} {
			if got := h.c.effortAt(providers.Endpoint{Name: here.Name, Base: x.base}, x.model, x.level); got != x.want {
				t.Errorf("%s at %s, %q: %q, want %q", x.model, x.base, x.level, got, x.want)
			}
		}
	})
}
