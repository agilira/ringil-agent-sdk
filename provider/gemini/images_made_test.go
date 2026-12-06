// images_made_test.go: Gemini making images
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// pngBytes is the start of a PNG, enough for its type to be told.
var pngBytes = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

func imageReply() string {
	return `{"status":"completed","usage":{"total_input_tokens":10,"total_output_tokens":1120,"output_tokens_by_modality":[{"modality":"image","tokens":1100}]},"steps":[{"type":"model_output","content":[` +
		`{"type":"text","text":"Here it is."},{"type":"image","data":"` + base64.StdEncoding.EncodeToString(pngBytes) + `"}]}]}`
}

// Two images are two calls, each asking for an image of the shape and
// size given, with the image to start from before the words; their cost
// is summed.
func TestImagesMade(t *testing.T) {
	s := newServer(t, answer{body: imageReply()})
	m, err := NewImageMaker(Config{Model: "gemini-nano-banana-2.1", BaseURL: s.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	ref := agent.Part{Type: agent.PartImage, MIME: "image/png", Data: pngBytes}
	res, err := m.MakeImages(context.Background(), agent.ImageRequest{Prompt: "a red bicycle", References: []agent.Part{ref}, Aspect: "16:9", Size: "2K", Count: 2})
	if err != nil {
		t.Fatal(err)
	}
	checkImageResult(t, res)
	if len(s.bodies) != 2 || s.paths[0] != "/interactions" {
		t.Fatalf("%d calls to %v", len(s.bodies), s.paths)
	}
	checkImageBody(t, s.bodies[0])
}

// checkImageResult: two PNGs, the words said, the summed cost.
func checkImageResult(t *testing.T, res *agent.ImageResult) {
	t.Helper()
	if got := len(res.Images); got != 2 || res.Images[0].MIME != "image/png" || res.Usage.Output != 2240 || res.Usage.ImageOutput != 2200 {
		t.Fatalf("%+v", res)
	}
	if res.Text != "Here it is." || res.Model != "gemini-nano-banana-2.1" {
		t.Fatalf("%q %q", res.Text, res.Model)
	}
}

// checkImageBody: an image of 16:9 at 2K, the image to start from before
// the words.
func checkImageBody(t *testing.T, b map[string]any) {
	t.Helper()
	f := b["response_format"].(map[string]any)
	content := b["input"].([]any)[0].(map[string]any)["content"].([]any)
	if f["type"] != "image" || f["aspect_ratio"] != "16:9" || f["image_size"] != "2K" ||
		content[0].(map[string]any)["type"] != "image" || content[1].(map[string]any)["text"] != "a red bicycle" {
		t.Errorf("body %v", b)
	}
}

// A request that cannot be made is refused before any call; a reply
// with no image is an error.
func TestImagesRefused(t *testing.T) {
	s := newServer(t, answer{body: `{"status":"completed","usage":{"total_output_tokens":7},"steps":[{"type":"model_output","content":[{"type":"text","text":"I cannot."}]}]}`})
	m, _ := NewImageMaker(Config{Model: "m", BaseURL: s.URL, APIKey: "k"})
	for _, bad := range []agent.ImageRequest{{}, {Prompt: "x", Count: 5}, {Prompt: "x", Aspect: "7:3"}, {Prompt: "x", Size: "8K"},
		{Prompt: "x", References: []agent.Part{{Type: agent.PartDocument, Data: []byte("x")}}}} {
		if _, err := m.MakeImages(context.Background(), bad); !errors.HasCode(err, agent.ErrMedia) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if len(s.bodies) != 0 {
		t.Fatal("a bad request was sent")
	}
	// a refusal: the model's words and the cost paid come back
	res, err := m.MakeImages(context.Background(), agent.ImageRequest{Prompt: "x"})
	if !errors.HasCode(err, agent.ErrMedia) || res == nil || res.Text != "I cannot." || res.Usage.Output != 7 {
		t.Errorf("no image: %+v %v", res, err)
	}
}

// A failed interaction with usage still reports what was spent.
func TestImagesFailedSpent(t *testing.T) {
	failed := imagesIn([]byte(`{"status":"failed","usage":{"total_output_tokens":5}}`))
	if failed.err == nil || failed.usage.Output != 5 {
		t.Errorf("failed status usage: %+v", failed)
	}
}
