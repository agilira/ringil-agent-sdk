// voice_test.go: embeddings, speech and transcription
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

func TestEmbeddingsTellQueriesApart(t *testing.T) {
	for _, c := range []struct {
		model, doc, query, task string
	}{
		{"gemini-embedding-2", "title: none | text: a", "task: search result | query: a", ""},
		{"gemini-embedding-001", "a", "a", "RETRIEVAL_QUERY"},
	} {
		s := embedBoth(t, c.model)
		doc := s.bodies[0]["requests"].([]any)[0].(map[string]any)
		query := s.bodies[1]["requests"].([]any)[0].(map[string]any)
		if text(doc) != c.doc || text(query) != c.query || (query["taskType"] != nil) != (c.task != "") || doc["model"] != "models/"+c.model {
			t.Errorf("%s: doc %v, query %v", c.model, doc, query)
		}
	}
}

// embedBoth embeds two texts as documents, then as queries, with model.
func embedBoth(t *testing.T, model string) *server {
	t.Helper()
	s := newServer(t, answer{body: `{"embeddings":[{"values":[0.1,0.2]},{"values":[0.3,0.4]}],"usageMetadata":{}}`})
	e, err := NewEmbedder(Config{Model: model, BaseURL: s.URL, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := e.Embed(context.Background(), []string{"a", "b"})
	if err != nil || len(v) != 2 || v[1][1] != 0.4 {
		t.Fatalf("%s: %v %v", model, v, err)
	}
	if _, err := e.EmbedQuery(context.Background(), []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if s.paths[0] != "/models/"+model+":batchEmbedContents" || e.Model() != model {
		t.Errorf("path %s", s.paths[0])
	}
	return s
}

func text(req map[string]any) string {
	return req["content"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
}

func TestEmbeddingsThatDoNotMatch(t *testing.T) {
	for _, reply := range []string{`{"embeddings":[{"values":[0.1]}]}`, `{"embeddings":[{"values":[0.1]},{"values":[]}]}`, `{"embeddings":[{"values":[1]},{"values":[1,2]}]}`, `nope`} {
		s := newServer(t, answer{body: reply})
		e, _ := NewEmbedder(Config{Model: "gemini-embedding-2", BaseURL: s.URL, APIKey: "k"})
		if _, err := e.Embed(context.Background(), []string{"a", "b"}); !errors.HasCode(err, agent.ErrEmbed) {
			t.Errorf("%s: %v", reply, err)
		}
	}
}

func TestSpeechIsWAV(t *testing.T) {
	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 32)...)
	reply := `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"audio","mime_type":"audio/wav","data":"` + base64.StdEncoding.EncodeToString(wav) + `"}]}]}`
	s := newServer(t, answer{body: reply})
	sy, err := NewSynthesizer(Config{Model: "gemini-3.8-flash-tts", BaseURL: s.URL, APIKey: "k"}, "")
	if err != nil {
		t.Fatal(err)
	}
	audio, mime, err := sy.Synthesize(context.Background(), "Ciao")
	if err != nil || mime != "audio/wav" || len(audio) != len(wav) {
		t.Fatalf("%s %d %v", mime, len(audio), err)
	}
	b := s.bodies[0]
	voice := b["generation_config"].(map[string]any)["speech_config"].([]any)[0].(map[string]any)["voice"]
	if voice != DefaultVoice || b["response_format"].(map[string]any)["type"] != "audio" || b["store"] != false {
		t.Errorf("body %v", b)
	}
}

func TestSpeechRefused(t *testing.T) {
	s := newServer(t, answer{body: `{"status":"completed","steps":[]}`})
	sy, _ := NewSynthesizer(Config{Model: "m", BaseURL: s.URL, APIKey: "k"}, "Puck")
	if _, _, err := sy.Synthesize(context.Background(), strings.Repeat("a", MaxSpeechText+1)); !errors.HasCode(err, agent.ErrProviderInput) {
		t.Errorf("too long: %v", err)
	}
	if _, _, err := sy.Synthesize(context.Background(), "x"); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Errorf("no audio: %v", err)
	}
}

// A transcription model takes the audio alone; another model is asked
// for the transcript in words.
func TestTranscription(t *testing.T) {
	reply := `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"text","text":" Ciao, come stai? "}]}]}`
	for _, model := range []string{"gemini-3.5-transcribe", "gemini-3.8-flash"} {
		s := newServer(t, answer{body: reply})
		tr, _ := NewTranscriber(Config{Model: model, BaseURL: s.URL, APIKey: "k"})
		got, err := tr.Transcribe(context.Background(), []byte("OggS..."), "audio/ogg; codecs=opus")
		if err != nil || got != "Ciao, come stai?" {
			t.Fatalf("%s: %q %v", model, got, err)
		}
		content := s.bodies[0]["input"].([]any)[0].(map[string]any)["content"].([]any)
		audio := content[0].(map[string]any)
		asked := len(content) == 2
		if audio["type"] != "audio" || audio["mime_type"] != "audio/ogg" || asked == strings.Contains(model, "transcribe") {
			t.Errorf("%s: %v", model, content)
		}
	}
	tr, _ := NewTranscriber(Config{Model: "m", APIKey: "k"})
	if _, err := tr.Transcribe(context.Background(), []byte("x"), "text/plain"); !errors.HasCode(err, agent.ErrProviderInput) {
		t.Errorf("not audio: %v", err)
	}
}
