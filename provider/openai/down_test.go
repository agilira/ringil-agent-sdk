// down_test.go: a server that hangs or cuts its reply, for every kind of call
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

// Audit 22/12: speech, hearing and embeddings gave a bare "deadline
// exceeded" or an unread reply, so no other model was asked and no circuit
// opened.
func TestHangingAndCutRepliesAreTheProviders(t *testing.T) {
	es, st, tt := embedTimeout, speechTimeout, transcribeTimeout
	embedTimeout, speechTimeout, transcribeTimeout = 100*time.Millisecond, 100*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { embedTimeout, speechTimeout, transcribeTimeout = es, st, tt })
	hang := func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}
	cut := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", "100000")
		_, _ = w.Write(append([]byte("ID3"), make([]byte, 2000)...))
	}
	for name, h := range map[string]http.HandlerFunc{"hang": hang, "cut": cut} {
		srv := httptest.NewServer(h)
		t.Cleanup(srv.Close)
		cfg := Config{BaseURL: srv.URL, Model: "m", AllowHTTP: true}
		sy, _ := NewSynthesizer(cfg, "")
		tr, _ := NewTranscriber(cfg)
		em, _ := NewEmbedder(cfg)
		for kind, call := range map[string]func() error{
			"speech":     func() error { _, _, err := sy.Synthesize(context.Background(), "x"); return err },
			"stream":     func() error { return readAll(sy) },
			"transcribe": func() error { _, err := tr.Transcribe(context.Background(), []byte("OggS"), "audio/ogg"); return err },
			"embed":      func() error { _, err := em.Embed(context.Background(), []string{"x"}); return err },
		} {
			if err := call(); !errors.HasCode(err, agent.ErrProviderUnavailable) && !errors.HasCode(err, agent.ErrProviderInterrupted) {
				t.Errorf("%s, %s: %v", name, kind, err)
			}
		}
	}
}

func readAll(s agent.Synthesizer) error {
	audio, _, err := agent.SpeechStream(context.Background(), s, "x")
	if err != nil {
		return err
	}
	defer func() { _ = audio.Close() }()
	_, err = io.ReadAll(audio)
	return err
}
