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

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// Each provider is told the level in its own words.
func TestThinkingInEachProvidersWords(t *testing.T) {
	for _, c := range []struct {
		kind, model, level, want string
		reasons                  bool
	}{
		{providerAnthropic, "claude-opus-5-5", "max", "max", true},
		{providerAnthropic, "claude-opus-5-5", "extra", "xhigh", true},
		{providerAnthropic, "claude-haiku-4-5", "high", "", true},
		{providerGemini, "gemini-3.5-flash", "max", "high", true},
		{providerVertex, "gemini-3.5-pro", "extra", "high", true},
		{providerGemini, "gemini-2.5-pro", "max", "", true},
		{providerVertex, "gemini-2.5-flash", "high", "", true},
		{providerChatGPT, "gpt-5.6", "extra", "xhigh", true},
		{"openai", "o5", "max", "high", true},
		{"openai", "gpt-4o", "high", "", false},
		{providerAnthropic, "claude-opus-5-5", "", "", true},
		{providerGemini, "gemini-3.5-flash", "auto", "", true},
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
		must(t, call, "PUT", "/v1/settings/profiles/default", `{"title":"Ringil","thinking":"max"}`, http.StatusNoContent)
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
