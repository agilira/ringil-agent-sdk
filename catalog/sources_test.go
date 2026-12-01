// sources_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// serve answers the OpenRouter fixture and the built-in rules, or fails
// when down is set.
func serve(t *testing.T, down *atomic.Bool) *Sources {
	t.Helper()
	list, err := os.ReadFile("testdata/openrouter.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case down.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasSuffix(r.URL.Path, "/rules.json"):
			_, _ = w.Write(builtIn)
		default:
			_, _ = w.Write(list)
		}
	}))
	t.Cleanup(srv.Close)
	return &Sources{Dir: t.TempDir(), OpenRouterURL: srv.URL + "/models", RulesURL: srv.URL + "/rules.json", Client: srv.Client()}
}

func TestSources(t *testing.T) {
	down := &atomic.Bool{}
	s := serve(t, down)
	ctx := context.Background()
	m, err := s.OpenRouter(ctx)
	if err != nil || len(m) == 0 {
		t.Fatalf("%d %v", len(m), err)
	}
	r, err := s.Rules(ctx)
	if err != nil || len(r.Providers) == 0 {
		t.Fatalf("%v %v", r, err)
	}
	if len(s.SavedOpenRouter()) == 0 {
		t.Fatal("the saved list is not read")
	}
	// Down, with copies: the copies, no error (they are fresh).
	down.Store(true)
	if m, err := s.OpenRouter(ctx); err != nil || len(m) == 0 {
		t.Fatalf("saved list: %d %v", len(m), err)
	}
}

// Down with no copy: no list, the built-in rules, and the errors said.
func TestSourcesOffline(t *testing.T) {
	down := &atomic.Bool{}
	down.Store(true)
	s := serve(t, down)
	if m, err := s.OpenRouter(context.Background()); m != nil || err == nil {
		t.Fatalf("%v %v", m, err)
	}
	if s.SavedOpenRouter() != nil {
		t.Fatal("a list from nowhere")
	}
	r, err := s.Rules(context.Background())
	if err == nil || r == nil || len(r.Providers) != len(BuiltIn().Providers) {
		t.Fatalf("%v %v", r, err)
	}
}

// An expired copy and a failed download: the old copy, with the error.
func TestSourcesExpiredAndDown(t *testing.T) {
	down := &atomic.Bool{}
	s := serve(t, down)
	now := time.Now()
	s.Now = func() time.Time { return now }
	if _, err := s.OpenRouter(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rules(context.Background()); err != nil {
		t.Fatal(err)
	}
	now = now.Add(48 * time.Hour)
	down.Store(true)
	if m, err := s.OpenRouter(context.Background()); err == nil || len(m) == 0 {
		t.Fatalf("%d %v", len(m), err)
	}
	if r, err := s.Rules(context.Background()); err == nil || len(r.Providers) == 0 {
		t.Fatalf("%v %v", r, err)
	}
}
