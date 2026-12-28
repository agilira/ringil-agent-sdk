// security_test.go: what a hostile or broken server cannot do
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// FuzzStream: any stream ends in an answer or a coded error, never a
// panic.
func FuzzStream(f *testing.F) {
	f.Add(textStream)
	f.Add(callStream)
	f.Add(searchStream)
	f.Add(sse(`{"index":5,"delta":{"type":"text","text":"x"},"event_type":"step.delta"}`))
	f.Add(sse(`{"index":0,"step":{"type":"function_call","arguments":"[1"},"event_type":"step.start"}`, completed))
	f.Fuzz(func(t *testing.T, data string) {
		s := newStream(func(string) error { return nil }, nil, "google:m")
		if err := s.read(strings.NewReader(data)); err != nil {
			return
		}
		resp, _, err := s.result()
		if err == nil && resp == nil {
			t.Fatal("no answer and no error")
		}
	})
}

// A call whose arguments are not an object is the model's mistake: an
// empty object, marked.
func TestBadArguments(t *testing.T) {
	s := newStream(nil, nil, "google:m")
	err := s.read(strings.NewReader(sse(
		`{"index":0,"step":{"id":"c","type":"function_call","name":"f"},"event_type":"step.start"}`,
		`{"index":0,"delta":{"type":"arguments_delta","arguments":"[1,"},"event_type":"step.delta"}`, needsTool)))
	if err != nil {
		t.Fatal(err)
	}
	resp, _, err := s.result()
	if err != nil || len(resp.Message.Calls) != 1 || !resp.Message.Calls[0].BadInput || string(resp.Message.Calls[0].Input) != "{}" {
		t.Errorf("%+v %v", resp, err)
	}
}

func TestStreamBounds(t *testing.T) {
	huge := strings.Repeat("a", maxEvent+1)
	s := newStream(nil, nil, "google:m")
	if err := s.read(strings.NewReader("data: " + huge + "\n\n")); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Errorf("an event too large: %v", err)
	}
	var b strings.Builder
	for range maxSteps + 1 {
		b.WriteString(`{"index":0,"step":{"type":"thought"},"event_type":"step.start"}` + "\n")
	}
	s = newStream(nil, nil, "google:m")
	events := strings.Split(strings.TrimSpace(b.String()), "\n")
	if err := s.read(strings.NewReader(sse(events...))); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Errorf("too many steps: %v", err)
	}
}

// An error body may echo the prompt or the key: it never comes back.
func TestErrorBodiesStayOut(t *testing.T) {
	s := newServer(t, answer{400, `{"error":{"message":"secret prompt and key AIza123","code":"invalid_request"}}`})
	_, err := newProvider(t, s).Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("secret prompt")}}, nil)
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "AIza") {
		t.Errorf("%v", err)
	}
}

// A key from the key source with control characters never reaches a
// header.
func TestKeySource(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	for _, key := range []string{"", "a\r\nX-Evil: 1"} {
		p, _ := New(Config{Model: "m", BaseURL: s.URL, KeyFunc: func(context.Context) (string, error) { return key, nil }})
		if _, err := p.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, nil); !errors.HasCode(err, agent.ErrProviderAuth) {
			t.Errorf("%q: %v", key, err)
		}
	}
	if len(s.bodies) > 0 {
		t.Error("a request went")
	}
}

// A thought that came without a signature does not go back, and calls
// with no signed thought before them get the marker (audit 02/12).
func TestUnsignedThoughtGetsTheMarker(t *testing.T) {
	s := newServer(t, answer{body: textStream})
	p := newProvider(t, s)
	m := agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "c", Name: "f"}},
		Parts: []agent.Part{{Type: agent.PartReasoning, Text: "hmm", Source: "google:gemini-test@" + s.URL}}}
	msgs := []agent.Message{agent.UserText("go"), m, agent.ToolMessage(agent.ToolResult{CallID: "c", Content: "x"})}
	if _, err := p.Generate(context.Background(), &agent.Request{Messages: msgs}, nil); err != nil {
		t.Fatal(err)
	}
	if got := kinds(s.bodies[0]["input"]); got != "user_input thought:"+skipSignature+" function_call:c function_result:c:f" {
		t.Errorf("%s", got)
	}
}

func TestEmbeddingDimensions(t *testing.T) {
	s := newServer(t, answer{body: `{"embeddings":[{"values":[0.1]}]}`})
	e, _ := NewEmbedder(Config{Model: "gemini-embedding-2", BaseURL: s.URL, APIKey: "k", Dimensions: 768})
	if _, err := e.Embed(context.Background(), []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if d := s.bodies[0]["requests"].([]any)[0].(map[string]any)["outputDimensionality"]; d != float64(768) {
		t.Errorf("%v", d)
	}
	if _, err := NewEmbedder(Config{Model: "m", APIKey: "k", Dimensions: -1}); err == nil {
		t.Error("negative dimensions")
	}
}
