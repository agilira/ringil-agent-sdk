// hooks_record_test.go: Hooks.Record sees all a conversation keeps
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// recordingAgent changes "secret" to "hidden" in whatever is recorded.
func recordingAgent(t *testing.T, record func(agent.Message) agent.Message, steps ...fake.Step) (agent.Agent, agent.Conversation, fake.Script) {
	t.Helper()
	p := fake.New(steps...)
	a, err := agent.New(agent.Config{Provider: p, Hooks: agent.Hooks{Record: record}, Context: func(context.Context) ([]agent.ContextBlock, error) {
		return []agent.ContextBlock{{Name: "rules", Text: "the secret rule"}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return a, agent.NewConversation(), p
}

func hideWord(m agent.Message) agent.Message {
	for i := range m.Parts {
		m.Parts[i].Text = strings.ReplaceAll(m.Parts[i].Text, "secret", "hidden")
	}
	return m
}

func TestRecordSeesAllThatIsKept(t *testing.T) {
	a, conv, p := recordingAgent(t, hideWord, fake.Reply("a secret answer"))
	if _, err := a.Run(context.Background(), conv, agent.UserText("my secret")); err != nil {
		t.Fatal(err)
	}
	kept, _ := json.Marshal(conv.Messages())
	sent, _ := json.Marshal(p.Requests())
	if strings.Contains(string(kept), "secret") || strings.Count(string(kept), "hidden") != 3 {
		t.Errorf("kept %s", kept)
	}
	if strings.Contains(string(sent), "secret") {
		t.Errorf("sent %s", sent)
	}
}

func TestRecordThatPanicsKeepsNothing(t *testing.T) {
	a, conv, _ := recordingAgent(t, func(agent.Message) agent.Message { panic("x") }, fake.Reply("a"))
	if _, err := a.Run(context.Background(), conv, agent.UserText("hi")); !errors.HasCode(err, agent.ErrAgentHook) {
		t.Errorf("%v", err)
	}
	if n := len(conv.Messages()); n != 0 {
		t.Errorf("%d messages kept", n)
	}
}
