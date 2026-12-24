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
		if told := strings.Contains(req.System, marksTold); told != (i == 1) {
			t.Errorf("%q: of the keys %v", said, told)
		}
		if req.Tools[0].Description != "Run."+commandsTold || req.Tools[1].Description != "Write."+writeTold+shownTold || req.Tools[2].Description != "Find." {
			t.Errorf("%+v", req.Tools)
		}
	}
	if tools[0].Description != "Run." {
		t.Error("told again at each request")
	}
	if !holdsMark(agent.Message{Result: &agent.ToolResult{Content: mark}}) {
		t.Error("a key in a file not told")
	}
}
