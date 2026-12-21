// images_test.go: a request never carries more images than the API takes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package anthropic

import (
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

func screenshots(n int) []agent.Message {
	img := agent.Part{Type: agent.PartImage, MIME: "image/png", Data: []byte("png")}
	var msgs []agent.Message
	for i := range n {
		id := "c" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		msgs = append(msgs, agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: id, Name: "shot", Input: []byte(`{}`)}}},
			agent.ToolMessage(agent.ToolResult{CallID: id, Content: "shot", Images: []agent.Part{img}}))
	}
	return msgs
}

func checkWindow(t *testing.T, n int, got []agent.Message) {
	t.Helper()
	k := images(got)
	if n <= maxImages {
		if k != n {
			t.Errorf("%d screenshots: %d sent", n, k)
		}
		return
	}
	if k > maxImages || k <= maxImages-imageStep {
		t.Errorf("%d screenshots: %d sent", n, k)
	}
	if got[len(got)-1].Images() != 1 || !strings.Contains(got[1].Result.Content, "no longer shown") {
		t.Errorf("%d: the newest went, or the oldest has no note", n)
	}
}

func images(msgs []agent.Message) int {
	n := 0
	for _, m := range msgs {
		n += m.Images()
	}
	return n
}

// At most maxImages go, the newest; the older leave in steps, so the
// turns before stay the same from one request to the next (audit 21/11:
// past 100 screenshots, or 20 large ones, every request was refused).
func TestImagesWithinTheAPILimit(t *testing.T) {
	for _, n := range []int{5, 20, 21, 29, 30, 31, 150} {
		checkWindow(t, n, fitImages(screenshots(n)))
	}
	// One more screenshot within the same step leaves the earlier
	// messages as they were.
	a, b := fitImages(screenshots(22)), fitImages(screenshots(23))
	for i := range a {
		if a[i].Images() != b[i].Images() {
			t.Fatalf("message %d changed between 22 and 23 screenshots", i)
		}
	}
}

func TestFitImagesTrimsUserDocuments(t *testing.T) {
	doc := agent.Part{Type: agent.PartDocument, MIME: "application/pdf", Data: []byte("%PDF-1.4\nx")}
	msgs := make([]agent.Message, maxImages+5)
	for i := range msgs {
		msgs[i] = agent.UserMessage("read", doc)
	}
	got := fitImages(msgs)
	k := images(got)
	if k > maxImages || k <= maxImages-imageStep {
		t.Fatalf("kept %d attachments", k)
	}
	if got[0].Images() != 0 || !strings.Contains(got[0].Text(), "no longer shown") || got[len(got)-1].Images() != 1 {
		t.Fatalf("oldest=%d (%q) newest=%d", got[0].Images(), got[0].Text(), got[len(got)-1].Images())
	}
}

// A video or a sound, which Claude never takes, neither counts in the
// window nor leaves in place of an image, however old (an audit, 21/12).
func TestFitImagesLeavesWhatClaudeNeverTakes(t *testing.T) {
	video := agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: []byte("mp4")}
	sound := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte("mp3")}
	msgs := append([]agent.Message{agent.UserMessage("old", video, sound)}, screenshots(21)...)
	got := fitImages(msgs)
	if got[0].Images() != 2 || strings.Contains(got[0].Text(), "no longer shown") {
		t.Fatalf("the video or the sound went: %+v", got[0])
	}
	checkWindow(t, 21, got[1:])
}
