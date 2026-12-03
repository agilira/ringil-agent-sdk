// websearch_test.go: ChatGPT's own web search (Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package chatgpt

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// 03/12: with Request.WebSearch the model searches by itself (the tool
// Codex sends, live); its searches come back as parts, the pages it cites
// as sources, linked once.
func TestOwnWebSearch(t *testing.T) {
	var body map[string]any
	p, _, _ := backend(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		sse(w,
			`{"type":"response.output_item.done","item":{"type":"web_search_call","id":"ws_1","status":"completed","action":{"type":"search","query":"gemini 4 neon","sources":[{"type":"url","url":"https://blog.google/neon"}]}}}`,
			`{"type":"response.output_item.done","item":{"type":"web_search_call","id":"ws_2","status":"completed","action":{"type":"open_page","url":"https://9to5google.com/n"}}}`,
			`{"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"Neon è uscito ([9to5google.com](https://9to5google.com/n?utm_source=openai)). Costa 3 dollari.","annotations":[`+
				`{"type":"url_citation","url":"https://9to5google.com/n?utm_source=openai","title":"Neon","start_index":15,"end_index":70},`+
				`{"type":"url_citation","url":"https://blog.google/neon","title":"Introducing Neon","start_index":71,"end_index":90}]}]}}`,
			completed)
	})
	req := &agent.Request{Messages: []agent.Message{agent.UserText("neon?")}, WebSearch: true, Tools: []agent.ToolSpec{{Name: "web_search"}}}
	resp, err := p.Generate(bg, req, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools, _ := json.Marshal(body["tools"])
	if string(tools) != `[{"external_web_access":true,"type":"web_search"}]` { // its own, not the host's
		t.Fatalf("tools %s", tools)
	}
	s := resp.Message.Searches()
	if len(s) != 1 || s[0].Text != "gemini 4 neon" || len(s[0].Found) != 2 { // the page with and without OpenAI's tag is one (audit 03/12)
		t.Fatalf("searches %+v", s)
	}
	text := resp.Message.Text()
	if strings.Count(text, "9to5google.com/n?utm_source=openai") != 1 || !strings.HasSuffix(text, "[blog.google](<https://blog.google/neon>)") {
		t.Fatalf("text %q", text)
	}
	if resp.Usage.Searches != 2 { // each call is paid, an open page too
		t.Fatalf("usage %+v", resp.Usage)
	}
}

// Without it no search is offered, and a search kept in the conversation
// is not sent back.
func TestOwnWebSearchOff(t *testing.T) {
	var body map[string]any
	p, _, _ := backend(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		sse(w, completed)
	})
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x"),
		{Role: agent.RoleAssistant, Parts: []agent.Part{agent.SearchPart("q", []agent.Page{{URL: "https://a.example"}}), {Type: agent.PartText, Text: "a"}}},
		agent.UserText("y")}}
	if _, err := p.Generate(bg, req, nil); err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal(body)
	if strings.Contains(string(sent), "web_search") || strings.Contains(string(sent), "a.example") {
		t.Fatalf("%s", sent)
	}
}
