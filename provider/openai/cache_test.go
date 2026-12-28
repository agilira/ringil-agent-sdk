// cache_test.go: what is marked for the prompt cache
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"net/http"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// The system prompt and the last message are marked, and nothing is for a
// server that was not said to want it (28/12: Claude and Qwen through
// OpenRouter paid the whole prompt again at each step).
func TestCacheMarks(t *testing.T) {
	req := &agent.Request{System: "sys", Messages: []agent.Message{
		agent.UserText("ciao"),
		{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "1", Name: "x"}}},
		{Role: agent.RoleTool, Result: &agent.ToolResult{CallID: "1", Content: "fatto"}},
	}}
	const mark = `"cache_control":{"type":"ephemeral"}`
	for on, want := range map[bool][]int{false: {0, 0, 0}, true: {2, 1, 1}} {
		p := &provider{cfg: Config{Model: "m", CacheMarks: on}}
		body, err := p.encodeWith(req, false, false)
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range []string{mark, `"text":"sys",` + mark, `"text":"fatto",` + mark} {
			if n := strings.Count(string(body), s); n != want[i] {
				t.Errorf("marks on %v: %d of %s in %s", on, n, s, body)
			}
		}
	}
}

// When there is no system prompt, the lone user message at index 0 is still
// marked for the prompt cache.
func TestCacheMarksWithoutSystem(t *testing.T) {
	req := &agent.Request{Messages: []agent.Message{agent.UserText("ciao")}}
	p := &provider{cfg: Config{Model: "m", CacheMarks: true}}
	body, err := p.encodeWith(req, false, false)
	if err != nil {
		t.Fatal(err)
	}
	const mark = `"cache_control":{"type":"ephemeral"}`
	if n := strings.Count(string(body), mark); n != 1 {
		t.Fatalf("got %d marks, want 1 in %s", n, body)
	}
}

// What has no text is not marked, and nothing breaks.
func TestNoTextNoMark(t *testing.T) {
	empty := []wireMessage{{Role: "system", Content: text("")}, {Role: "tool", Content: text("")}}
	markCache(empty)
	markCache(nil)
	if _, still := empty[1].Content.(*string); !still {
		t.Error("an empty message was marked")
	}
}

// The conversation is named in a header, when there is one.
func TestSessionHeader(t *testing.T) {
	for _, id := range []string{"", "abc"} {
		p := &provider{cfg: Config{Session: id}}
		req, _ := http.NewRequest(http.MethodPost, "https://x.test", nil)
		p.setHeaders(req, "")
		if got := req.Header.Get("X-Session-Id"); got != id {
			t.Errorf("%q, want %q", got, id)
		}
	}
	if validateConfig(Config{Model: "m", Session: strings.Repeat("a", maxSession+1)}) == nil {
		t.Error("a session too long was taken")
	}
}
