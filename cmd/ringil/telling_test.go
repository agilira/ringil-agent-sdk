// telling_test.go: each rule with the tool it is about
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// The rules come with their tools, once; the hidden keys are spoken of only
// when there is one.
func TestRulesComeWithTheirTools(t *testing.T) {
	script := fake.New(fake.Reply("a"), fake.Reply("b"))
	p := telling{script, &cli{shared: true}}
	tools := []agent.ToolSpec{{Name: "bash", Description: "Run."}, {Name: "write_file", Description: "Write."}, {Name: "grep", Description: "Find."}}
	mark := "[hidden-key:anthropic:abc234]"
	for i, said := range []string{"ciao", "la chiave " + mark} {
		if _, err := p.Generate(t.Context(), &agent.Request{System: "S", Tools: tools, Messages: []agent.Message{agent.UserText(said)}}, nil); err != nil {
			t.Fatal(err)
		}
		req := script.Requests()[i]
		if told := strings.Contains(requestText(req), marksTold); told != (i == 1) || req.System != "S" {
			t.Errorf("%q: of the keys %v, system %q", said, told, req.System)
		}
		if req.Tools[0].Description != "Run."+commandsTold || req.Tools[1].Description != "Write."+p.c.toldOf("write_file") || req.Tools[2].Description != "Find." {
			t.Errorf("%+v", req.Tools)
		}
	}
	if tools[0].Description != "Run." {
		t.Error("told again at each request")
	}
}

// The keys are told of once, where the first is, so that what a provider
// has kept of the chat stays good; the chat itself is not changed.
func TestTheKeysAreToldOfWhereTheFirstIs(t *testing.T) {
	mark := "[hidden-key:anthropic:abc234]"
	chat := []agent.Message{agent.UserText("ciao"),
		{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: mark}}},
		{Role: agent.RoleTool, Result: &agent.ToolResult{Content: mark}}, agent.UserText(mark)}
	got := marksSaid(chat)
	if got[2].Result.Content != mark+"\n\n"+marksTold || chat[2].Result.Content != mark {
		t.Errorf("%q, the chat %q", got[2].Result.Content, chat[2].Result.Content)
	}
	if len(got[1].Parts) != 1 || len(got[3].Parts) != 1 {
		t.Error("told more than once")
	}
	if two := marksSaid(chat[3:]); len(two[0].Parts) != 2 || len(chat[3].Parts) != 1 {
		t.Errorf("%+v", two)
	}
}
