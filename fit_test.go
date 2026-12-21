// fit_test.go: the oldest attachments leave a request that cannot carry them all
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"strings"
	"testing"
)

func fitParts() []Message {
	img := func(n int) Part { return Part{Type: PartImage, MIME: "image/png", Data: make([]byte, n)} }
	snd := Part{Type: PartAudio, MIME: "audio/mp4", Data: make([]byte, 50)}
	tool := ToolMessage(ToolResult{CallID: "c", Content: "shot", Images: []Part{img(10), snd}})
	return []Message{UserMessage("a", img(40), snd), tool, UserMessage("b", img(30))}
}

// SentAttachments are the attachments a request sends, oldest first, a
// tool's in its result first: those keep says, every one for nil.
func TestSentAttachments(t *testing.T) {
	msgs := fitParts()
	if got := len(SentAttachments(msgs, nil)); got != 5 {
		t.Fatalf("all: %d", got)
	}
	images := func(p Part) bool { return p.Type == PartImage }
	var sizes []int
	for _, p := range SentAttachments(msgs, images) {
		sizes = append(sizes, len(p.Data))
	}
	if len(sizes) != 3 || sizes[0] != 40 || sizes[1] != 10 || sizes[2] != 30 {
		t.Fatalf("%v", sizes)
	}
}

// DropOldest takes the oldest n attachments keep says, never another,
// and notes each place one left; the messages given stay as they were.
func TestDropOldest(t *testing.T) {
	msgs := fitParts()
	images := func(p Part) bool { return p.Type == PartImage }
	out := DropOldest(msgs, 2, images)
	if out[0].Images() != 1 || !strings.Contains(out[0].Text(), "[1 attachment sent here no longer shown]") {
		t.Fatalf("first: %+v", out[0])
	}
	if out[1].Result.Images[0].Type != PartAudio || len(out[1].Result.Images) != 1 ||
		!strings.Contains(out[1].Result.Content, "[1 attachment the tool returned here no longer shown]") {
		t.Fatalf("tool: %+v", out[1].Result)
	}
	if out[2].Images() != 1 || msgs[0].Images() != 2 || len(msgs[1].Result.Images) != 2 {
		t.Fatal("the latest went, or the messages given changed")
	}
}

// DropOldest of none is the messages given; of more, each place counts
// what left it.
func TestDropOldestCounts(t *testing.T) {
	msgs := fitParts()
	if got := DropOldest(msgs, 0, nil); &got[0] != &msgs[0] {
		t.Fatal("nothing to drop: not the same messages")
	}
	if out := DropOldest(msgs, 3, nil); !strings.Contains(out[0].Text(), "[2 attachments sent here no longer shown]") {
		t.Fatalf("%q", out[0].Text())
	}
}

// FitBytes drops the oldest of what keep says until the rest fit in max
// bytes; what keep leaves out neither counts nor goes.
func TestFitBytes(t *testing.T) {
	msgs := fitParts()
	images := func(p Part) bool { return p.Type == PartImage }
	if out := FitBytes(msgs, 80, images); out[0].Images() != 2 {
		t.Fatal("80 bytes of images fit, the sounds do not count")
	}
	out := FitBytes(msgs, 79, images)
	if out[0].Images() != 1 || len(out[1].Result.Images) != 2 || out[2].Images() != 1 {
		t.Fatalf("only the oldest image goes: %d %d %d", out[0].Images(), len(out[1].Result.Images), out[2].Images())
	}
	if got := Overflow([]int{5, 5, 5}, 10); got != 1 {
		t.Fatalf("overflow %d", got)
	}
}
