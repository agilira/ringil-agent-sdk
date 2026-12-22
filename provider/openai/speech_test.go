// speech_test.go: text to speech against a fake endpoint
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

func TestSynthesize(t *testing.T) {
	var got map[string]string
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &got)
		_, _ = io.WriteString(w, "OggS-audio")
	}))
	defer srv.Close()
	notAudio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html>proxy login</html>")
	}))
	defer notAudio.Close()
	s, err := NewSynthesizer(Config{BaseURL: srv.URL + "/v1", Model: "tts-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	audio, mime, err := s.Synthesize(context.Background(), "ciao")
	if err != nil || string(audio) != "OggS-audio" || mime != "audio/ogg" {
		t.Fatalf("%q %q %v", audio, mime, err)
	}
	want := map[string]string{"model": "tts-1", "input": "ciao", "voice": "alloy", "response_format": "opus"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q", k, got[k])
		}
	}
	if path != "/v1/audio/speech" {
		t.Fatalf("path %s", path)
	}
	bad, _ := NewSynthesizer(Config{BaseURL: notAudio.URL, Model: "tts-1"}, "")
	if _, _, err := bad.Synthesize(context.Background(), "ciao"); !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Fatalf("a web page taken as speech: %v", err)
	}
}

func TestSynthesizeRefusesBadText(t *testing.T) {
	s, err := NewSynthesizer(Config{BaseURL: "http://127.0.0.1:1", Model: "tts-1"}, "nova")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", "  ", strings.Repeat("a", MaxSpeechText+1)} {
		if _, _, err := s.Synthesize(context.Background(), text); !errors.HasCode(err, agent.ErrProviderInput) {
			t.Errorf("%d characters taken", len(text))
		}
	}
}

func TestSpeechType(t *testing.T) {
	wav := append([]byte("RIFF\x40\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00"), make([]byte, 32)...)
	rawMP3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 32)...)
	pcm := []byte{0x00, 0x01, 0x02, 0x80, 0xff, 0x7f, 0x00, 0x00}
	for name, c := range map[string]struct {
		data  []byte
		label string
		want  string
	}{
		"ogg":              {[]byte("OggS...."), "", "audio/ogg"},
		"id3":              {[]byte("ID3\x03\x00\x00\x00\x00\x00\x00"), "application/octet-stream", "audio/mpeg"},
		"raw mp3 frame":    {rawMP3, "application/octet-stream", "audio/mpeg"},
		"wav":              {wav, "audio/wav; rate=24000", "audio/wav"},
		"raw pcm":          {pcm, "audio/pcm; rate=24000", "audio/pcm"},
		"html":             {[]byte("<html>"), "text/html", ""},
		"html spoof audio": {[]byte("<html>proxy error</html>"), "audio/mpeg", ""},
		"json spoof audio": {[]byte(`{"error":"bad"}`), "audio/wav", ""},
		"text spoof audio": {[]byte("not audio"), "audio/wav; rate=24000", ""},
		"html spoof pcm":   {[]byte("<html>no</html>"), "audio/pcm", ""},
	} {
		if got := speechType(c.data, c.label); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// OpenRouter has no Opus (its schema: mp3, pcm, wav; Qwen's voices mp3 or
// pcm): there speech is asked in mp3, elsewhere in Opus.
func TestSynthesizeFormatByHost(t *testing.T) {
	for base, want := range map[string]string{
		"https://openrouter.ai/api/v1": "mp3",
		"https://OpenRouter.ai/api/v1": "mp3",
		"https://api.openai.com/v1":    "opus",
	} {
		s, err := NewSynthesizer(Config{BaseURL: base, Model: "m", KeyFunc: func(context.Context) (string, error) { return "k", nil }}, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := s.(*synthesizer).format; got != want {
			t.Errorf("%s: %s", base, got)
		}
	}
}

// streamed asks speech of a server that sends a first piece, waits for it
// to be heard, then ends the audio or cuts it off.
func streamed(t *testing.T, cut bool) (rest string, err error) {
	t.Helper()
	first := "OggS" + strings.Repeat("a", speechPeek)
	heard := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, first)
		_ = http.NewResponseController(w).Flush()
		<-heard
		if cut {
			panic(http.ErrAbortHandler)
		}
		_, _ = io.WriteString(w, "end")
	}))
	defer srv.Close()
	s, err := NewSynthesizer(Config{BaseURL: srv.URL + "/v1", Model: "tts-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	audio, mime, err := agent.SpeechStream(context.Background(), s, "ciao")
	if err != nil || mime != speechMIME {
		t.Fatalf("%q %v", mime, err)
	}
	defer func() { _ = audio.Close() }()
	got := make([]byte, len(first))
	_, err = io.ReadFull(audio, got)
	close(heard)
	if err != nil || string(got) != first {
		t.Fatalf("not while it is made: %v", err)
	}
	data, err := io.ReadAll(audio)
	return string(data), err
}

// The audio is given while the server still makes it, and one cut off is
// an error, never a shorter reading (22/12).
func TestSynthesizeStream(t *testing.T) {
	if rest, err := streamed(t, false); err != nil || rest != "end" {
		t.Fatalf("%q %v", rest, err)
	}
	if rest, err := streamed(t, true); err == nil {
		t.Fatalf("cut off, taken for the whole: %q", rest)
	}
}

// Canceling the caller's context while waiting for the first byte or
// mid-stream preserves a context/network error instead of masking it as
// ErrProviderResponse.
func TestSynthesizePreservesCancelError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", speechMIME)
		_, _ = io.WriteString(w, "OggS")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	s, err := NewSynthesizer(Config{BaseURL: srv.URL + "/v1", Model: "tts-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		cancel()
	}()
	if _, _, err := agent.SpeechStream(ctx, s, "ciao"); err == nil || errors.HasCode(err, agent.ErrProviderResponse) {
		t.Fatalf("SynthesizeStream err = %v, want non-ErrProviderResponse", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	started := make(chan struct{})
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", speechMIME)
		_, _ = io.WriteString(w, "OggS"+strings.Repeat("a", speechPeek))
		_ = http.NewResponseController(w).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer srv2.Close()
	s2, err := NewSynthesizer(Config{BaseURL: srv2.URL + "/v1", Model: "tts-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		<-started
		cancel2()
	}()
	if _, _, err := s2.Synthesize(ctx2, "ciao"); err == nil || errors.HasCode(err, agent.ErrProviderResponse) {
		t.Fatalf("Synthesize err = %v, want non-ErrProviderResponse", err)
	}
}
