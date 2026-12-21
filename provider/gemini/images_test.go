// images_test.go: the attachments a request may carry
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// What does not fit in a request goes, oldest first, videos as images:
// two videos of 7 MiB leave the newer one and say the other.
func TestFitImagesDropsTheOldestVideo(t *testing.T) {
	video := func(b byte) agent.Part {
		return agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: []byte(strings.Repeat(string(b), 7<<20))}
	}
	msgs := []agent.Message{agent.UserMessage("first", video('a')), agent.UserMessage("second", video('b'))}
	out := fitImagesFor(msgs, nil)
	if got := out[0].Images(); got != 0 || !strings.Contains(out[0].Text(), "1 attachment sent here no longer shown") {
		t.Fatalf("the older video kept (%d) or not said: %q", got, out[0].Text())
	}
	if out[1].Images() != 1 || out[1].Parts[1].Data[0] != 'b' {
		t.Fatalf("the newer video gone: %+v", out[1].Parts)
	}
	if msgs[0].Images() != 1 {
		t.Fatal("the history itself was changed")
	}
}

// Within the bound, images and a video stay as they are.
func TestFitImagesKeepsWhatFits(t *testing.T) {
	small := []agent.Message{agent.UserMessage("both",
		agent.Part{Type: agent.PartImage, MIME: "image/png", Data: make([]byte, 1<<20)},
		agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: make([]byte, 11<<20)})}
	if out := fitImagesFor(small, nil); out[0].Images() != 2 {
		t.Fatalf("what fits was dropped: %d", out[0].Images())
	}
}

// Regression: audio/mp4 (never sent by Gemini AI) must not count toward
// maxAttached or evict valid images in user messages or tool results.
func TestFitImagesIgnoresUnsentM4A(t *testing.T) {
	bigM4A := agent.Part{Type: agent.PartAudio, MIME: "audio/mp4", Data: make([]byte, maxAttached+1)}
	img := agent.Part{Type: agent.PartImage, MIME: "image/png", Data: make([]byte, 1024)}
	msgs := []agent.Message{
		agent.UserMessage("look", img, bigM4A),
		{Role: agent.RoleTool, Result: &agent.ToolResult{CallID: "c1", Content: "ok", Images: []agent.Part{bigM4A}}},
	}
	out := fitImagesFor(msgs, takes)
	if out[0].Images() != 2 {
		t.Fatalf("unsent audio/mp4 evicted image: got %d parts", out[0].Images())
	}
	if len(out[1].Result.Images) != 1 || out[1].Result.Images[0].MIME != "audio/mp4" {
		t.Fatalf("unsent audio/mp4 in tool result dropped: %+v", out[1].Result)
	}
}
