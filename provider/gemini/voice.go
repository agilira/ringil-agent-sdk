// voice.go: Gemini speaking (its TTS models) and hearing (any model that
// reads audio, its transcription models first)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// Bounds of the voice: the text spoken at once, the audio heard (a
// request is 20 MB at most, in base64), a reply read back.
const (
	MaxSpeechText = 4096
	maxHeard      = 14 << 20
	maxVoiceReply = 48 << 20
	// DefaultVoice is the voice of Google's examples.
	DefaultVoice = "Kore"
)

// voiceTimeout bounds one synthesis or transcription; a variable for
// tests.
var voiceTimeout = 2 * time.Minute

type synthesizer struct {
	*client
	voice string
}

// NewSynthesizer returns a Synthesizer for cfg.Model (a Gemini TTS model,
// such as gemini-3.8-flash-tts) speaking with voice (DefaultVoice when
// empty), in WAV.
func NewSynthesizer(cfg Config, voice string) (agent.Synthesizer, error) {
	c, err := newClient(cfg, "google", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	if voice == "" {
		voice = DefaultVoice
	}
	if !validHeaderValue(voice) || len(voice) > 64 {
		return nil, configError("the voice is a name")
	}
	return &synthesizer{c, voice}, nil
}

// Synthesize implements [agent.Synthesizer].
func (s *synthesizer) Synthesize(ctx context.Context, text string) ([]byte, string, error) {
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > MaxSpeechText {
		return nil, "", errors.New(agent.ErrProviderInput, "speech needs 1 to 4096 characters of text")
	}
	req := wireRequest{
		Model:            s.cfg.Model,
		Input:            []step{{Type: stepUser, Content: []block{{Type: blockText, Text: text}}}},
		ResponseFormat:   &responseFormat{Type: blockAudio, MIMEType: "audio/wav"},
		GenerationConfig: &genConfig{SpeechConfig: []speechVoice{{Voice: s.voice}}},
	}
	blocks, err := s.interact(ctx, req)
	if err != nil {
		return nil, "", err
	}
	for _, b := range blocks {
		if b.Type != blockAudio {
			continue
		}
		audio, err := base64.StdEncoding.DecodeString(b.Data)
		if err != nil || len(audio) == 0 {
			break
		}
		return audio, audioType(audio, b.MIMEType), nil
	}
	return nil, "", errors.New(agent.ErrProviderResponse, "the speech reply has no audio")
}

// audioType is the audio's MIME type, from its bytes, else its label.
func audioType(data []byte, label string) string {
	if sniffed := http.DetectContentType(data); sniffed == "audio/wave" {
		return "audio/wav" // its usual name, which players and the app know
	} else if strings.HasPrefix(sniffed, "audio/") {
		return sniffed
	}
	return cmpOr(strings.ToLower(label), "audio/wav")
}

type transcriber struct {
	*client
}

// NewTranscriber returns a Transcriber for cfg.Model: a transcription
// model (gemini-3.5-transcribe), which takes the audio alone, or any
// model that reads audio, asked for the transcript in words.
func NewTranscriber(cfg Config) (agent.Transcriber, error) {
	c, err := newClient(cfg, "google", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	return &transcriber{c}, nil
}

// transcribeAsk is what a model that is not a transcription model is
// asked.
const transcribeAsk = "Transcribe this audio exactly, in its own language. Reply with the transcript only."

// Transcribe implements [agent.Transcriber].
func (t *transcriber) Transcribe(ctx context.Context, audio []byte, mime string) (string, error) {
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if len(audio) == 0 || len(audio) > maxHeard || !strings.HasPrefix(mime, "audio/") {
		return "", errors.New(agent.ErrProviderInput, "the audio must be 1 byte to 14 MiB, of an audio type")
	}
	content := []block{{Type: blockAudio, MIMEType: mime, Data: base64.StdEncoding.EncodeToString(audio)}}
	if !strings.Contains(t.cfg.Model, "transcribe") {
		content = append(content, block{Type: blockText, Text: transcribeAsk})
	}
	blocks, err := t.interact(ctx, wireRequest{Model: t.cfg.Model, Input: []step{{Type: stepUser, Content: content}}})
	if err != nil {
		return "", err
	}
	var text strings.Builder
	for _, b := range blocks {
		if b.Type == blockText {
			text.WriteString(b.Text)
		}
	}
	return strings.TrimSpace(text.String()), nil
}

// interact makes one interaction, not streamed, and returns the blocks of
// its answer.
func (c *client) interact(ctx context.Context, req wireRequest) ([]block, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	ctx, cancel := httpcall.WithTimeout(ctx, voiceTimeout)
	defer cancel()
	resp, err := c.post(ctx, "/interactions", body, nil)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxVoiceReply+1))
	if cerr := httpcall.CloseError(resp); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, httpcall.NetworkError(ctx, err)
	}
	return answerBlocks(data)
}

// answerBlocks are the blocks of a completed interaction's answer.
func answerBlocks(data []byte) ([]block, error) {
	var reply struct {
		Status string `json:"status"`
		Steps  []step `json:"steps"`
	}
	if len(data) > maxVoiceReply || json.Unmarshal(data, &reply) != nil || reply.Status != "completed" {
		return nil, errors.New(agent.ErrProviderResponse, "the reply is not a completed interaction")
	}
	var out []block
	for _, s := range reply.Steps {
		if s.Type == stepOutput {
			out = append(out, s.Content...)
		}
	}
	return out, nil
}
