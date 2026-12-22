// speech.go: an OpenAI-compatible /audio/speech endpoint
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// Bounds of speech: the text the main APIs take, and the audio read back.
const (
	MaxSpeechText   = 4096
	maxSpeechReply  = 25 << 20
	defaultVoice    = "alloy"
	speechMIME      = "audio/ogg" // Opus in Ogg: what chat apps play as a voice message
	speechFormat    = "opus"
	speechAcceptHdr = "audio/ogg, audio/opus, audio/mpeg, application/octet-stream"
	// openRouterHost speaks mp3, pcm or wav only (its /audio/speech
	// schema; Qwen's voices mp3 or pcm): there the answer is mp3, which
	// chat apps send as audio, not as a voice message
	openRouterHost   = "openrouter.ai"
	openRouterFormat = "mp3"
)

// speechTimeout bounds one synthesis; a variable for tests.
var speechTimeout = time.Minute

type synthesizer struct {
	*provider
	voice  string
	format string // response_format: Opus, or mp3 where Opus is not spoken
}

// NewSynthesizer returns a Synthesizer for cfg.Model (tts-1, gpt-4o-mini-tts,
// kokoro...) at cfg.BaseURL + "/audio/speech", speaking with voice
// (default "alloy"), in Opus (mp3 at OpenRouter, which has no Opus);
// with the same key, header and transport rules as New.
// Warm opens the connection to the endpoint, as the transcriber's.
func (s *synthesizer) Warm(ctx context.Context) { s.warm(ctx) }

func NewSynthesizer(cfg Config, voice string) (agent.Synthesizer, error) {
	endpoint, err := endpointURL(cfg.BaseURL, cfg.AllowHTTP)
	if err != nil {
		return nil, err
	}
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, configError("base URL does not parse")
	}
	u.Path = strings.TrimSuffix(u.Path, "/chat/completions") + "/audio/speech"
	if voice == "" {
		voice = defaultVoice
	}
	format := speechFormat
	if u.Scheme == "https" && strings.EqualFold(u.Hostname(), openRouterHost) {
		format = openRouterFormat
	}
	cfg.Headers = cloneHeaders(cfg.Headers)
	return &synthesizer{&provider{cfg: cfg, endpoint: u.String(), client: noRedirectClient(cfg.Client)}, voice, format}, nil
}

// Synthesize implements [agent.Synthesizer].
func (s *synthesizer) Synthesize(ctx context.Context, text string) ([]byte, string, error) {
	audio, mime, err := s.SynthesizeStream(ctx, text)
	if err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(audio)
	if cerr := audio.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		if errors.HasCode(err, agent.ErrProviderResponse) {
			return nil, "", err
		}
		if ctx.Err() != nil {
			return nil, "", httpcall.NetworkError(ctx, err)
		}
		return nil, "", unreadSpeech()
	}
	return data, mime, nil
}

// SynthesizeStream implements [agent.SpeechStreamer].
func (s *synthesizer) SynthesizeStream(ctx context.Context, text string) (io.ReadCloser, string, error) {
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > MaxSpeechText {
		return nil, "", errors.New(agent.ErrProviderInput, "speech needs 1 to 4096 characters of text")
	}
	body, err := json.Marshal(map[string]string{"model": s.cfg.Model, "input": text, "voice": s.voice, "response_format": s.format})
	if err != nil {
		return nil, "", errors.Wrap(err, agent.ErrProviderConfig, "request cannot be encoded")
	}
	ctx, cancel := context.WithTimeout(ctx, speechTimeout)
	resp, err := s.askSpeech(ctx, body)
	if err != nil {
		cancel()
		return nil, "", err
	}
	audio := &speechBody{Reader: bufio.NewReaderSize(resp.Body, speechPeek), body: resp.Body, cancel: cancel}
	head, err := audio.Peek(speechPeek)
	if err != nil && !stderrors.Is(err, io.EOF) {
		_ = audio.Close()
		return nil, "", httpcall.NetworkError(ctx, err)
	}
	if len(head) == 0 {
		_ = audio.Close()
		return nil, "", unreadSpeech()
	}
	mime := speechType(head, resp.Header.Get("Content-Type"))
	if mime == "" {
		_ = audio.Close()
		return nil, "", errors.New(agent.ErrProviderResponse, "the speech reply is not audio")
	}
	return audio, mime, nil
}

func (s *synthesizer) askSpeech(ctx context.Context, body []byte) (*http.Response, error) {
	key, err := s.apiKey(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderConfig, "request cannot be built")
	}
	s.setHeaders(req, key)
	req.Header.Set("Accept", speechAcceptHdr)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, httpcall.NetworkError(ctx, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, httpcall.WithSecondary(httpcall.StatusError(resp), httpcall.CloseError(resp))
	}
	return resp, nil
}

func unreadSpeech() error {
	return errors.New(agent.ErrProviderResponse, "the speech reply could not be read")
}

// speechPeek is how much of a reply says what audio it is.
const speechPeek = 512

// speechBody is a reply's audio as it comes, at most maxSpeechReply.
type speechBody struct {
	*bufio.Reader
	body   io.Closer
	cancel context.CancelFunc
	read   int
}

func (b *speechBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if b.read += n; b.read > maxSpeechReply {
		return 0, unreadSpeech()
	}
	return n, err
}

// WriteTo hides the reader's own, which would pass the bound by.
func (b *speechBody) WriteTo(w io.Writer) (int64, error) {
	return io.Copy(w, struct{ io.Reader }{b})
}

func (b *speechBody) Close() error {
	defer b.cancel()
	return b.body.Close()
}

// speechType is the audio's MIME type, from its bytes (Opus in Ogg, as
// asked; servers that ignore the format send other audio). Header-only
// fallback is allowed solely for headerless raw PCM when bytes sniff as
// opaque binary, never for HTML/JSON/text claiming an audio Content-Type.
func speechType(data []byte, label string) string {
	if bytes.HasPrefix(data, []byte("OggS")) {
		return speechMIME
	}
	if a, err := agent.Audio(data); err == nil {
		return a.MIME
	}
	sniffed := http.DetectContentType(data)
	if strings.HasPrefix(sniffed, "audio/") {
		return sniffed
	}
	if label = strings.ToLower(strings.TrimSpace(strings.Split(label, ";")[0])); sniffed == "application/octet-stream" && (label == "audio/pcm" || label == "audio/l16") {
		return label
	}
	return ""
}
