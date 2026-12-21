// vertex_test.go: Vertex AI against a server that answers as it did when
// measured (02/12)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// vertexText thinks, answers "Hello there" in two pieces, and signs it in
// a last empty part, as Vertex does.
var vertexText = sse(
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"Greeting.","thought":true,"thoughtSignature":"SIG-T"}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"Hello"}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":" there"}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":"","thoughtSignature":"SIG-A"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":61,"candidatesTokenCount":16,"thoughtsTokenCount":114,"cachedContentTokenCount":10}}`)

// vertexCall calls weather, its signature on the call.
var vertexCall = sse(
	`{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"weather","args":{"city":"Rome"},"id":"call_1"},"thoughtSignature":"SIG-C"}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"weather","args":{"city":"Paris"}}}]}}]}`,
	`{"candidates":[{"content":{"role":"model","parts":[{"text":""}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":39,"candidatesTokenCount":16}}`)

func newVertex(t *testing.T, s *server) agent.Provider {
	t.Helper()
	p, err := NewVertex(Config{Model: "gemini-test", BaseURL: s.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVertexTextStreamsAndThinks(t *testing.T) {
	s := newServer(t, answer{body: vertexText})
	var shown strings.Builder
	resp, err := newVertex(t, s).Generate(context.Background(), &agent.Request{System: "be brief", Messages: []agent.Message{agent.UserText("hi")}},
		func(d string) error { shown.WriteString(d); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message.Text() != "Hello there" || shown.String() != "Hello there" || resp.Stop != agent.StopEnd {
		t.Errorf("answer %q, shown %q, stop %s", resp.Message.Text(), shown.String(), resp.Stop)
	}
	thoughtAndUsage(t, resp, "vertex:gemini-test@"+s.URL)
	b := s.bodies[0]
	if s.paths[0] != "/publishers/google/models/gemini-test:streamGenerateContent" || s.headers[0].Get("x-goog-api-key") != "k" ||
		b["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"] != "be brief" {
		t.Errorf("%s %v", s.paths[0], b)
	}
}

// A video goes inline, QuickTime named video/mov (C1a).
func TestVertexVideoInline(t *testing.T) {
	s := newServer(t, answer{body: vertexText})
	mov := agent.Part{Type: agent.PartVideo, MIME: "video/quicktime", Data: []byte{1, 2, 3}}
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("watch", mov)}}, nil); err != nil {
		t.Fatal(err)
	}
	parts := s.bodies[0]["contents"].([]any)[0].(map[string]any)["parts"].([]any)
	in, _ := parts[1].(map[string]any)["inlineData"].(map[string]any)
	if in["mimeType"] != "video/mov" || in["data"] != "AQID" {
		t.Errorf("parts %v", parts)
	}
}

func thoughtAndUsage(t *testing.T, resp *agent.Response, source string) {
	t.Helper()
	r := resp.Message.Reasoning(source)
	if len(r) != 1 || r[0].Signature != "SIG-T" || r[0].Text != "Greeting." {
		t.Errorf("thinking %+v", resp.Message.Parts)
	}
	if u := resp.Usage; u.Input != 61 || u.Output != 130 || u.CacheRead != 10 {
		t.Errorf("usage %+v", u)
	}
}

// A round of calls goes back as the model made it, signatures in place,
// with the results together in the next turn, each under its call's name.
func TestVertexRoundGoesBack(t *testing.T) {
	s := newServer(t, answer{body: vertexCall}, answer{body: vertexText})
	p := newVertex(t, s)
	first, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("weather?")}, Tools: weatherTool}, nil)
	if err != nil || len(first.Message.Calls) != 2 || first.Stop != agent.StopToolUse || first.Message.Calls[1].ID == "" {
		t.Fatalf("%+v %v", first, err)
	}
	msgs := []agent.Message{agent.UserText("weather?"), first.Message,
		agent.ToolMessage(agent.ToolResult{CallID: first.Message.Calls[0].ID, Content: "18C"}),
		agent.ToolMessage(agent.ToolResult{CallID: first.Message.Calls[1].ID, Content: "no", IsError: true})}
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: msgs}, nil); err != nil {
		t.Fatal(err)
	}
	roundWentBack(t, s.bodies[1]["contents"].([]any), first.Message.Calls[1].ID)
	decl := s.bodies[0]["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)[0].(map[string]any)
	if decl["name"] != "weather" || decl["parametersJsonSchema"] == nil {
		t.Errorf("tools %v", decl)
	}
}

// roundWentBack: the model's turn with its signature and the second
// call's ID it was given, then both results in one turn.
func roundWentBack(t *testing.T, contents []any, secondID string) {
	t.Helper()
	if len(contents) != 3 {
		t.Fatalf("%v", contents)
	}
	model := contents[1].(map[string]any)["parts"].([]any)
	if model[0].(map[string]any)["thoughtSignature"] != "SIG-C" || model[1].(map[string]any)["functionCall"].(map[string]any)["id"] != secondID {
		t.Errorf("model turn %v", model)
	}
	results := contents[2].(map[string]any)["parts"].([]any)
	r2 := results[1].(map[string]any)["functionResponse"].(map[string]any)
	if len(results) != 2 || r2["name"] != "weather" || r2["response"].(map[string]any)["error"] != "no" {
		t.Errorf("results %v", results)
	}
}

// Another model's calls carry the marker that skips the signature check.
func TestVertexOtherModelsCalls(t *testing.T) {
	s := newServer(t, answer{body: vertexText})
	m := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "let me look"}, {Type: agent.PartReasoning, Text: "x", Signature: "OTHER", Source: "anthropic:claude"}},
		Calls: []agent.ToolCall{{ID: "c1", Name: "weather", Input: json.RawMessage(`{"city":"Rome"}`)}}}
	msgs := []agent.Message{agent.UserText("go"), m, agent.ToolMessage(agent.ToolResult{CallID: "c1", Content: "18C"})}
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: msgs}, nil); err != nil {
		t.Fatal(err)
	}
	parts := s.bodies[0]["contents"].([]any)[1].(map[string]any)["parts"].([]any)
	if len(parts) != 2 || parts[0].(map[string]any)["text"] != "let me look" || parts[1].(map[string]any)["thoughtSignature"] != skipSignature {
		t.Errorf("%v", parts)
	}
}

func TestVertexFailures(t *testing.T) {
	for _, c := range []struct {
		body string
		code errors.ErrorCode
		stop agent.StopReason
	}{
		{sse(`{"candidates":[{"content":{"parts":[{"text":"x"}]}}]}`), agent.ErrProviderInterrupted, ""},
		{sse(`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`), agent.ErrProviderRate, ""},
		{sse(`{"promptFeedback":{"blockReason":"SAFETY"}}`), "", agent.StopFiltered},
		{sse(`{"candidates":[{"content":{"parts":[{"text":"x"}]},"finishReason":"MAX_TOKENS"}]}`), "", agent.StopMaxTokens},
		{sse(`{"candidates":[{"content":{"parts":[]},"finishReason":"RECITATION"}]}`), "", agent.StopFiltered},
		{sse(`nope`), agent.ErrProviderResponse, ""},
	} {
		s := newServer(t, answer{body: c.body})
		resp, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil)
		if c.code != "" && !errors.HasCode(err, c.code) || c.code == "" && (err != nil || resp.Stop != c.stop) {
			t.Errorf("%s: %+v %v", c.body, resp, err)
		}
	}
}

// The key check counts tokens, and says a refused key and a model the
// project does not have apart.
func TestCheckVertex(t *testing.T) {
	for _, c := range []struct {
		status int
		code   errors.ErrorCode
	}{{200, ""}, {401, agent.ErrProviderAuth}, {404, agent.ErrProviderNotFound}} {
		s := newServer(t, answer{status: c.status, body: `{"totalTokens":1}`})
		err := CheckVertex(context.Background(), Config{Model: "gemini-test", BaseURL: s.URL, APIKey: "k"})
		if c.code == "" && err != nil || c.code != "" && !errors.HasCode(err, c.code) || s.paths[0] != "/publishers/google/models/gemini-test:countTokens" {
			t.Errorf("%d: %v %s", c.status, err, s.paths[0])
		}
	}
}

// FuzzVertexStream: any stream ends in an answer or a coded error, never a
// panic.
func FuzzVertexStream(f *testing.F) {
	f.Add(vertexText)
	f.Add(vertexCall)
	f.Add(vertexSearched)
	f.Fuzz(func(t *testing.T, data string) {
		s := newVertexStream(func(string) error { return nil }, "vertex:m")
		if err := s.read(strings.NewReader(data)); err != nil {
			return
		}
		resp, _, err := s.result()
		if err == nil && resp == nil {
			t.Fatal("no answer and no error")
		}
	})
}

// Audit 02/12: Vertex's errors come as an array; a part with a signature
// alone goes back with its empty text; a malformed call is said.
func TestVertexEdges(t *testing.T) {
	s := newServer(t, answer{status: 400, body: `[{"error":{"code":400,"message":"The input token count (9) exceeds the maximum number of tokens allowed (5).","status":"INVALID_ARGUMENT"}}]`})
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil); !errors.HasCode(err, agent.ErrProviderContext) {
		t.Errorf("too long: %v", err)
	}
	b, _ := json.Marshal([]part{{ThoughtSignature: "S"}, {FunctionCall: &functionCall{Name: "f"}}})
	if string(b) != `[{"text":"","thoughtSignature":"S"},{"functionCall":{"name":"f"}}]` {
		t.Errorf("%s", b)
	}
	s = newServer(t, answer{body: sse(`{"candidates":[{"content":{"parts":[]},"finishReason":"MALFORMED_FUNCTION_CALL"}]}`)})
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Errorf("malformed: %v", err)
	}
}

// A sound goes inline, MP3 named audio/mp3, an M4A too (Vertex takes it).
func TestVertexAudioInline(t *testing.T) {
	s := newServer(t, answer{body: vertexText})
	mp3 := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte{1, 2, 3}}
	m4a := agent.Part{Type: agent.PartAudio, MIME: "audio/mp4", Data: []byte{4, 5, 6}}
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("listen", mp3, m4a)}}, nil); err != nil {
		t.Fatal(err)
	}
	parts := s.bodies[0]["contents"].([]any)[0].(map[string]any)["parts"].([]any)
	first, _ := parts[1].(map[string]any)["inlineData"].(map[string]any)
	second, _ := parts[2].(map[string]any)["inlineData"].(map[string]any)
	if first["mimeType"] != "audio/mp3" || first["data"] != "AQID" || second["mimeType"] != "audio/mp4" {
		t.Errorf("parts %v", parts)
	}
}

// Regression: an audio part with an unknown MIME is never sent inline on Vertex
// (user message or tool result) and emits an unseen note.
func TestVertexAudioUnknownMIMERejected(t *testing.T) {
	s := newServer(t, answer{body: vertexText})
	evil := agent.Part{Type: agent.PartAudio, MIME: "audio/x-evil", Data: []byte{1, 2, 3}}
	if _, err := newVertex(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserMessage("listen", evil)}}, nil); err != nil {
		t.Fatal(err)
	}
	parts := s.bodies[0]["contents"].([]any)[0].(map[string]any)["parts"].([]any)
	if len(parts) != 2 || !strings.Contains(parts[1].(map[string]any)["text"].(string), "1 audio files here") {
		t.Fatalf("expected unknown audio MIME replaced by note, got %v", parts)
	}
	resParts := resultParts(agent.ToolResult{CallID: "c", Content: "ok", Images: []agent.Part{evil}}, "listen")
	if len(resParts) != 2 || !strings.Contains(resParts[1].Text, "1 audio files here") {
		t.Fatalf("expected tool unknown audio MIME replaced by note, got %+v", resParts)
	}
}
