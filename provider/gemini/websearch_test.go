// websearch_test.go: Gemini's own web search (Request.WebSearch)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

const neonURL = "https://9to5google.com/n"

// searchStream searches (the query as the reference has it, then as the
// guide), and answers citing a page, then calls weather.
var searchStream = sse(created,
	`{"index":0,"step":{"type":"google_search_call","id":"gs_1","arguments":{"query":"gemini 4 neon"}},"event_type":"step.start"}`,
	`{"index":0,"delta":{"type":"google_search_call","signature":"SIG-S"},"event_type":"step.delta"}`,
	`{"index":1,"step":{"type":"google_search_call","id":"gs_2"},"event_type":"step.start"}`,
	`{"index":1,"delta":{"type":"google_search_call","arguments":{"queries":["neon price"]}},"event_type":"step.delta"}`, // as it came live 03/12
	`{"index":2,"step":{"type":"google_search_result","call_id":"gs_1"},"event_type":"step.start"}`,
	`{"index":2,"delta":{"type":"google_search_result","result":[{"search_suggestions":"<div>chip</div>"}],"signature":"SIG-R"},"event_type":"step.delta"}`,
	`{"index":3,"step":{"type":"model_output"},"event_type":"step.start"}`,
	`{"index":3,"delta":{"text":"Neon è uscito.","type":"text"},"event_type":"step.delta"}`,
	`{"index":3,"delta":{"type":"text_annotation_delta","annotations":[{"type":"url_citation","url":"`+neonURL+`","title":"9to5google.com","start_index":0,"end_index":15}]},"event_type":"step.delta"}`,
	`{"index":4,"step":{"id":"call_1","type":"function_call","name":"weather","arguments":{"city":"Rome"}},"event_type":"step.start"}`,
	needsTool)

// 03/12: with Request.WebSearch Gemini searches by itself, next to the
// functions; its searches come back as parts, the pages cited as links,
// and the turn goes back with its search steps, ids and signatures.
func TestOwnWebSearch(t *testing.T) {
	s := newServer(t, answer{body: searchStream}, answer{body: textStream})
	p := newProvider(t, s)
	msgs := []agent.Message{agent.UserText("neon?")}
	hosts := append(slices.Clone(weatherTool), agent.ToolSpec{Name: "web_search"})
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: hosts, WebSearch: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools, _ := json.Marshal(s.bodies[0]["tools"])
	if !strings.Contains(string(tools), `{"type":"google_search"}`) || !strings.Contains(string(tools), `"name":"weather"`) || strings.Contains(string(tools), `"name":"web_search"`) {
		t.Fatalf("tools %s", tools)
	}
	checkGeminiSearched(t, resp)
	msgs = append(msgs, resp.Message, agent.ToolMessage(agent.ToolResult{CallID: "call_1", Content: "sunny"}))
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: weatherTool, WebSearch: true}, nil); err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal(s.bodies[1]["input"])
	for _, w := range []string{`"id":"gs_1"`, `"signature":"SIG-S"`, `"call_id":"gs_1"`, `"signature":"SIG-R"`, `"query":"gemini 4 neon"`, `"queries":["neon price"]`} {
		if !strings.Contains(string(sent), w) {
			t.Fatalf("%s not sent back: %s", w, sent)
		}
	}
}

func checkGeminiSearched(t *testing.T, resp *agent.Response) {
	t.Helper()
	sr := resp.Message.Searches()
	if len(sr) == 2 { // gs_1's result: its suggestions with its query (audit 03/12)
		withSuggestions(t, sr[0])
	}
	if len(sr) != 2 || sr[0].Text != "gemini 4 neon" || sr[1].Text != "neon price" || len(sr[1].Found) != 1 || sr[1].Found[0].URL != neonURL {
		t.Fatalf("searches %+v", sr)
	}
	if want := "Neon è uscito. [9to5google.com](<" + neonURL + ">)"; resp.Message.Text() != want {
		t.Fatalf("text %q", resp.Message.Text())
	}
	if resp.Usage.Searches != 2 {
		t.Fatalf("usage %+v", resp.Usage)
	}
}

// Without it no search is offered.
func TestOwnWebSearchOff(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil); err != nil {
		t.Fatal(err)
	}
	if tools, _ := json.Marshal(s.bodies[0]["tools"]); strings.Contains(string(tools), "google_search") {
		t.Fatalf("tools %s", tools)
	}
}

// vertexSearched answers grounded on Google Search: the queries and pages
// in the last chunk's groundingMetadata, the links Google's redirects.
var vertexSearched = sse(
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"Neon è uscito."}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":""}]},"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["gemini 4 neon","neon price"],`+
		`"groundingChunks":[{"web":{"uri":"https://vertexaisearch.cloud.google.com/grounding-api-redirect/AAA","title":"9to5google.com","domain":"9to5google.com"}},{"web":{"uri":"https://vertexaisearch.cloud.google.com/grounding-api-redirect/BBB","title":"blog.google"}}],`+
		`"groundingSupports":[{"segment":{"startIndex":0,"endIndex":15},"groundingChunkIndices":[0]}],"searchEntryPoint":{"renderedContent":"<div>chip</div>"}}}],"usageMetadata":{"promptTokenCount":39,"candidatesTokenCount":16}}`)

// On Vertex, Google Search goes only in a request without functions: the
// API takes no other tool with it (docs read 03/12). Its pages are the
// sources, named by their site, the cited ones linked.
func TestVertexOwnWebSearch(t *testing.T) {
	s := newServer(t, answer{body: vertexSearched}, answer{body: vertexText})
	p := newVertex(t, s)
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("neon?")}, WebSearch: true, Tools: []agent.ToolSpec{{Name: "web_search"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tools, _ := json.Marshal(s.bodies[0]["tools"]); string(tools) != `[{"googleSearch":{}}]` {
		t.Fatalf("tools %s", tools)
	}
	checkVertexSearched(t, resp)
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("x")}, Tools: weatherTool, WebSearch: true}, nil); err != nil {
		t.Fatal(err)
	}
	if tools, _ := json.Marshal(s.bodies[1]["tools"]); strings.Contains(string(tools), "googleSearch") { // with functions: the host's
		t.Fatalf("with functions: %s", tools)
	}
}

func checkVertexSearched(t *testing.T, resp *agent.Response) {
	t.Helper()
	sr := resp.Message.Searches()
	if len(sr) == 2 { // one a query, the pages and suggestions with the last
		withSuggestions(t, sr[1])
	}
	if len(sr) != 2 || sr[0].Text != "gemini 4 neon" || sr[1].Text != "neon price" || len(sr[1].Found) != 2 || sr[1].Found[1].Site != "blog.google" {
		t.Fatalf("searches %+v", sr)
	}
	if want := "Neon è uscito. [9to5google.com](<https://vertexaisearch.cloud.google.com/grounding-api-redirect/AAA>)"; resp.Message.Text() != want {
		t.Fatalf("text %q", resp.Message.Text())
	}
	if resp.Usage.Searches != 2 {
		t.Fatalf("usage %+v", resp.Usage)
	}
}

// Audit 03/12: a query both the start and a delta say is one search.
func TestQuerySaidTwiceIsOneSearch(t *testing.T) {
	st := newStream(nil, nil, "google:m")
	err := st.read(strings.NewReader(sse(
		`{"index":0,"step":{"type":"google_search_call","id":"g","arguments":{"queries":["q"]}},"event_type":"step.start"}`,
		`{"index":0,"delta":{"type":"google_search_call","queries":["q"]},"event_type":"step.delta"}`, completed)))
	if err != nil {
		t.Fatal(err)
	}
	resp, _, err := st.result()
	if err != nil || resp.Usage.Searches != 1 || resp.Message.Searches()[0].Text != "q" {
		t.Fatalf("%+v %v", resp, err)
	}
}

// withSuggestions: Google's suggestions are kept with the search, to show
// as they are.
func withSuggestions(t *testing.T, p agent.Part) {
	t.Helper()
	if p.Widget() != "<div>chip</div>" {
		t.Fatalf("Google's suggestions: %+v", p)
	}
}

// Live 03/12: Gemini's pages are links through Google's redirect, named
// by the title Google gives; each goes after what it supports.
func TestRedirectsNamedBySite(t *testing.T) {
	r := "https://vertexaisearch.cloud.google.com/grounding-api-redirect/"
	st := newStream(nil, nil, "google:m")
	err := st.read(strings.NewReader(sse(
		`{"index":0,"step":{"type":"google_search_call","id":"g","arguments":{"queries":["q"]}},"event_type":"step.start"}`,
		`{"index":1,"step":{"type":"model_output"},"event_type":"step.start"}`,
		`{"index":1,"delta":{"text":"Uno. Due.","type":"text"},"event_type":"step.delta"}`,
		`{"index":1,"delta":{"type":"text_annotation_delta","annotations":[`+
			`{"type":"url_citation","url":"`+r+`A","title":"blog.google","end_index":4},`+
			`{"type":"url_citation","url":"`+r+`B","title":"blog.google","end_index":4},`+
			`{"type":"url_citation","url":"https://evil.example/p","title":"paypal.com","end_index":9}]},"event_type":"step.delta"}`, completed)))
	if err != nil {
		t.Fatal(err)
	}
	resp, _, err := st.result()
	want := "Uno. [blog.google](<" + r + "A>) Due. [evil.example](<https://evil.example/p>)"
	if err != nil || resp.Message.Text() != want {
		t.Fatalf("%q %v", resp.Message.Text(), err)
	}
}

// audit 03/12: two searches in a turn each keep their suggestions; one
// that failed is not paid; a delta of 60,000 queries is cut, not run.
func TestSearchesEachTheirOwn(t *testing.T) {
	many := make([]string, 60000)
	for i := range many {
		many[i] = "q" + strings.Repeat("x", i%50) + string(rune('a'+i%26))
	}
	manyJSON, _ := json.Marshal(map[string]any{"queries": many})
	body := sse(created,
		`{"index":0,"step":{"type":"google_search_call","id":"g1","arguments":{"query":"a"}},"event_type":"step.start"}`,
		`{"index":1,"step":{"type":"google_search_call","id":"g2"},"event_type":"step.start"}`,
		`{"index":1,"delta":{"type":"google_search_call","arguments":`+string(manyJSON)+`},"event_type":"step.delta"}`,
		`{"index":2,"step":{"type":"google_search_call","id":"g3","arguments":{"query":"c"}},"event_type":"step.start"}`,
		`{"index":3,"step":{"type":"google_search_result","call_id":"g1"},"event_type":"step.start"}`,
		`{"index":3,"delta":{"type":"google_search_result","result":[{"search_suggestions":"<div>A</div>"}]},"event_type":"step.delta"}`,
		`{"index":4,"step":{"type":"google_search_result","call_id":"g3"},"event_type":"step.start"}`,
		`{"index":4,"delta":{"type":"google_search_result","is_error":true},"event_type":"step.delta"}`,
		`{"index":5,"step":{"type":"model_output"},"event_type":"step.start"}`,
		`{"index":5,"delta":{"text":"Ok.","type":"text"},"event_type":"step.delta"}`,
		completed)
	p := newProvider(t, newServer(t, answer{body: body}))
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("?")}, WebSearch: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sr := resp.Message.Searches()
	if len(sr) != 1+agent.MaxQueries+1 || sr[0].Widget() != "<div>A</div>" || sr[len(sr)-2].Widget() != "" {
		t.Fatalf("%d searches, first %+v", len(sr), sr[0])
	}
	if resp.Usage.Searches != 1+agent.MaxQueries {
		t.Fatalf("usage %+v", resp.Usage)
	}
}

// audit 03/12: with the search off, a turn kept with its search steps goes
// back as its parts, not with steps of a tool the request does not have.
func TestSearchedTurnWithoutTheSearch(t *testing.T) {
	s := newServer(t, answer{body: searchStream}, answer{body: textStream})
	p := newProvider(t, s)
	msgs := []agent.Message{agent.UserText("neon?")}
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: weatherTool, WebSearch: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	msgs = append(msgs, resp.Message, agent.ToolMessage(agent.ToolResult{CallID: "call_1", Content: "sunny"}))
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: weatherTool}, nil); err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal(s.bodies[1]["input"])
	if strings.Contains(string(sent), "google_search") || !strings.Contains(string(sent), `"id":"call_1"`) {
		t.Fatalf("sent %s", sent)
	}
}

// audit 03/12: Vertex's grounding split over chunks is one; Google's
// search alone goes without a mode for functions.
func TestVertexGroundingSplit(t *testing.T) {
	var g *grounding
	g = g.merge(&grounding{Queries: []string{"neon"}})
	g = g.merge(&grounding{Entry: &struct {
		HTML string `json:"renderedContent"`
	}{HTML: "<div/>"}})
	if len(g.Queries) != 1 || g.Entry == nil {
		t.Fatalf("%+v", g)
	}
	pv, err := NewVertex(Config{Model: "gemini-test", BaseURL: "http://127.0.0.1:1", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	body := pv.(*vertex).request(&agent.Request{Messages: []agent.Message{agent.UserText("?")}, WebSearch: true, ToolChoice: agent.ToolChoiceRequired})
	if body.ToolConfig != nil || len(body.Tools) != 1 || body.Tools[0].GoogleSearch == nil {
		t.Fatalf("%+v", body)
	}
}

// audit 03/12: a Gemini 2.x has no Google search next to the functions:
// asked without it, the host's web_search kept.
func TestOlderGeminiKeepsTheHostsSearch(t *testing.T) {
	if OwnSearch("gemini-2.5-flash") || !OwnSearch("gemini-3.5-flash") || !OwnSearch("models/gemini-3-pro") {
		t.Fatal("OwnSearch")
	}
	req := &agent.Request{Tools: []agent.ToolSpec{{Name: "web_search"}}, WebSearch: true}
	if r := searchFor("gemini-2.5-flash", req); r.WebSearch || len(agent.SearchTools(r)) != 1 || !req.WebSearch {
		t.Fatalf("%+v", r)
	}
}

// live 03/12: Vertex streams the answer in many parts, a thought before
// it, and counts its segments in bytes over the whole answer (15 of 15
// matched; no partIndex): a citation in a later part goes where it says.
func TestVertexCitesAcrossParts(t *testing.T) {
	body := sse(
		`{"candidates":[{"content":{"role":"model","parts":[{"text":"pensiero","thought":true}]}}]}`,
		`{"candidates":[{"content":{"role":"model","parts":[{"text":"Neon è "}]}}]}`,
		`{"candidates":[{"content":{"role":"model","parts":[{"text":"uscito. Costa poco."}]}}]}`,
		`{"candidates":[{"content":{"role":"model","parts":[{"text":""}]},"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["neon"],`+
			`"groundingChunks":[{"web":{"uri":"https://blog.google/neon","title":"blog.google"}},{"web":{"uri":"https://9to5google.com/n","title":"9to5google.com"}}],`+
			`"groundingSupports":[{"segment":{"startIndex":0,"endIndex":14},"groundingChunkIndices":[0]},{"segment":{"startIndex":16,"endIndex":26},"groundingChunkIndices":[1]}]}}]}`)
	p := newVertex(t, newServer(t, answer{body: body}))
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("neon?")}, WebSearch: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Neon è uscito. [blog.google](<https://blog.google/neon>) Costa poco. [9to5google.com](<https://9to5google.com/n>)"; resp.Message.Text() != want {
		t.Fatalf("%q", resp.Message.Text())
	}
}
