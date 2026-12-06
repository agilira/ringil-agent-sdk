// message_test.go: tests for messages and usage
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestTextConstructors(t *testing.T) {
	cases := []struct {
		msg  Message
		role Role
	}{
		{UserText("ciao"), RoleUser},
		{AssistantText("ciao"), RoleAssistant},
	}
	for _, c := range cases {
		if c.msg.Role != c.role || c.msg.Text() != "ciao" {
			t.Errorf("got role %q text %q, want %q ciao", c.msg.Role, c.msg.Text(), c.role)
		}
	}
}

func TestToolMessageCopiesResult(t *testing.T) {
	result := ToolResult{CallID: "c1", Content: "ok"}
	msg := ToolMessage(result)
	result.Content = "changed"
	if msg.Role != RoleTool || msg.Result.Content != "ok" {
		t.Fatalf("tool message shares or lost the result: %+v", msg.Result)
	}
}

func TestTextJoinsOnlyTextParts(t *testing.T) {
	msg := Message{Parts: []Part{
		{Type: PartText, Text: "a"},
		{Type: "image", Text: "ignored"},
		{Type: PartText, Text: "b"},
	}}
	if got := msg.Text(); got != "ab" {
		t.Fatalf("Text() = %q, want ab", got)
	}
}

func TestCloneIsDeep(t *testing.T) {
	orig := Message{
		Role:   RoleAssistant,
		Parts:  []Part{{Type: PartText, Text: "x"}},
		Calls:  []ToolCall{{ID: "1", Name: "t", Input: json.RawMessage(`{"a":1}`)}},
		Result: &ToolResult{CallID: "1", Content: "r"},
	}
	clone := orig.Clone()
	if !reflect.DeepEqual(orig, clone) {
		t.Fatalf("clone differs: %+v", clone)
	}
	orig.Parts[0].Text = "y"
	orig.Calls[0].Input[2] = 'b'
	orig.Calls[0].Name = "u"
	orig.Result.Content = "s"
	if clone.Parts[0].Text != "x" || string(clone.Calls[0].Input) != `{"a":1}` ||
		clone.Calls[0].Name != "t" || clone.Result.Content != "r" {
		t.Fatalf("clone shares memory with the original: %+v", clone)
	}
}

func TestCloneKeepsNil(t *testing.T) {
	clone := UserText("x").Clone()
	if clone.Calls != nil || clone.Result != nil {
		t.Fatalf("clone invented fields: %+v", clone)
	}
}

func TestUsageAdd(t *testing.T) {
	got := Usage{1, 2, 3, 4, 1, 0.5, 5}.Add(Usage{10, 20, 30, 40, 2, 0.25, 6})
	if got != (Usage{11, 22, 33, 44, 3, 0.75, 11}) {
		t.Fatalf("Add = %+v", got)
	}
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1)} {
		if sum := (Usage{Cost: 1}).Add(Usage{Cost: bad}); sum.Cost != 1 {
			t.Errorf("bad cost %v poisoned Add: %+v", bad, sum)
		}
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	msg := Message{
		Role:  RoleAssistant,
		Parts: []Part{{Type: PartText, Text: "testo"}},
		Calls: []ToolCall{{ID: "c", Name: "meteo", Input: json.RawMessage(`{"citta":"Roma"}`), BadInput: true}},
	}
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var back Message
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(msg, back) {
		t.Fatalf("round trip changed the message:\n%s\n%+v", data, back)
	}
}

func TestToolSpecOmitsEmptyAnnotations(t *testing.T) {
	data, err := json.Marshal(ToolSpec{Name: "t", InputSchema: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"name":"t","description":"","input_schema":{}}` {
		t.Fatalf("unexpected encoding %s", data)
	}
}

// 03/12: a notice is the host's, marked; the person's words are not. The
// context the agent adds is told apart from what the person sent.
func TestNoticeAndAdded(t *testing.T) {
	if n := NoticeText("task", "report"); !n.Notice() || n.Text() != "report" || n.Role != RoleUser {
		t.Errorf("notice %+v", n)
	}
	if UserText("hi").Notice() || (Message{Role: RoleAssistant, Parts: []Part{{Type: PartText, Source: "notice:x"}}}).Notice() {
		t.Error("not a notice")
	}
	for _, c := range []struct {
		p    Part
		want bool
	}{
		{Part{Type: PartContext, Source: ContextMemory}, true},
		{Part{Type: PartContext, Source: "host:now"}, true},
		{Part{Type: PartContext, Source: "attached:file"}, false},
		{Part{Type: PartText, Source: ContextMemory}, false},
	} {
		if c.p.Added() != c.want {
			t.Errorf("%+v added %v", c.p, !c.want)
		}
	}
}
