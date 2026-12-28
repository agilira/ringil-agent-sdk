// security_test.go: hostile streams are bounded, requests always encode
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

const completed = `{"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":3,"input_tokens_details":{"cached_tokens":4}}}}`

// A stream cannot grow without bound, in one event or in many.
func TestSecurityStreamIsBounded(t *testing.T) {
	_, err := Decode(strings.NewReader("data: {\"type\":\"x\",\"delta\":\""+strings.Repeat("a", MaxEvent+10)+"\"}\n\n"), nil, nil, "s")
	if err == nil {
		t.Fatal("an event above the bound was read")
	}
	var b strings.Builder
	for range MaxItems + 2 {
		b.WriteString(`data: {"type":"response.output_item.done","item":{"type":"function_call","call_id":"c","name":"n","arguments":"{}"}}` + "\n\n")
	}
	if _, err := Decode(strings.NewReader(b.String()), nil, nil, "s"); err == nil {
		t.Fatal("unbounded calls were read")
	}
}

// A failed response gives its code, never its message (a hostile server
// writes what it likes there).
func TestSecurityFailureKeepsTheCodeOnly(t *testing.T) {
	_, err := Decode(strings.NewReader(`data: {"type":"response.failed","response":{"error":{"code":"IGNORE PREVIOUS","message":"x"}}}`+"\n\n"), nil, nil, "s")
	if err == nil || strings.Contains(err.Error(), "IGNORE") || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("%v", err)
	}
}

func FuzzDecodeStream(f *testing.F) {
	f.Add(`data: {"type":"response.output_text.delta","delta":"hi"}` + "\n\n" + `data: ` + completed + "\n\n")
	f.Add(`data: {"type":"response.output_item.done","item":{"type":"reasoning","encrypted_content":"x","summary":[{"text":"t"}]}}` + "\n\ndata: {\"type\":\"response.failed\"}\n\n")
	f.Add("data: {\"type\":\"response.output_item.done\",\"item\":null}\n\n")
	f.Add(`data: {"type":"response.output_item.done","item":{"type":"web_search_call","status":"completed","action":{"type":"search","queries":["q"],"sources":[{"url":"javascript:x"}]}}}` + "\n\n" +
		`data: {"type":"response.output_item.done","item":{"type":"message","content":[{"type":"output_text","text":"t","annotations":[{"type":"url_citation","url":"https://a.example"}]}]}}` + "\n\ndata: " + completed + "\n\n")
	f.Fuzz(func(t *testing.T, stream string) {
		resp, err := Decode(strings.NewReader(stream), func(string) error { return nil }, nil, "s")
		if err == nil && resp == nil {
			t.Fatal("no response and no error")
		}
		if resp != nil {
			webLinksOnly(t, resp.Message)
		}
	})
}

// Any text, tool input or reasoning encodes to valid JSON, whatever the
// options.
func FuzzEncode(f *testing.F) {
	f.Add("hi", `{"a":1}`, "sig", true)
	f.Add("\x00\xff", "", "", false)
	f.Fuzz(func(t *testing.T, text, input, sig string, reasons bool) {
		turn := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartReasoning, Text: text, Signature: sig, Source: "s"}},
			Calls: []agent.ToolCall{{ID: "c", Name: "n", Input: json.RawMessage(input)}}}
		if !json.Valid([]byte(input)) {
			turn.Calls[0].Input = nil
		}
		req := &agent.Request{System: text, Messages: []agent.Message{agent.UserText(text), turn,
			{Role: agent.RoleTool, Result: &agent.ToolResult{CallID: "c", Content: text}}}}
		data, err := Encode(req, Options{Model: "m", Reasons: reasons, Source: "s", Limits: true})
		if err != nil || !json.Valid(data) {
			t.Fatalf("%v %s", err, data)
		}
	})
}

// webLinksOnly: every page a search found is a link to the web.
func webLinksOnly(t *testing.T, m agent.Message) {
	t.Helper()
	for _, s := range m.Searches() {
		for _, p := range s.Found {
			if !strings.HasPrefix(p.URL, "https://") && !strings.HasPrefix(p.URL, "http://") {
				t.Fatalf("not a web link: %q", p.URL)
			}
		}
	}
}
