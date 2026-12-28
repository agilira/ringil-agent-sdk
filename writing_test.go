// writing_test.go: the calls told while the model writes them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// writer is a model that writes the calls of its first answer in pieces.
type writer struct {
	pieces [][3]string // id, name, arguments so far
	calls  []agent.ToolCall
	asked  int
}

func (w *writer) Info() agent.ModelInfo { return agent.ModelInfo{Name: "writer"} }

func (w *writer) Generate(_ context.Context, req *agent.Request, _ agent.TextSink) (*agent.Response, error) {
	if w.asked++; w.asked > 1 {
		return &agent.Response{Message: agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: "done"}}}, Stop: agent.StopEnd}, nil
	}
	for _, p := range w.pieces {
		req.Writing.Tell(p[0], p[1], p[2])
	}
	return &agent.Response{Message: agent.Message{Role: agent.RoleAssistant, Calls: w.calls}, Stop: agent.StopToolUse}, nil
}

func toldBy(t *testing.T, w *writer) string {
	t.Helper()
	tool := agent.NewTool("write_file", "Writes.", func(context.Context, struct {
		Path string `json:"path"`
	}) (string, error) {
		return "ok", nil
	})
	tools, err := agent.NewRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(agent.Config{Provider: w, Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for ev, err := range a.Stream(t.Context(), nil, agent.UserText("go")) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == agent.EventToolWriting || ev.Kind == agent.EventToolStart {
			got = append(got, string(ev.Kind)+" "+ev.Call.Name+" "+string(ev.Call.Input))
		}
	}
	return strings.Join(got, " | ")
}

// A page takes minutes to write: its call is told at its name, once more
// at its path, and never its text.
func TestACallIsToldWhileItIsWritten(t *testing.T) {
	whole := `{"path":"index.html","content":"` + strings.Repeat("a", 9000) + `"}`
	w := &writer{calls: []agent.ToolCall{{ID: "1", Name: "write_file", Input: json.RawMessage(`{"path":"index.html"}`)}}}
	for _, n := range []int{0, 1, 5, 12, 20, 21, 40, 5000, len(whole)} {
		w.pieces = append(w.pieces, [3]string{"1", "write_file", whole[:n]})
	}
	if got := toldBy(t, w); got != `tool_writing write_file  | tool_writing write_file {"path":"index.html"} | tool_start write_file {"path":"index.html"}` {
		t.Error(got)
	}
}

func TestOnlyWhatIsTrueIsTold(t *testing.T) {
	long := `{"content":"` + strings.Repeat("a", 5000)
	w := &writer{calls: []agent.ToolCall{{ID: "9", Name: "write_file", Input: json.RawMessage(`{}`)}}, pieces: [][3]string{
		{"1", "", ""}, {"1", "write", ""}, // a name in pieces
		{"2", "made_up", `{"path":"x"}`},
		{"3", "write_file", long[:3000]}, {"3", "write_file", long}, {"3", "write_file", long + `","path":"late"}`},
		{"4", "write_file", `not JSON`}, {"5", "write_file", `{"a":{"path":"in"}}`},
		{"6", "write_file", `{"n":3,"path":"six"}`},
	}}
	if got := toldBy(t, w); got != `tool_writing write_file  | tool_writing write_file  | tool_writing write_file  | tool_writing write_file {"path":"six"} | tool_start write_file {}` {
		t.Error(got)
	}
}

func TestNobodyListening(*testing.T) {
	agent.CallSink(nil).Tell("1", "f", "{}")
}

// An edit's path may come after its other short texts.
func TestAPathComingLateIsTold(t *testing.T) {
	w := &writer{calls: []agent.ToolCall{{ID: "1", Name: "write_file", Input: json.RawMessage(`{}`)}}, pieces: [][3]string{
		{"1", "write_file", `{"old":"a"`}, {"1", "write_file", `{"old":"a","pa`}, {"1", "write_file", `{"old":"a","path":"x"}`},
	}}
	if got := toldBy(t, w); got != `tool_writing write_file {"old":"a"} | tool_writing write_file {"old":"a","path":"x"} | tool_start write_file {}` {
		t.Error(got)
	}
}
