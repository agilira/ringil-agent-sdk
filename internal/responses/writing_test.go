// writing_test.go: a call told as its arguments come
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package responses

import (
	"strings"
	"testing"
)

func TestACallIsToldAsItIsWritten(t *testing.T) {
	stream := `data: {"type":"response.output_item.added","item":{"id":"fc","type":"function_call","call_id":"c1","name":"write_file"}}

data: {"type":"response.output_item.added","item":{"id":"m","type":"message"}}

data: {"type":"response.function_call_arguments.delta","item_id":"fc","delta":"{\"path\":"}

data: {"type":"response.function_call_arguments.delta","item_id":"other","delta":"x"}

data: {"type":"response.function_call_arguments.delta","item_id":"fc","delta":"\"a\"}"}

data: {"type":"response.output_item.done","item":{"id":"fc","type":"function_call","call_id":"c1","name":"write_file","arguments":"{\"path\":\"a\"}"}}

data: {"type":"response.completed"}

`
	var told []string
	resp, err := Decode(strings.NewReader(stream), nil, func(id, name, args string) { told = append(told, id+" "+name+" "+args) }, "s")
	if err != nil || len(resp.Message.Calls) != 1 {
		t.Fatal(resp, err)
	}
	if got := strings.Join(told, "|"); got != `c1 write_file |c1 write_file {"path":|c1 write_file {"path":"a"}` {
		t.Error(got)
	}
}

func TestWritingStopsAtHeadBoundAndKeepsFullArgs(t *testing.T) {
	chunk := strings.Repeat("a", 2048)
	fullArgs := `{"path":"a","content":"` + strings.Repeat("a", 10240) + `"}`
	var b strings.Builder
	b.WriteString(`data: {"type":"response.output_item.added","item":{"id":"fc","type":"function_call","call_id":"c1","name":"write_file"}}` + "\n\n")
	b.WriteString(`data: {"type":"response.function_call_arguments.delta","item_id":"fc","delta":"{\"path\":\"a\",\"content\":\""}` + "\n\n")
	for range 5 {
		b.WriteString(`data: {"type":"response.function_call_arguments.delta","item_id":"fc","delta":"` + chunk + `"}` + "\n\n")
	}
	b.WriteString(`data: {"type":"response.function_call_arguments.delta","item_id":"fc","delta":"\"}"}` + "\n\n")
	b.WriteString(`data: {"type":"response.output_item.done","item":{"id":"fc","type":"function_call","call_id":"c1","name":"write_file","arguments":"{\"path\":\"a\",\"content\":\"` + strings.Repeat("a", 10240) + `\"}"}}` + "\n\n")
	b.WriteString(`data: {"type":"response.completed"}` + "\n\n")

	var told int
	resp, err := Decode(strings.NewReader(b.String()), nil, func(_, _, args string) {
		told++
		if len(args) > maxCallHead {
			t.Errorf("args exceeded maxCallHead: %d", len(args))
		}
	}, "s")
	if err != nil || len(resp.Message.Calls) != 1 {
		t.Fatal(resp, err)
	}
	if told != 4 {
		t.Fatalf("told %d times, want 4 (start + prefix + 2 chunks filling 4 KiB)", told)
	}
	if got := string(resp.Message.Calls[0].Input); got != fullArgs {
		t.Fatalf("full args length = %d, want %d", len(got), len(fullArgs))
	}
}
