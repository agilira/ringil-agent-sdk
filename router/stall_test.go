// stall_test.go: a model that only keeps the line alive is left
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package router

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/provider/fallback"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
)

// keepAlive answers a stream with keep-alive comments only, never a word
// (03/12: Bedrock, for a model that did not answer).
func keepAlive(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	for {
		if _, err := io.WriteString(w, ": keep-alive\n\n"); err != nil {
			return
		}
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// A model that keeps the line alive and says nothing is cut at its stall
// timeout, and the next model answers: the run never hangs on it.
func TestKeepAlivesHandOver(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(keepAlive))
	defer srv.Close()
	silent, err := openai.New(openai.Config{BaseURL: srv.URL, Model: "m", APIKey: "k", AllowHTTP: true, StallTimeout: 150 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	r, err := New([]Candidate{
		{Name: "cloud", Model: "m", Provider: silent, Caps: text},
		{Name: "reserve", Model: "r", Provider: fake.New(fake.Reply("from the reserve")), Caps: text},
	}, Config{Fallback: fallback.Config{}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := r.Generate(context.Background(), &agent.Request{Messages: []agent.Message{agent.UserText("hi")}}, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Message.Text() != "from the reserve" || resp.Provider != "reserve" || len(resp.Switched) != 1 {
		t.Fatalf("%+v", resp)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("handed over after %v", took)
	}
}
