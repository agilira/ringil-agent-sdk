// gemini_test.go: the provider against a server that answers as the API
// did when measured (02/12)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// sse is a stream of events, as the API sends them.
func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("event: x\ndata: ")
		b.WriteString(e)
		b.WriteString("\n\n")
	}
	b.WriteString("event: done\ndata: [DONE]\n\n")
	return b.String()
}

const (
	created   = `{"interaction":{"object":"interaction","model":"m"},"event_type":"interaction.created"}`
	completed = `{"interaction":{"status":"completed","usage":{"total_input_tokens":61,"total_cached_tokens":10,"total_output_tokens":28,"total_thought_tokens":5,"total_tool_use_tokens":0}},"event_type":"interaction.completed"}`
	needsTool = `{"interaction":{"status":"requires_action","usage":{"total_input_tokens":61,"total_output_tokens":28}},"event_type":"interaction.completed"}`
)

// textStream answers "Hello there" after a thought.
var textStream = sse(created,
	`{"index":0,"step":{"type":"thought"},"event_type":"step.start"}`,
	`{"index":0,"delta":{"type":"thought_summary","content":{"type":"text","text":"Greeting."}},"event_type":"step.delta"}`,
	`{"index":0,"delta":{"signature":"SIG-A","type":"thought_signature"},"event_type":"step.delta"}`,
	`{"index":0,"event_type":"step.stop"}`,
	`{"index":1,"step":{"type":"model_output"},"event_type":"step.start"}`,
	`{"index":1,"delta":{"text":"Hello","type":"text"},"event_type":"step.delta"}`,
	`{"index":1,"delta":{"text":" there","type":"text"},"event_type":"step.delta"}`,
	`{"index":1,"event_type":"step.stop"}`,
	completed)

// callStream calls weather twice, its arguments in deltas.
var callStream = sse(created,
	`{"index":0,"step":{"type":"thought"},"event_type":"step.start"}`,
	`{"index":0,"delta":{"signature":"SIG-B","type":"thought_signature"},"event_type":"step.delta"}`,
	`{"index":0,"event_type":"step.stop"}`,
	`{"index":1,"step":{"id":"call_1","type":"function_call","name":"weather","arguments":{}},"event_type":"step.start"}`,
	`{"index":1,"delta":{"arguments":"{\"city\":","type":"arguments_delta"},"event_type":"step.delta"}`,
	`{"index":1,"delta":{"arguments":"\"Rome\"}","type":"arguments_delta"},"event_type":"step.delta"}`,
	`{"index":1,"event_type":"step.stop"}`,
	`{"index":2,"step":{"id":"call_2","type":"function_call","name":"weather","arguments":{"city":"Paris"}},"event_type":"step.start"}`,
	`{"index":2,"event_type":"step.stop"}`,
	needsTool)

// server answers each request with the next of answers (status 200 and
// a stream, unless the answer says otherwise), and keeps what it got.
type server struct {
	*httptest.Server
	mu      sync.Mutex
	bodies  []map[string]any
	headers []http.Header
	paths   []string
}

type answer struct {
	status int
	body   string
}

func newServer(t *testing.T, answers ...answer) *server {
	t.Helper()
	s := &server{}
	i := 0
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		s.mu.Lock()
		s.bodies, s.headers, s.paths = append(s.bodies, body), append(s.headers, r.Header.Clone()), append(s.paths, r.URL.Path)
		a := answers[min(i, len(answers)-1)]
		i++
		s.mu.Unlock()
		if a.status != 0 {
			w.WriteHeader(a.status)
		}
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(s.Close)
	return s
}

func newProvider(t *testing.T, s *server) agent.Provider {
	t.Helper()
	p, err := New(Config{Model: "gemini-test", BaseURL: s.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTextStreamsAndThinks(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	var shown strings.Builder
	resp, err := newProvider(t, s).Generate(context.Background(), &agent.Request{System: "be brief", Messages: []agent.Message{agent.UserText("hi")}},
		func(d string) error { shown.WriteString(d); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message.Text() != "Hello there" || shown.String() != "Hello there" || resp.Stop != agent.StopEnd {
		t.Errorf("answer %q, shown %q, stop %s", resp.Message.Text(), shown.String(), resp.Stop)
	}
	r := resp.Message.Reasoning("google:gemini-test@" + s.URL)
	if len(r) != 1 || r[0].Signature != "SIG-A" || r[0].Text != "Greeting." {
		t.Errorf("thinking %+v", resp.Message.Parts)
	}
}

// Usage: the prompt whole with its cached part; the thinking is output.
func TestUsage(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	resp, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil)
	if u := resp.Usage; err != nil || u.Input != 61 || u.Output != 33 || u.CacheRead != 10 {
		t.Errorf("usage %+v %v", u, err)
	}
}

// The request: stateless, the key in its header, no sampling parameters.
func TestRequestShape(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{System: "be brief", Messages: []agent.Message{agent.UserText("hi")}, Temperature: new(0.2)}, nil); err != nil {
		t.Fatal(err)
	}
	b, h := s.bodies[0], s.headers[0]
	if s.paths[0] != "/interactions" || h.Get("x-goog-api-key") != "k" || h.Get("Authorization") != "" {
		t.Errorf("path %s, headers %v", s.paths[0], h)
	}
	want := map[string]any{"store": false, "stream": true, "model": "gemini-test", "system_instruction": "be brief", "temperature": nil}
	for k, v := range want {
		if b[k] != v {
			t.Errorf("%s: %v", k, b[k])
		}
	}
}

var weatherTool = []agent.ToolSpec{{Name: "weather", Description: "Weather", InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`)}}

func TestCallsComeWhole(t *testing.T) {
	s := newServer(t, answer{body: callStream})
	resp, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("weather?")}, Tools: weatherTool, ToolChoice: agent.ToolChoiceRequired}, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := resp.Message.Calls
	if resp.Stop != agent.StopToolUse || len(c) != 2 || c[0].ID != "call_1" || string(c[0].Input) != `{"city":"Rome"}` || string(c[1].Input) != `{"city":"Paris"}` {
		t.Fatalf("calls %+v, stop %s", c, resp.Stop)
	}
	if gc := s.bodies[0]["generation_config"].(map[string]any); gc["tool_choice"] != "any" {
		t.Errorf("required is any: %v", gc)
	}
}

// The turn that called goes back as it came, its thought first; each
// result names its call's tool.
func TestTheTurnGoesBack(t *testing.T) {
	s := newServer(t, answer{body: callStream}, answer{body: textStream})
	p := newProvider(t, s)
	msgs := []agent.Message{agent.UserText("weather in Rome and Paris?")}
	resp, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: weatherTool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	msgs = append(msgs, resp.Message,
		agent.ToolMessage(agent.ToolResult{CallID: "call_1", Content: "sunny"}),
		agent.ToolMessage(agent.ToolResult{CallID: "call_2", Content: "rain", IsError: true}))
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: msgs, Tools: weatherTool}, nil); err != nil {
		t.Fatal(err)
	}
	got := kinds(s.bodies[1]["input"])
	if got != "user_input thought:SIG-B function_call:call_1 function_call:call_2 function_result:call_1:weather function_result:call_2:weather" {
		t.Errorf("second request: %s", got)
	}
}

// kinds sums up steps: their types, and the signature, id or call id
// and name that each has.
func kinds(input any) string {
	var out []string
	for _, raw := range input.([]any) {
		st := raw.(map[string]any)
		k := st["type"].(string)
		for _, f := range []string{"signature", "id", "call_id", "name"} {
			if v, ok := st[f].(string); ok && !(f == "name" && st["type"] == "function_call") {
				k += ":" + v
			}
		}
		out = append(out, k)
	}
	return strings.Join(out, " ")
}

// Calls another model made have no thought of Gemini's: they go with
// the marker that skips the check, or the API refuses the request.
func TestAnotherModelsCallsGoWithTheMarker(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	other := agent.Message{Role: agent.RoleAssistant, Model: "gpt", Calls: []agent.ToolCall{{ID: "x1", Name: "read", Input: json.RawMessage(`{}`)}},
		Parts: []agent.Part{{Type: agent.PartReasoning, Signature: "theirs", Source: "openai:gpt"}}}
	msgs := []agent.Message{agent.UserText("read it"), other, agent.ToolMessage(agent.ToolResult{CallID: "x1", Content: "ok"}),
		agent.SystemText("note"), agent.UserText("and now?")}
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: msgs}, nil); err != nil {
		t.Fatal(err)
	}
	if got := kinds(s.bodies[0]["input"]); got != "user_input thought:"+skipSignature+" function_call:x1 function_result:x1:read user_input" {
		t.Errorf("steps: %s", got)
	}
	last := s.bodies[0]["input"].([]any)[4].(map[string]any)["content"].([]any)
	if len(last) != 2 || !strings.Contains(last[0].(map[string]any)["text"].(string), "<system-reminder>") {
		t.Errorf("the note and the message are one user step: %v", last)
	}
}

func TestImagesAndResultsWithImages(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	png := []byte("\x89PNG\r\n\x1a\n0000")
	msgs := []agent.Message{
		agent.UserMessage("look", agent.Part{Type: agent.PartImage, MIME: "image/png", Data: png}),
		{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "c", Name: "shot"}}},
		agent.ToolMessage(agent.ToolResult{CallID: "c", Content: "here", Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: png}}}),
	}
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: msgs, Format: &agent.Format{Schema: json.RawMessage(`{"type":"object"}`)}}, nil); err != nil {
		t.Fatal(err)
	}
	in := s.bodies[0]["input"].([]any)
	user := in[0].(map[string]any)["content"].([]any)
	if user[1].(map[string]any)["type"] != "image" || user[1].(map[string]any)["mime_type"] != "image/png" {
		t.Errorf("user image %v", user)
	}
	res := in[3].(map[string]any)["result"].([]any)
	if len(res) != 2 || res[1].(map[string]any)["type"] != "image" {
		t.Errorf("result %v", res)
	}
	if f := s.bodies[0]["response_format"].(map[string]any); f["mime_type"] != "application/json" || f["schema"] == nil {
		t.Errorf("format %v", f)
	}
}

// A video goes as the API's video block, QuickTime named video/mov (C1a).
func TestVideoBlock(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	mov := agent.Part{Type: agent.PartVideo, MIME: "video/quicktime", Data: []byte{1, 2, 3}}
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("watch", mov)}}, nil); err != nil {
		t.Fatal(err)
	}
	user := s.bodies[0]["input"].([]any)[0].(map[string]any)["content"].([]any)
	if v := user[1].(map[string]any); v["type"] != "video" || v["mime_type"] != "video/mov" || v["data"] != "AQID" {
		t.Errorf("user video %v", user)
	}
}

func TestFailures(t *testing.T) {
	badKey := `{"error":{"code":400,"message":"API key not valid.","status":"INVALID_ARGUMENT","details":[{"reason":"API_KEY_INVALID"}]}}`
	for _, c := range []struct {
		name  string
		a     answer
		code  errors.ErrorCode
		retry bool
	}{
		{"bad key", answer{400, badKey}, agent.ErrProviderAuth, false},
		{"no model", answer{404, `{"error":{"message":"Model 'x' not found.","code":"not_found"}}`}, agent.ErrProviderNotFound, false},
		{"quota", answer{429, `{"error":{"message":"q","code":"quota_exceeded"}}`}, agent.ErrProviderRate, false},
		{"rate", answer{429, `{"error":{"message":"r","code":"rate_limit_exceeded"}}`}, agent.ErrProviderRate, true},
		{"too long", answer{400, `{"error":{"message":"The input token count (9) exceeds the maximum number of tokens allowed (5).","code":"invalid_request"}}`}, agent.ErrProviderContext, false},
		{"refused", answer{400, `{"error":{"message":"Function call is missing a thought_signature","code":"invalid_request"}}`}, agent.ErrProviderInput, false},
		{"down", answer{503, `{}`}, agent.ErrProviderUnavailable, true},
		{"cut", answer{0, "event: x\ndata: " + created + "\n\n"}, agent.ErrProviderInterrupted, true},
		{"error event", answer{0, sse(created, `{"event_type":"error","error":{"code":"api_error","message":"m"}}`)}, agent.ErrProviderUnavailable, true},
		{"not json", answer{0, sse("{")}, agent.ErrProviderResponse, false},
	} {
		s := newServer(t, c.a)
		_, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil)
		if !errors.HasCode(err, c.code) || retryable(err) != c.retry {
			t.Errorf("%s: %v (retryable %v)", c.name, err, retryable(err))
		}
		if err != nil && strings.Contains(err.Error(), "API key not valid") || err != nil && strings.Contains(err.Error(), "thought_signature") {
			t.Errorf("%s: the body came back: %v", c.name, err)
		}
	}
}

func TestBlockedAndCutShort(t *testing.T) {
	for _, c := range []struct {
		end  string
		stop agent.StopReason
	}{
		{`{"interaction":{"status":"failed","errors":[{"code":"safety"}]},"event_type":"interaction.completed"}`, agent.StopFiltered},
		{`{"interaction":{"status":"incomplete"},"event_type":"interaction.completed"}`, agent.StopMaxTokens},
	} {
		s := newServer(t, answer{body: sse(created, c.end)})
		resp, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil)
		if err != nil || resp.Stop != c.stop {
			t.Errorf("%s: %v %v", c.stop, resp, err)
		}
	}
}

func TestSinkErrorComesBackAsIs(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	stop := stderrors.New("enough")
	_, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, func(string) error { return stop })
	if err != stop {
		t.Errorf("got %v", err)
	}
}

func TestConfig(t *testing.T) {
	for _, cfg := range []Config{
		{APIKey: "k"},
		{Model: "a/b", APIKey: "k"},
		{Model: "m\r\nX: 1", APIKey: "k"},
		{Model: "m"},
		{Model: "m", APIKey: "k", Effort: "huge"},
		{Model: "m", APIKey: "k", BaseURL: "http://example.com"},
		{Model: "m", APIKey: "k", BaseURL: "https://u:p@example.com"},
		{Model: "m", APIKey: "k\n"},
	} {
		if _, err := New(cfg); !errors.HasCode(err, agent.ErrProviderConfig) {
			t.Errorf("%+v: %v", cfg, err)
		}
	}
	if _, err := New(Config{Model: "m", APIKey: "k", BaseURL: "http://example.com", AllowHTTP: true}); err != nil {
		t.Error(err)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	away := newServer(t, answer{body: textStream})
	s := httptest.NewServer(http.RedirectHandler(away.URL+"/interactions", http.StatusTemporaryRedirect))
	defer s.Close()
	p, _ := New(Config{Model: "m", BaseURL: s.URL, APIKey: "k"})
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil); err == nil || len(away.bodies) > 0 {
		t.Errorf("redirect followed: %v", err)
	}
}

func retryable(err error) bool {
	var r interface{ IsRetryable() bool }
	return stderrors.As(err, &r) && r.IsRetryable()
}

// A level goes to Gemini 3 and later; the 2.x models take a budget.
func TestLevelOnlyFromGemini3(t *testing.T) {
	for model, want := range map[string]string{"gemini-3.5-flash": "high", "gemini-2.5-pro": "", "Gemini-1.5-flash": "", "gemini-flash-latest": "high"} {
		if got := levelFor(model, "high"); got != want {
			t.Errorf("%s: %q", model, got)
		}
	}
}

// A sound goes as the API's audio block, MP3 named audio/mp3; an M4A,
// which the API does not take, is named.
func TestAudioBlock(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	mp3 := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte{1, 2, 3}}
	m4a := agent.Part{Type: agent.PartAudio, MIME: "audio/mp4", Data: []byte{4, 5, 6}}
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("listen", mp3, m4a)}}, nil); err != nil {
		t.Fatal(err)
	}
	user := s.bodies[0]["input"].([]any)[0].(map[string]any)["content"].([]any)
	if a := user[1].(map[string]any); a["type"] != "audio" || a["mime_type"] != "audio/mp3" || a["data"] != "AQID" {
		t.Errorf("user audio %v", user)
	}
	if len(user) != 3 || !strings.Contains(user[2].(map[string]any)["text"].(string), "1 audio file here") {
		t.Errorf("m4a not named: %v", user)
	}
}

// A tool's sounds go as the message's do: an M4A named.
func TestToolAudioBlock(t *testing.T) {
	mp3 := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte{1, 2, 3}}
	m4a := agent.Part{Type: agent.PartAudio, MIME: "audio/mp4", Data: []byte{4, 5, 6}}
	res := toolResult(agent.ToolResult{CallID: "c", Content: "ok", Images: []agent.Part{mp3, m4a}}, "listen")
	blocks := res.Result.([]block)
	if len(blocks) != 3 || blocks[1].Type != blockAudio || !strings.Contains(blocks[2].Text, "1 audio file here") {
		t.Errorf("tool result %+v", blocks)
	}
}

// Regression: an audio part with an unknown MIME is never sent inline on Gemini.
func TestAudioUnknownMIMERejected(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	evil := agent.Part{Type: agent.PartAudio, MIME: "audio/x-evil", Data: []byte{1, 2, 3}}
	if _, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("listen", evil)}}, nil); err != nil {
		t.Fatal(err)
	}
	user := s.bodies[0]["input"].([]any)[0].(map[string]any)["content"].([]any)
	if len(user) != 2 || !strings.Contains(user[1].(map[string]any)["text"].(string), "1 audio file here") {
		t.Fatalf("expected unknown audio MIME replaced by note, got %v", user)
	}
}

func TestACallIsToldAsItIsWritten(t *testing.T) {
	s := newServer(t, answer{body: callStream})
	var told []string
	req := &agent.Request{Messages: []agent.Message{agent.UserText("weather?")}, Writing: func(id, name, args string) { told = append(told, id+" "+name+" "+args) }}
	if _, err := newProvider(t, s).Generate(t.Context(), req, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(told, "|"); got != `call_1 weather {}|call_1 weather {"city":|call_1 weather {"city":"Rome"}|call_2 weather {"city":"Paris"}` {
		t.Error(got)
	}
}
