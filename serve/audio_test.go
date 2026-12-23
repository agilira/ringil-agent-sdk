// audio_test.go: voice for an app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

type heard struct{ mime string }

func (h *heard) Transcribe(_ context.Context, audio []byte, mime string) (string, error) {
	h.mime = mime
	return "dictated " + string(audio), nil
}

type spoken struct{}

func (spoken) Synthesize(_ context.Context, text string) ([]byte, string, error) {
	return []byte("OggS" + text), "audio/ogg", nil
}

func voiceAPI(t *testing.T, v Voice) *api {
	t.Helper()
	return newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Voice: v})
}

func (a *api) send(method, path, ctype, body string, auth bool) (int, http.Header, string) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(body))
	if auth {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", ctype)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(out)
}

// A recording becomes text, text becomes audio; the app learns which
// halves are on.
func TestVoice(t *testing.T) {
	h := &heard{}
	a := voiceAPI(t, Voice{
		Transcriber: func(context.Context) (agent.Transcriber, error) { return h, nil },
		Synthesizer: func(context.Context) (agent.Synthesizer, error) { return spoken{}, nil },
	})
	if _, _, out := a.send("GET", "/v1/audio", "", "", true); !strings.Contains(out, `"transcribe":true`) || !strings.Contains(out, `"speech":true`) {
		t.Fatalf("info %s", out)
	}
	code, _, out := a.send("POST", "/v1/audio/transcriptions", "audio/webm;codecs=opus", "hello", true)
	if code != http.StatusOK || !strings.Contains(out, `"text":"dictated hello"`) || h.mime != "audio/webm" {
		t.Fatalf("transcribe %d %s %q", code, out, h.mime)
	}
	code, hdr, out := a.send("POST", "/v1/audio/speech", "application/json", `{"text":"ciao"}`, true)
	if code != http.StatusOK || out != "OggSciao" || !speechHeaders(hdr) {
		t.Fatalf("speech %d %v %q", code, hdr, out)
	}
}

// speechHeaders: spoken audio is said as such, never kept nor taken by
// another site.
func speechHeaders(h http.Header) bool {
	return h.Get("Content-Type") == "audio/ogg" && h.Get("Cache-Control") == "no-store" &&
		h.Get("Cross-Origin-Resource-Policy") == "same-origin"
}

type badSynth struct{ mime string }

func (b badSynth) Synthesize(_ context.Context, _ string) ([]byte, string, error) {
	return []byte("<html>"), b.mime, nil
}

// cutSynth's audio breaks off after its first sound.
type cutSynth struct{ spoken }

func (cutSynth) SynthesizeStream(context.Context, string) (io.ReadCloser, string, error) {
	return io.NopCloser(io.MultiReader(strings.NewReader("ID3first"), iotest.ErrReader(io.ErrUnexpectedEOF))), "audio/mpeg", nil
}

// Speech cut off breaks the answer, so an app never takes it for the
// whole; what came before is sent at once.
func TestSpeechCutOffIsSaid(t *testing.T) {
	a := voiceAPI(t, Voice{Synthesizer: func(context.Context) (agent.Synthesizer, error) { return cutSynth{}, nil }})
	req, _ := http.NewRequest("POST", a.url+"/v1/audio/speech", strings.NewReader(`{"text":"ciao"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got, err := io.ReadAll(resp.Body); err == nil || string(got) != "ID3first" {
		t.Fatalf("%q %v", got, err)
	}
}

// clientCancelSynth sends its first chunk then waits until ctx is cancelled.
type clientCancelSynth struct {
	spoken
	started chan struct{}
	done    chan struct{}
}

func (b clientCancelSynth) SynthesizeStream(ctx context.Context, _ string) (io.ReadCloser, string, error) {
	pr, pw := io.Pipe()
	go func() {
		defer close(b.done)
		_, _ = io.WriteString(pw, "ID3first")
		close(b.started)
		<-ctx.Done()
		_ = pw.CloseWithError(ctx.Err())
	}()
	return pr, "audio/mpeg", nil
}

func TestSpeechClientCancelDoesNotPanic(t *testing.T) {
	b := clientCancelSynth{started: make(chan struct{}), done: make(chan struct{})}
	a := voiceAPI(t, Voice{Synthesizer: func(context.Context) (agent.Synthesizer, error) { return b, nil }})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "POST", a.url+"/v1/audio/speech", strings.NewReader(`{"text":"ciao"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	<-b.started
	cancel()
	_ = resp.Body.Close()
	select {
	case <-b.done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not stop after client cancel")
	}
}

func TestSpeechSanitizesContentType(t *testing.T) {
	for _, m := range []string{"text/html", ""} {
		a := voiceAPI(t, Voice{Synthesizer: func(context.Context) (agent.Synthesizer, error) { return badSynth{m}, nil }})
		code, hdr, _ := a.send("POST", "/v1/audio/speech", "application/json", `{"text":"ciao"}`, true)
		if code != http.StatusOK || hdr.Get("Content-Type") != "application/octet-stream" || hdr.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Fatalf("%q: code=%d ct=%q csp=%q", m, code, hdr.Get("Content-Type"), hdr.Get("Content-Security-Policy"))
		}
	}
}

func TestVoiceRefusals(t *testing.T) {
	on := voiceAPI(t, Voice{
		Transcriber: func(context.Context) (agent.Transcriber, error) { return &heard{}, nil },
		Synthesizer: func(context.Context) (agent.Synthesizer, error) { return spoken{}, nil },
	})
	off := voiceAPI(t, Voice{})
	for name, c := range map[string]struct {
		a                 *api
		path, ctype, body string
		auth              bool
		code              int
	}{
		"not audio":        {on, "/v1/audio/transcriptions", "text/plain", "x", true, http.StatusUnsupportedMediaType},
		"empty recording":  {on, "/v1/audio/transcriptions", "audio/ogg", "", true, http.StatusBadRequest},
		"too long to say":  {on, "/v1/audio/speech", "application/json", `{"text":"` + strings.Repeat("a", maxSpokenText+1) + `"}`, true, http.StatusBadRequest},
		"nothing to say":   {on, "/v1/audio/speech", "application/json", `{"text":"  "}`, true, http.StatusBadRequest},
		"no token":         {on, "/v1/audio/transcriptions", "audio/ogg", "x", false, http.StatusUnauthorized},
		"no transcription": {off, "/v1/audio/transcriptions", "audio/ogg", "x", true, http.StatusNotFound},
		"no speech":        {off, "/v1/audio/speech", "application/json", `{"text":"x"}`, true, http.StatusNotFound},
	} {
		if code, _, out := c.a.send("POST", c.path, c.ctype, c.body, c.auth); code != c.code {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	if _, _, out := off.send("GET", "/v1/audio", "", "", true); !strings.Contains(out, `"transcribe":false`) {
		t.Errorf("off info %s", out)
	}
}

type blockingSynth struct {
	started chan struct{}
	release chan struct{}
}

func (b blockingSynth) Synthesize(ctx context.Context, text string) ([]byte, string, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
		return []byte("OggS" + text), "audio/ogg", nil
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
}

// Regression: /v1/audio/speech shares the upload concurrency slot (MaxRuns) so
// parallel requests cannot allocate unbounded 25 MiB audio buffers.
func TestSpeechConcurrencyLimited(t *testing.T) {
	bs := blockingSynth{started: make(chan struct{}, 1), release: make(chan struct{})}
	a := newAPI(t, Config{
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})},
		MaxRuns:  1,
		Voice:    Voice{Synthesizer: func(context.Context) (agent.Synthesizer, error) { return bs, nil }},
	})
	done := make(chan int, 1)
	go func() {
		code, _, _ := a.send("POST", "/v1/audio/speech", "application/json", `{"text":"one"}`, true)
		done <- code
	}()
	<-bs.started
	code, hdr, _ := a.send("POST", "/v1/audio/speech", "application/json", `{"text":"two"}`, true)
	close(bs.release)
	first := <-done
	if first != http.StatusOK || code != http.StatusTooManyRequests || hdr.Get("Retry-After") != "1" {
		t.Fatalf("first=%d second=%d retry-after=%q", first, code, hdr.Get("Retry-After"))
	}
}

type refusedInput struct {
	err error
}

func (r refusedInput) Transcribe(context.Context, []byte, string) (string, error) {
	return "", r.err
}

// A recording the model refuses as input (HTTP 400: silence, a press by
// mistake) is nothing heard: an empty text, no error shown (21/12, Antonio).
// Other ErrProviderInput cases (404, bad model 400, local validation) still
// fail with 502 Bad Gateway.
func TestTranscriptionOfSilenceIsNothingHeard(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{
			name: "400 silence",
			err:  errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest),
			want: http.StatusOK,
		},
		{
			name: "404 wrong endpoint or model",
			err:  errors.New(agent.ErrProviderInput, "request refused (404)").WithContext("status", http.StatusNotFound),
			want: http.StatusBadGateway,
		},
		{
			name: "400 invalid model",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "Invalid model"),
			want: http.StatusBadGateway,
		},
		{
			name: "400 too short audio",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "Audio file is too short. Minimum audio length is 0.1 seconds."),
			want: http.StatusOK,
		},
		{
			name: "400 no words",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "ASR_RESPONSE_HAVE_NO_WORDS"),
			want: http.StatusOK,
		},
		{
			name: "400 empty, not of the audio",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "messages must not be empty"),
			want: http.StatusBadGateway,
		},
		{
			name: "400 invalid format",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "Invalid file format"),
			want: http.StatusBadGateway,
		},
		{
			name: "400 size limit exceeded",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "Maximum content size limit exceeded"),
			want: http.StatusBadGateway,
		},
		{
			name: "400 invalid api key",
			err:  agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", http.StatusBadRequest), "Invalid API key"),
			want: http.StatusBadGateway,
		},
		{
			name: "local validation error without status",
			err:  errors.New(agent.ErrProviderInput, "the audio must be 1 byte to 14 MiB"),
			want: http.StatusBadGateway,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t, Config{
				Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})},
				Voice:    Voice{Transcriber: func(context.Context) (agent.Transcriber, error) { return refusedInput{err: tc.err}, nil }},
			})
			code, _, out := a.send("POST", "/v1/audio/transcriptions", "audio/webm", "OggS", true)
			if code != tc.want {
				t.Fatalf("got %d (%s), want %d", code, out, tc.want)
			}
			if tc.want == http.StatusOK && !strings.Contains(out, `"text":""`) {
				t.Fatalf("expected empty text, got %s", out)
			}
		})
	}
}

type warmed struct {
	heard
	n atomic.Int32
}

func (w *warmed) Warm(context.Context) { w.n.Add(1) }

// The microphone opening warms the transcription model, answered at once
// (21/12: the first piece of a dictation paid for the connection).
func TestWarmVoice(t *testing.T) {
	w := &warmed{}
	a := newAPI(t, Config{
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})},
		Voice:    Voice{Transcriber: func(context.Context) (agent.Transcriber, error) { return w, nil }},
	})
	code, _, _ := a.send("POST", "/v1/audio/warm", "", "", true)
	if code != http.StatusNoContent {
		t.Fatalf("status %d", code)
	}
	for i := 0; w.n.Load() == 0 && i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if w.n.Load() != 1 {
		t.Fatalf("warmed %d times", w.n.Load())
	}
}

type blockingWarmer struct {
	heard
	started chan struct{}
	release chan struct{}
}

func (b *blockingWarmer) Warm(ctx context.Context) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
	case <-ctx.Done():
	}
}

type warmedSynth struct {
	n atomic.Int32
}

func (w *warmedSynth) Synthesize(context.Context, string) ([]byte, string, error) {
	return []byte("OggS"), "audio/ogg", nil
}

func (w *warmedSynth) Warm(context.Context) { w.n.Add(1) }

// Regression: a ?speech warm-up arriving while a transcription warm-up is
// already in flight must still warm the synthesizer.
func TestWarmVoiceSpeechNotDroppedWhileTranscriberWarms(t *testing.T) {
	bt := &blockingWarmer{started: make(chan struct{}, 1), release: make(chan struct{})}
	ws := &warmedSynth{}
	a := newAPI(t, Config{
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})},
		Voice: Voice{
			Transcriber: func(context.Context) (agent.Transcriber, error) { return bt, nil },
			Synthesizer: func(context.Context) (agent.Synthesizer, error) { return ws, nil },
		},
	})
	if code, _, _ := a.send("POST", "/v1/audio/warm", "", "", true); code != http.StatusNoContent {
		t.Fatalf("first warm status %d", code)
	}
	select {
	case <-bt.started:
	case <-time.After(time.Second):
		t.Fatalf("transcriber warm did not start")
	}
	if code, _, _ := a.send("POST", "/v1/audio/warm?speech", "", "", true); code != http.StatusNoContent {
		t.Fatalf("speech warm status %d", code)
	}
	for i := 0; ws.n.Load() == 0 && i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	close(bt.release)
	if ws.n.Load() != 1 {
		t.Fatalf("synthesizer warmed %d times, want 1", ws.n.Load())
	}
}
