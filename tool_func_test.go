// tool_func_test.go: schema error messages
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

// A schema error says which fields to send: small models give up otherwise.
func TestInvalidArgumentsNameTheFields(t *testing.T) {
	type in struct {
		Task string `json:"task" desc:"The complete task"`
		Note string `json:"note,omitempty"`
	}
	tool := agent.NewTool("warehouse", "w", func(context.Context, in) (string, error) { return "", nil })
	_, err := tool.Call(context.Background(), json.RawMessage(`{"object":"AX-7"}`))
	if err == nil || !strings.Contains(err.Error(), "Call warehouse again with: note (optional); task (required: The complete task).") {
		t.Fatalf("%v", err)
	}
}

// A misspelled argument is told of with an error too, and where it was: a
// model gave path for picture seven times over (31/12).
func TestMisspelledArgumentIsTold(t *testing.T) {
	type change struct {
		Action  string `json:"action"`
		Picture string `json:"picture,omitempty"`
	}
	tool := agent.NewTool("edit", "Edit", func(_ context.Context, in struct {
		Changes []change `json:"changes"`
	}) (string, error) {
		if in.Changes[0].Picture == "" {
			return "", agent.ToolError(agent.ErrToolInput, "Give the picture.")
		}
		return "done", nil
	})
	_, err := tool.Call(t.Context(), json.RawMessage(`{"changes":[{"action":"put","path":"secret.png"}]}`))
	const want = "Give the picture.\n[1 argument(s) this tool does not define were ignored. In changes[0] there can be: action, picture.] [TOOL_INPUT]"
	if got := agent.ModelMessage(err); got != want {
		t.Errorf("%q", got)
	}
	out, err := tool.Call(t.Context(), json.RawMessage(`{"changes":[{"action":"put","picture":"a.png"}]}`))
	if err != nil || out.Content != "done" {
		t.Errorf("%q, %v", out.Content, err)
	}
}
