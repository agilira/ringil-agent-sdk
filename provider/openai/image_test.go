// image_test.go: user images on the wire
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"encoding/json"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

func TestUserImages(t *testing.T) {
	img := agent.Part{Type: agent.PartImage, MIME: "image/png", Data: []byte{1, 2, 3}}
	req := &agent.Request{Messages: []agent.Message{agent.UserMessage("what is it?", img)}}
	for _, images := range []bool{true, false} {
		data, err := (&provider{cfg: Config{Model: "m", Images: images}}).encode(req, false)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		got := string(wire.Messages[0].Content)
		if images {
			want := `[{"type":"text","text":"what is it?"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AQID"}}]`
			if got != want {
				t.Fatalf("with images: %s", got)
			}
		} else if !strings.Contains(got, "what is it?") || !strings.Contains(got, "cannot see") || strings.Contains(got, "AQID") {
			t.Fatalf("without images: %s", got)
		}
	}
}

func TestTextOnlyUserMessageStaysAString(t *testing.T) {
	data, err := (&provider{cfg: Config{Model: "m", Images: true}}).encode(&agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"content":"hi"`) {
		t.Fatalf("%s", data)
	}
}

// A PDF goes as a file where the API reads them, else it is named.
func TestDocuments(t *testing.T) {
	pdf := agent.Part{Type: agent.PartDocument, MIME: "application/pdf", Data: []byte("%PDF-1")}
	res := agent.ToolResult{CallID: "c1", Content: "text", Images: []agent.Part{pdf}}
	calls := agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "c1", Name: "read_document", Input: json.RawMessage(`{}`)}}}
	req := &agent.Request{Messages: []agent.Message{agent.UserText("leggi"), calls, agent.ToolMessage(res)}}
	for _, docs := range []bool{true, false} {
		data, err := (&provider{cfg: Config{Model: "m", Documents: docs}}).encode(req, false)
		if err != nil {
			t.Fatal(err)
		}
		got := string(data)
		file := strings.Contains(got, `"type":"file"`) && strings.Contains(got, `"file_data":"data:application/pdf;base64,JVBERi0x"`)
		if docs != file || docs == strings.Contains(got, "cannot see") {
			t.Fatalf("documents %v: %s", docs, got)
		}
	}
}

// A video goes inline as video_url where the API takes it so (OpenRouter:
// GLM saw one, 20/12), QuickTime named video/mov; else it is named, and a
// message of nothing else stays a string.
func TestVideos(t *testing.T) {
	mov := agent.Part{Type: agent.PartVideo, MIME: "video/quicktime", Data: []byte{1, 2, 3}}
	req := &agent.Request{Messages: []agent.Message{agent.UserMessage("what happens?", mov)}}
	for _, videos := range []bool{true, false} {
		data, err := (&provider{cfg: Config{Model: "m", Images: true, Videos: videos}}).encode(req, false)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		got := string(wire.Messages[0].Content)
		if videos {
			want := `[{"type":"text","text":"what happens?"},{"type":"video_url","video_url":{"url":"data:video/mov;base64,AQID"}}]`
			if got != want {
				t.Fatalf("with videos: %s", got)
			}
		} else if !strings.HasPrefix(got, `"`) || !strings.Contains(got, "1 videos here") || strings.Contains(got, "AQID") {
			t.Fatalf("without videos: %s", got)
		}
	}
}

// A sound goes inline as input_audio in the formats the API takes
// of chat completions (OpenRouter); one of another format, or any
// without Audio, is named, and a message of nothing else stays a string.
func TestAudio(t *testing.T) {
	mp3 := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: []byte{1, 2, 3}}
	flac := agent.Part{Type: agent.PartAudio, MIME: "audio/flac", Data: []byte{4, 5, 6}}
	encode := func(audio []string, parts ...agent.Part) string {
		req := &agent.Request{Messages: []agent.Message{agent.UserMessage("what is said?", parts...)}}
		data, err := (&provider{cfg: Config{Model: "m", Audio: audio}}).encode(req, false)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		return string(wire.Messages[0].Content)
	}
	want := `[{"type":"text","text":"what is said?"},{"type":"input_audio","input_audio":{"data":"AQID","format":"mp3"}},{"type":"text","text":"[1 audio files here, which this model cannot hear: say so.]"}]`
	if got := encode([]string{"wav", "mp3"}, mp3, flac); got != want {
		t.Fatalf("with wav, mp3: %s", got)
	}
	if got := encode(nil, mp3); !strings.HasPrefix(got, `"`) || !strings.Contains(got, "1 audio files here") || strings.Contains(got, "AQID") {
		t.Fatalf("without audio: %s", got)
	}
}

// Regression: an empty string in Config.Audio must never match an unknown MIME,
// and cumulative attachments exceeding maxAttached evict the oldest ones first.
func TestAudioEmptyFormatAndCap(t *testing.T) {
	evil := agent.Part{Type: agent.PartAudio, MIME: "text/html;foo=bar", Data: []byte{1, 2, 3}}
	data, err := (&provider{cfg: Config{Model: "m", Audio: []string{""}}}).encode(&agent.Request{Messages: []agent.Message{agent.UserMessage("listen", evil)}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); strings.Contains(s, "input_audio") || !strings.Contains(s, "1 audio files here") {
		t.Fatalf("evil MIME leaked: %s", s)
	}

	old := agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: make([]byte, maxAttached/2+10)}
	fresh := agent.Part{Type: agent.PartAudio, MIME: "audio/wav", Data: make([]byte, maxAttached/2+10)}
	req := &agent.Request{Messages: []agent.Message{agent.UserMessage("first", old), agent.UserMessage("second", fresh)}}
	data2, err := (&provider{cfg: Config{Model: "m", Audio: []string{"wav", "mp3"}}}).encode(req, false)
	if err != nil {
		t.Fatal(err)
	}
	s2 := string(data2)
	if !strings.Contains(s2, "1 attachment sent here no longer shown") || strings.Contains(s2, `"format":"mp3"`) || !strings.Contains(s2, `"format":"wav"`) {
		t.Fatalf("expected old mp3 evicted and fresh wav kept: len=%d", len(s2))
	}
}
