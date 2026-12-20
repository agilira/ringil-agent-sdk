// request_test.go: what goes on the wire
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package responses

import (
	"encoding/json"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

func encoded(t *testing.T, req *agent.Request, o Options) map[string]any {
	t.Helper()
	data, err := Encode(req, o)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The cache key is the conversation's: the same over its turns, another
// for another conversation, and no text of it.
func TestCacheKeyIsTheConversations(t *testing.T) {
	first := agent.UserText("plan the trip")
	turn1 := &agent.Request{System: "sys", Messages: []agent.Message{first}}
	turn2 := &agent.Request{System: "sys", Messages: []agent.Message{first, agent.AssistantText("ok"), agent.UserText("and then?")}}
	other := &agent.Request{System: "sys", Messages: []agent.Message{agent.UserText("something else")}}
	if CacheKey(turn1) != CacheKey(turn2) || CacheKey(turn1) == CacheKey(other) || strings.Contains(CacheKey(turn1), "trip") {
		t.Fatalf("%s %s %s", CacheKey(turn1), CacheKey(turn2), CacheKey(other))
	}
}

var pdf = agent.Part{Type: agent.PartDocument, MIME: "application/pdf", Data: []byte("%PDF-1")}

// Without Documents a PDF is named, never sent as an image.
func TestDocumentIsNamed(t *testing.T) {
	out := string(Options{}.ToolOutput(agent.ToolResult{Content: "text", Images: []agent.Part{pdf}}))
	if strings.Contains(out, "input_image") || strings.Contains(out, "JVBER") || !strings.Contains(out, "PDF documents here") {
		t.Fatalf("%s", out)
	}
}

// With Documents it goes as a file.
func TestDocumentIsSent(t *testing.T) {
	out := string(Options{Documents: true}.ToolOutput(agent.ToolResult{Content: "text", Images: []agent.Part{pdf}}))
	if !strings.Contains(out, `"type":"input_file"`) || !strings.Contains(out, "data:application/pdf;base64,JVBER") || strings.Contains(out, "cannot see") {
		t.Fatalf("%s", out)
	}
}

// A model that does not see images gets a note in their place.
func TestImagesNamedForABlindModel(t *testing.T) {
	img := agent.Part{Type: agent.PartImage, MIME: "image/png", Data: []byte("png")}
	req := &agent.Request{Messages: []agent.Message{agent.UserMessage("look", img)}}
	sent, _ := json.Marshal(encoded(t, req, Options{NoImages: true}))
	if strings.Contains(string(sent), "input_image") || !strings.Contains(string(sent), "1 images here") {
		t.Fatalf("%s", sent)
	}
	sent, _ = json.Marshal(encoded(t, req, Options{}))
	if !strings.Contains(string(sent), "input_image") {
		t.Fatalf("%s", sent)
	}
}

// The Responses API takes no video: one is named, never sent (C1a).
func TestVideoNamed(t *testing.T) {
	v := agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: []byte("mp4")}
	req := &agent.Request{Messages: []agent.Message{agent.UserMessage("watch", v)}}
	sent, _ := json.Marshal(encoded(t, req, Options{Documents: true}))
	if strings.Contains(string(sent), "bXA0") || !strings.Contains(string(sent), "1 videos here") {
		t.Fatalf("%s", sent)
	}
}

// A reasoning model is asked its thinking encrypted, with the effort and
// a summary when set; a model that does not reason gets no reasoning
// field, which it refuses.
func TestReasoningOnlyForAModelThatReasons(t *testing.T) {
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x")}}
	got := encoded(t, req, Options{Model: "m", Reasons: true, Effort: "high", Summary: true})
	r, _ := json.Marshal(got["reasoning"])
	inc, _ := json.Marshal(got["include"])
	if string(r) != `{"effort":"high","summary":"auto"}` || string(inc) != `["reasoning.encrypted_content"]` || got["store"] != false {
		t.Fatalf("%s %s %v", r, inc, got)
	}
	got = encoded(t, req, Options{Model: "m", Reasons: true})
	if r, _ := json.Marshal(got["reasoning"]); string(r) != `{}` {
		t.Fatalf("%s", r)
	}
	got = encoded(t, req, Options{Model: "m"})
	if _, ok := got["reasoning"]; ok {
		t.Fatalf("%v", got)
	}
	if _, ok := got["include"]; ok {
		t.Fatalf("%v", got)
	}
}

// Encrypted reasoning goes back only to a model that reasons, and only
// its own.
func TestReasoningGoesBackToItsModel(t *testing.T) {
	turn := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{
		{Type: agent.PartReasoning, Text: "mine", Signature: "enc-mine", Source: "a:m"},
		{Type: agent.PartReasoning, Text: "other", Signature: "enc-other", Source: "b:m"},
		{Type: agent.PartText, Text: "answer"},
	}}
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x"), turn, agent.UserText("y")}}
	sent, _ := json.Marshal(encoded(t, req, Options{Reasons: true, Source: "a:m"}))
	if !strings.Contains(string(sent), "enc-mine") || strings.Contains(string(sent), "enc-other") {
		t.Fatalf("%s", sent)
	}
	sent, _ = json.Marshal(encoded(t, req, Options{Source: "a:m"}))
	if strings.Contains(string(sent), "enc-") || !strings.Contains(string(sent), "answer") {
		t.Fatalf("%s", sent)
	}
}

// The output limit and the temperature go only to an API that takes
// them, the temperature only to a model that does not reason; the
// request's limit wins over the default.
func TestLimits(t *testing.T) {
	temp := 0.3
	req := &agent.Request{Messages: []agent.Message{agent.UserText("x")}, Temperature: &temp}
	got := encoded(t, req, Options{MaxTokens: 100})
	if _, ok := got["max_output_tokens"]; ok {
		t.Fatalf("%v", got)
	}
	if _, ok := got["temperature"]; ok {
		t.Fatalf("%v", got)
	}
	got = encoded(t, req, Options{Limits: true, MaxTokens: 100})
	if got["max_output_tokens"] != 100.0 || got["temperature"] != 0.3 {
		t.Fatalf("%v", got)
	}
	req.MaxTokens = 50
	got = encoded(t, req, Options{Limits: true, MaxTokens: 100, Reasons: true})
	if got["max_output_tokens"] != 50.0 {
		t.Fatalf("%v", got)
	}
	if _, ok := got["temperature"]; ok {
		t.Fatalf("%v", got)
	}
}

// Tools go as functions; the host's notes as developer messages; a
// call and its output keep their id.
func TestToolsAndCalls(t *testing.T) {
	call := agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "c1", Name: "read", Input: json.RawMessage(`{"p":1}`)}}}
	result := agent.Message{Role: agent.RoleTool, Result: &agent.ToolResult{CallID: "c1", Content: "done"}}
	req := &agent.Request{
		Messages: []agent.Message{agent.UserText("x"), {Role: agent.RoleSystem, Parts: []agent.Part{{Type: agent.PartText, Text: "note"}}}, call, result},
		Tools:    []agent.ToolSpec{{Name: "read", Description: "reads"}},
	}
	sent, err := Encode(req, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"role":"developer"`, `"type":"function_call","call_id":"c1","name":"read","arguments":"{\"p\":1}"`,
		`"type":"function_call_output","call_id":"c1","output":"done"`, `"name":"read","description":"reads","parameters":{"type":"object","properties":{}}`} {
		if !strings.Contains(string(sent), want) {
			t.Fatalf("%s lacks %s", sent, want)
		}
	}
}
