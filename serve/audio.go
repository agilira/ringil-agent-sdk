// audio.go: voice for an app, speech to text and text to speech
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	stderrors "errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Bounds of the voice routes: the audio of one recording, the text of one
// spoken answer (an app reads a long answer in parts).
const (
	maxAudio      = 25 << 20
	maxSpokenText = 4096
)

// audioTypes are what a browser records and the transcription APIs take.
var audioTypes = map[string]bool{
	"audio/webm": true, "audio/ogg": true, "audio/opus": true, "audio/mpeg": true, "audio/mp3": true,
	"audio/wav": true, "audio/x-wav": true, "audio/mp4": true, "audio/m4a": true, "audio/x-m4a": true,
}

// Voice is what the voice routes use, asked at each request so that a
// model changed in the settings counts at once: nil, or one that answers
// nil, means that half of the voice is off.
type Voice struct {
	Transcriber func(ctx context.Context) (agent.Transcriber, error)
	Synthesizer func(ctx context.Context) (agent.Synthesizer, error)
}

func (v Voice) transcriber(ctx context.Context) (agent.Transcriber, error) {
	if v.Transcriber == nil {
		return nil, nil
	}
	return v.Transcriber(ctx)
}

func (v Voice) synthesizer(ctx context.Context) (agent.Synthesizer, error) {
	if v.Synthesizer == nil {
		return nil, nil
	}
	return v.Synthesizer(ctx)
}

// audioInfo says which halves of the voice are on, for an app to show or
// hide its microphone and its speaker.
func (s *Server) audioInfo(w http.ResponseWriter, r *http.Request) {
	t, terr := s.cfg.Voice.transcriber(r.Context())
	sy, serr := s.cfg.Voice.synthesizer(r.Context())
	respond(w, http.StatusOK, map[string]bool{"transcribe": terr == nil && t != nil, "speech": serr == nil && sy != nil})
}

// warmVoice gets the voice ready, answered at once: the transcription
// model's connection opened as the microphone opens, and the speaking
// one's with ?speech (the voice mode reads the reply), so the first piece
// said does not wait for them (21/12: 2.8 s cold, 1.2 s warm). Each half
// runs at most one warm-up at a time so a ?speech warm is never dropped
// while transcription is already warming.
func (s *Server) warmVoice(w http.ResponseWriter, r *http.Request) {
	s.warm(&s.warmTrans, func(ctx context.Context) (any, error) {
		return s.cfg.Voice.transcriber(ctx)
	})
	if r.URL.Query().Has("speech") {
		s.warm(&s.warmSpeak, func(ctx context.Context) (any, error) {
			return s.cfg.Voice.synthesizer(ctx)
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

// warm warms the model made, in the background, unless one is warming
// already (going) or the server is closing.
func (s *Server) warm(going *atomic.Bool, made func(context.Context) (any, error)) {
	if s.ctx.Err() != nil || !going.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer going.Store(false)
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		defer cancel()
		if m, err := made(ctx); err == nil {
			agent.Warm(ctx, m)
		}
	}()
}

// transcribe turns a recording into text: the body is the audio, its
// Content-Type the format.
func (s *Server) transcribe(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !audioTypes[media] {
		failure(w, http.StatusUnsupportedMediaType, fail(ErrInput, "send the recording as audio/webm, ogg, mpeg, wav or mp4"))
		return
	}
	t, ok := s.transcriberFor(w, r)
	if !ok {
		return
	}
	release, ok := s.upload(w)
	if !ok {
		return
	}
	defer release()
	audio, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAudio))
	if err != nil || len(audio) == 0 {
		failure(w, http.StatusBadRequest, fail(ErrInput, "the recording is empty or larger than 25 MiB"))
		return
	}
	text, err := t.Transcribe(r.Context(), audio, media)
	if err != nil && !NothingHeard(err) {
		failure(w, http.StatusBadGateway, fail("SERVE_VOICE", "the transcription failed: "+agent.ModelMessage(err)))
		return
	}
	// refused as input: a recording with no speech in it (a press by
	// mistake, silence) is nothing heard, never an error to show (text is
	// "" then)
	respond(w, http.StatusOK, map[string]string{"text": text})
}

// transcriberFor is the transcription model, or the failure said in w.
func (s *Server) transcriberFor(w http.ResponseWriter, r *http.Request) (agent.Transcriber, bool) {
	t, err := s.cfg.Voice.transcriber(r.Context())
	switch {
	case err != nil:
		failure(w, http.StatusInternalServerError, fail("SERVE_VOICE", "the transcription model cannot be set up: "+agent.ModelMessage(err)))
		return nil, false
	case t == nil:
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no transcription model is set (transcribe: in the settings)"))
		return nil, false
	}
	return t, true
}

type speechIn struct {
	Text string `json:"text"`
}

// synthesizerFor is the speech model, or the failure said in w.
func (s *Server) synthesizerFor(w http.ResponseWriter, r *http.Request) (agent.Synthesizer, bool) {
	sy, err := s.cfg.Voice.synthesizer(r.Context())
	switch {
	case err != nil:
		failure(w, http.StatusInternalServerError, fail("SERVE_VOICE", "the speech model cannot be set up: "+agent.ModelMessage(err)))
		return nil, false
	case sy == nil:
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no speech model is set (speech: in the settings)"))
		return nil, false
	}
	return sy, true
}

// speak turns text into audio, answered as the audio itself.
func (s *Server) speak(w http.ResponseWriter, r *http.Request) {
	var in speechIn
	if !readJSON(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > maxSpokenText {
		failure(w, http.StatusBadRequest, fail(ErrInput, "the text to speak is 1 to 4096 characters: read a long answer in parts"))
		return
	}
	sy, ok := s.synthesizerFor(w, r)
	if !ok {
		return
	}
	release, ok := s.upload(w)
	if !ok {
		return
	}
	defer release()
	audio, kind, err := agent.SpeechStream(r.Context(), sy, text)
	if err != nil {
		failure(w, http.StatusBadGateway, fail("SERVE_VOICE", "the speech failed: "+agent.ModelMessage(err)))
		return
	}
	defer func() { _ = audio.Close() }()
	w.Header().Set("Content-Type", safeAudioType(kind))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(flushed{w, http.NewResponseController(w)}, audio); err != nil && r.Context().Err() == nil {
		panic(http.ErrAbortHandler) // cut off, never taken for the whole
	}
}

// flushed sends each write at once: audio played while it is made.
type flushed struct {
	w  io.Writer
	rc *http.ResponseController
}

func (f flushed) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err == nil {
		_ = f.rc.Flush() // a writer that cannot flush sends it at the end
	}
	return n, err
}

func safeAudioType(kind string) string {
	media, _, err := mime.ParseMediaType(kind)
	if err == nil && strings.HasPrefix(media, "audio/") {
		return media
	}
	return "application/octet-stream"
}

// NothingHeard reports whether err is a provider 400 rejecting silent,
// empty, or too-short audio input, excluding local validation errors,
// other HTTP statuses (404/422/501), and real 400 errors (bad model,
// unsupported format, size limit, auth).
func NothingHeard(err error) bool {
	if !errors.HasCode(err, agent.ErrProviderInput) || providerStatus(err) != http.StatusBadRequest {
		return false
	}
	said := strings.ToLower(strings.TrimSpace(agent.ProviderSaid(err)))
	if said == "" || strings.Contains(said, "have_no_words") { // Qwen's ASR_RESPONSE_HAVE_NO_WORDS (23/12)
		return true
	}
	return !containsAny(said, "model", "format", "unsupported", "size", "limit", "large", "key", "auth") &&
		containsAny(said, "too short", "minimum audio", "no speech", "silence", "silent", "empty audio", "audio is empty", "audio file is empty")
}

// providerStatus is the HTTP status the provider answered err with, 0 none.
func providerStatus(err error) int {
	var e *errors.Error
	if !stderrors.As(err, &e) {
		return 0
	}
	code, _ := e.Context["status"].(int)
	return code
}

// containsAny says s holds one of words.
func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
