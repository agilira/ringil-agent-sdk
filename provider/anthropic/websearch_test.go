// websearch_test.go: Claude's own web search (Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package anthropic

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

const neonURL = "https://9to5google.com/2026/11/18/gemini-4-neon/"

// searched is an answer where Claude searched, read the pages and cited
// one in its text, as the API sends it.
func searched() map[string]any {
	return map[string]any{"content": []any{
		map[string]any{"type": "server_tool_use", "id": "srvtoolu_1", "name": "web_search", "input": json.RawMessage(`{"query":"gemini 4 neon"}`)},
		map[string]any{"type": "web_search_tool_result", "tool_use_id": "srvtoolu_1", "content": []any{
			map[string]any{"type": "web_search_result", "url": neonURL, "title": "Gemini 4 Neon", "encrypted_content": "enc", "page_age": "1 day"},
			map[string]any{"type": "web_search_result", "url": "https://blog.google/neon", "title": "Introducing Neon", "encrypted_content": "enc2", "page_age": "2 days"},
		}},
		map[string]any{"type": "text", "text": "Neon è uscito.", "citations": []any{
			map[string]any{"type": "web_search_result_location", "url": neonURL, "title": "Gemini 4 Neon", "cited_text": "Neon is out", "encrypted_index": "ei"},
		}},
		map[string]any{"type": "text", "text": " Costa 3 dollari."},
	}, "stop_reason": "end_turn", "searches": 1}
}

// 03/12: with Request.WebSearch Claude searches by itself; its search
// comes back as a part, its sources as links after the text they support.
func TestOwnWebSearch(t *testing.T) {
	for _, streamed := range []bool{false, true} {
		f, url := newFake(t, searched())
		p := open(t, url, Config{})
		req := ask("novità su gemini 4 neon?")
		req.WebSearch = true
		req.Tools = []agent.ToolSpec{{Name: "web_search", Description: "the host's"}}
		var sink agent.TextSink
		if streamed {
			sink = func(string) error { return nil }
		}
		got, err := p.Generate(t.Context(), req, sink)
		if err != nil {
			t.Fatal(err)
		}
		tools, _ := json.Marshal(f.body(0)["tools"])
		if !has(string(tools), `"type":"web_search_20250305"`, `"name":"web_search"`, `"max_uses":5`) || strings.Contains(string(tools), "the host's") {
			t.Fatalf("tools %s", tools)
		}
		checkSearched(t, got, streamed)
	}
}

func checkSearched(t *testing.T, got *agent.Response, streamed bool) {
	t.Helper()
	s := got.Message.Searches()
	if len(s) != 1 || s[0].Text != "gemini 4 neon" || len(s[0].Found) != 2 || s[0].Found[0].URL != neonURL || s[0].Found[0].Title != "Gemini 4 Neon" {
		t.Fatalf("streamed %v: searches %+v", streamed, s)
	}
	if got.Usage.Searches != 1 {
		t.Fatalf("streamed %v: usage %+v", streamed, got.Usage)
	}
	if want := "Neon è uscito. [9to5google.com](<" + neonURL + ">) Costa 3 dollari."; got.Message.Text() != want {
		t.Fatalf("streamed %v: text %q", streamed, got.Message.Text())
	}
}

// Without it, no search is offered; a search kept in the conversation is
// not sent back (its text carries the sources).
func TestOwnWebSearchOff(t *testing.T) {
	f, url := newFake(t, text("ok"))
	p := open(t, url, Config{})
	req := ask("x")
	req.Messages = append(req.Messages,
		agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{agent.SearchPart("q", []agent.Page{{URL: neonURL}}), {Type: agent.PartText, Text: "a"}}},
		agent.UserText("y"))
	if _, err := p.Generate(t.Context(), req, nil); err != nil {
		t.Fatal(err)
	}
	tools, _ := json.Marshal(f.body(0)["tools"])
	if strings.Contains(string(tools), "web_search") || strings.Contains(f.sent(0), neonURL) {
		t.Fatalf("tools %s, sent %s", tools, f.sent(0))
	}
}

// A search that failed (too many requests, a query refused) is kept with
// no page; the answer goes on.
func TestOwnWebSearchFailed(t *testing.T) {
	_, url := newFake(t, map[string]any{"content": []any{
		map[string]any{"type": "server_tool_use", "id": "srvtoolu_1", "name": "web_search", "input": json.RawMessage(`{"query":"q"}`)},
		map[string]any{"type": "web_search_tool_result", "tool_use_id": "srvtoolu_1", "content": map[string]any{"type": "web_search_tool_result_error", "error_code": "max_uses_exceeded"}},
		map[string]any{"type": "text", "text": "Non ho trovato."},
	}, "stop_reason": "end_turn"})
	p := open(t, url, Config{})
	req := ask("x")
	req.WebSearch = true
	got, err := p.Generate(t.Context(), req, nil)
	if s := got.Message.Searches(); err != nil || len(s) != 1 || len(s[0].Found) != 0 || got.Message.Text() != "Non ho trovato." {
		t.Fatalf("%+v %v", got, err)
	}
}

// A long search pauses the turn: the paused answer goes back as it came,
// and the next one goes on from it; the two are one answer (docs read
// 03/12).
func TestPausedTurnGoesOn(t *testing.T) {
	s := searched()["content"].([]any)
	f, url := newFake(t,
		map[string]any{"content": s[:2], "stop_reason": "pause_turn"},
		map[string]any{"content": s[2:], "stop_reason": "end_turn"})
	p := open(t, url, Config{})
	req := ask("neon?")
	req.WebSearch = true
	got, err := p.Generate(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !has(f.sent(1), `"role":"assistant"`, `"type":"server_tool_use"`, `"encrypted_content":"enc"`) {
		t.Fatalf("not sent back: %s", f.sent(1))
	}
	if sr := got.Message.Searches(); len(sr) != 1 || len(sr[0].Found) != 2 || !strings.HasPrefix(got.Message.Text(), "Neon è uscito. [9to5google.com]") {
		t.Fatalf("%+v", got.Message)
	}
	if got.Usage.Output != 10 || got.Stop != agent.StopEnd {
		t.Fatalf("usage %+v stop %v", got.Usage, got.Stop)
	}
}

// Audit 03/12: a search called with the host's tools, in the same group,
// does not run and has no result: it is left out of the answer and of the
// turn that goes back, so a message after the results is not refused.
func TestSearchThatDidNotRunIsLeftOut(t *testing.T) {
	f, url := newFake(t, map[string]any{"content": []any{
		map[string]any{"type": "thinking", "thinking": "both", "signature": "SIG"},
		map[string]any{"type": "server_tool_use", "id": "srvtoolu_9", "name": "web_search", "input": json.RawMessage(`{"query":"q"}`)},
		map[string]any{"type": "tool_use", "id": "toolu_1", "name": "read", "input": json.RawMessage(`{}`)},
	}, "stop_reason": "tool_use"}, text("ok"))
	p := open(t, url, Config{})
	req := ask("x")
	req.WebSearch = true
	got, err := p.Generate(t.Context(), req, nil)
	if err != nil || len(got.Message.Searches()) != 0 || len(got.Message.Calls) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	req.Messages = append(req.Messages, got.Message, agent.ToolMessage(agent.ToolResult{CallID: "toolu_1", Content: "r"}), agent.UserText("and?"))
	if _, err := p.Generate(t.Context(), req, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.sent(1), "srvtoolu_9") || !strings.Contains(f.sent(1), `"signature":"SIG"`) {
		t.Fatalf("sent %s", f.sent(1))
	}
}

// Audit 03/12: an answer still paused after the pauses allowed is cut
// short, not taken as whole.
func TestPausedTooOftenIsCutShort(t *testing.T) {
	paused := func(s string) map[string]any {
		a := text(s)
		a["stop_reason"] = "pause_turn"
		return a
	}
	f, url := newFake(t, paused("a"), paused("b"), paused("c"), paused("d"), paused("e"), text("never"))
	got, err := open(t, url, Config{}).Generate(t.Context(), ask("?"), nil)
	if err != nil || got.Stop != agent.StopPaused || got.Message.Text() != "abcde" {
		t.Fatalf("%+v %v", got, err)
	}
	// audit 03/12: the parts so far go back as one turn of the model's
	var msgs []map[string]any
	raw, _ := json.Marshal(f.bodies[2]["messages"])
	_ = json.Unmarshal(raw, &msgs)
	if len(msgs) != 2 || msgs[1]["role"] != "assistant" || !strings.Contains(string(raw), `"text":"a"`) || !strings.Contains(string(raw), `"text":"b"`) {
		t.Fatalf("third request %s", raw)
	}
}

// Audit 03/12: a turn with Claude's own searches goes back as made only
// with its search on; without, from its parts, the search left out.
func TestSearchedTurnWithoutTheSearch(t *testing.T) {
	answer := searched()
	answer["content"] = append([]any{map[string]any{"type": "thinking", "thinking": "t", "signature": "SIG"}}, answer["content"].([]any)...)
	answer["content"] = append(answer["content"].([]any), map[string]any{"type": "tool_use", "id": "toolu_1", "name": "read", "input": json.RawMessage(`{}`)})
	answer["stop_reason"] = "tool_use"
	f, url := newFake(t, answer, text("ok"), text("ok"))
	p := open(t, url, Config{})
	req := ask("x")
	req.WebSearch = true
	got, err := p.Generate(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Messages = append(req.Messages, got.Message, agent.ToolMessage(agent.ToolResult{CallID: "toolu_1", Content: "r"}))
	for i, on := range []bool{true, false} {
		req.WebSearch = on
		if _, err := p.Generate(t.Context(), req, nil); err != nil {
			t.Fatal(err)
		}
		if sent := f.sent(i + 1); strings.Contains(sent, "srvtoolu_1") != on || !strings.Contains(sent, `"signature":"SIG"`) {
			t.Fatalf("search %v: sent %s", on, sent)
		}
	}
}

// audit 03/12: an answer asked again without the forcing that then pauses
// goes on without it, not with the forcing the model refused.
func TestPausedAfterTheForcingRefused(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(data))
		switch {
		case strings.Contains(string(data), `"tool_choice":{"type":"any"}`):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"tool_choice: not supported for this model."}}`)
		case len(bodies) == 2:
			a := text("a")
			a["stop_reason"] = "pause_turn"
			writeStream(w, message(a))
		default:
			writeStream(w, message(thinkingThenCall("s", "toolu_1", "lookup", `{"word":"a"}`)))
		}
	}))
	t.Cleanup(srv.Close)
	req := &agent.Request{Messages: []agent.Message{agent.UserText("cerca")}, Tools: []agent.ToolSpec{lookup}, ToolChoice: agent.ToolChoiceRequired}
	got, err := open(t, srv.URL, Config{}).Generate(t.Context(), req, nil)
	if err != nil || got.Stop != agent.StopToolUse || len(bodies) != 3 || strings.Contains(bodies[2], `"type":"any"`) {
		t.Fatalf("%+v %v, %d requests", got, err, len(bodies))
	}
}
