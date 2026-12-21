// responses_test.go: OpenAI's own API in its Responses API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// api.openai.com is spoken in the Responses API; another server keeps
// chat completions.
func TestResponsesForOpenAIOnly(t *testing.T) {
	p := mustNew(t, Config{BaseURL: "https://api.openai.com/v1", Model: "m"})
	if !p.cfg.Responses || p.endpoint != "https://api.openai.com/v1/responses" {
		t.Fatalf("%v %s", p.cfg.Responses, p.endpoint)
	}
	p = mustNew(t, Config{BaseURL: "https://openrouter.ai/api/v1", Model: "m"})
	if p.cfg.Responses || p.endpoint != "https://openrouter.ai/api/v1/chat/completions" {
		t.Fatalf("%v %s", p.cfg.Responses, p.endpoint)
	}
	// a model that hears stays in the Responses API, which takes its sound
	// (GPT-6.3 Astra, 21/12): the formats go to it
	p = mustNew(t, Config{BaseURL: "https://api.openai.com/v1", Model: "gpt-6.3-astra", Audio: []string{"wav", "mp3"}})
	if !p.cfg.Responses || p.endpoint != "https://api.openai.com/v1/responses" || !slices.Equal(p.responsesOptions().Audio, []string{"wav", "mp3"}) {
		t.Fatalf("%v %s %v", p.cfg.Responses, p.endpoint, p.responsesOptions().Audio)
	}
}

func sseLines(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("data: ")
		b.WriteString(e)
		b.WriteString("\n\n")
	}
	return b.String()
}

// 06/12: GPT-6 Luna takes tools beside a reasoning effort only here. The
// effort, the tools and the encrypted thinking go; the answer, its
// calls, its thinking and the usage come back.
func TestResponsesToolsWithReasoning(t *testing.T) {
	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, sseLines(
			`{"type":"response.output_item.done","item":{"type":"reasoning","encrypted_content":"enc","summary":[]}}`,
			`{"type":"response.output_item.done","item":{"type":"function_call","call_id":"c1","name":"read","arguments":"{\"p\":1}"}}`,
			`{"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3,"input_tokens_details":{"cached_tokens":4}}}}`))
	}))
	t.Cleanup(srv.Close)
	p := mustNew(t, Config{BaseURL: srv.URL + "/v1", Model: "m", APIKey: "k", Responses: true, Reasons: true, ReasoningEffort: "high", MaxTokens: 99})
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x")}, Tools: []agent.ToolSpec{{Name: "read"}}}
	resp, err := p.Generate(context.Background(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkResponsesBody(t, path, body)
	if len(resp.Message.Calls) != 1 || resp.Stop != agent.StopToolUse || resp.Usage.Input != 10 || resp.Usage.CacheRead != 4 {
		t.Fatalf("%+v", resp)
	}
	if rs := resp.Message.Reasoning("openai:m"); len(rs) != 1 || rs[0].Signature != "enc" {
		t.Fatalf("%+v", resp.Message.Parts)
	}
}

// The text streams to the sink as it comes.
func TestResponsesStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, sseLines(`{"type":"response.output_text.delta","delta":"ci"}`, `{"type":"response.output_text.delta","delta":"ao"}`,
			`{"type":"response.completed","response":{}}`))
	}))
	t.Cleanup(srv.Close)
	p := mustNew(t, Config{BaseURL: srv.URL + "/v1", Model: "m", Responses: true})
	var got strings.Builder
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("x")}}, func(s string) error { got.WriteString(s); return nil })
	if err != nil || got.String() != "ciao" || resp.Message.Text() != "ciao" {
		t.Fatalf("%v %q %+v", err, got.String(), resp)
	}
}

// A refusal says why, in the provider's words.
func TestResponsesRefusalSaysWhy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"Unsupported parameter: 'temperature'.","type":"invalid_request_error"}}`)
	}))
	t.Cleanup(srv.Close)
	p := mustNew(t, Config{BaseURL: srv.URL + "/v1", Model: "m", Responses: true})
	_, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("x")}}, nil)
	if !errors.HasCode(err, agent.ErrProviderInput) || agent.ProviderSaid(err) != "Unsupported parameter: 'temperature'." {
		t.Fatalf("%v %q", err, agent.ProviderSaid(err))
	}
}

func checkResponsesBody(t *testing.T, path string, body map[string]any) {
	t.Helper()
	r, _ := json.Marshal(body["reasoning"])
	if path != "/v1/responses" || string(r) != `{"effort":"high"}` || body["store"] != false || body["max_output_tokens"] != 99.0 || body["tools"] == nil {
		t.Fatalf("%s %s %v", path, r, body)
	}
	if _, ok := body["reasoning_effort"]; ok {
		t.Fatalf("%v", body)
	}
}

// OpenAI's API searches with the host's tool: with WebSearch its own
// search is not asked, the host's web_search goes as any tool; Extra
// adds its fields but never one the provider writes.
func TestResponsesHostSearchAndExtra(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, sseLines(`{"type":"response.completed","response":{}}`))
	}))
	t.Cleanup(srv.Close)
	p := mustNew(t, Config{BaseURL: srv.URL + "/v1", Model: "m", Responses: true, Extra: map[string]any{"service_tier": "flex", "store": true, "model": "x"}})
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x")}, WebSearch: true, Tools: []agent.ToolSpec{{Name: "web_search"}}}
	if _, err := p.Generate(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	tools, _ := json.Marshal(body["tools"])
	if !strings.Contains(string(tools), `"name":"web_search"`) || strings.Contains(string(tools), "external_web_access") {
		t.Fatalf("%s", tools)
	}
	if body["service_tier"] != "flex" || body["store"] != false || body["model"] != "m" {
		t.Fatalf("%v", body)
	}
}
