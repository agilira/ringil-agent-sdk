// appworkdir_test.go: the folder serve's chats work in, from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// The app reads the folder, fixed (Documents/Ringil), and opens it on
// this computer; it can no longer move it.
func TestWorkdirFromTheApp(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		var got workdirIO
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK)), &got)
		work, _ := h.c.cwd()
		if got.Dir != work || !got.Open {
			t.Fatalf("GET: %+v", got)
		}
		must(t, call, "POST", "/v1/settings/workdir/open", "", http.StatusNotFound) // 14/12: each work shows its own folder
		must(t, call, "PUT", "/v1/settings/workdir", `{"dir":"/x"}`, http.StatusMethodNotAllowed)
	})
}

// The system's dialog chooses the folder; without one the app is told.
func TestWorkdirPick(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		chosen := filepath.Join(t.TempDir(), "Scelta")
		var start string
		h.c.canPick = func() bool { return true }
		h.c.pickFolder = func(_ context.Context, s, _ string) (string, error) { start = s; return chosen, nil }
		var got struct{ Dir string }
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`, http.StatusOK)), &got)
		if got.Dir != chosen || start == "" {
			t.Fatalf("pick: %+v from %q", got, start)
		}
		h.c.pickFolder = func(context.Context, string, string) (string, error) { return "", nil }
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`, http.StatusOK)), &got)
		if got.Dir != "" {
			t.Fatalf("a closed dialog chose %q", got.Dir)
		}
		h.c.cwd = func() (string, error) { return filepath.Join(h.dir, "moved", "away"), nil }
		h.c.pickFolder = func(_ context.Context, s, _ string) (string, error) { start = s; return "", nil }
		must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`, http.StatusOK)
		if start != h.dir {
			t.Fatalf("a gone folder started at %q, not %q", start, h.dir)
		}
		must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusBadRequest) // only for the scratchpads
		h.c.canPick = func() bool { return false }
		must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`, http.StatusConflict)
	})
}

// In a container the folder is the container's: the app does not open it.
func TestWorkdirInAContainer(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\nserve: {container: true}\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); strings.Contains(got, `"open"`) {
			t.Fatalf("GET: %s", got)
		}
	})
}

// One folder dialog at a time: a second ask while one is open is told so.
func TestWorkdirOnePickAtATime(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		open, release := make(chan struct{}), make(chan struct{})
		h.c.canPick = func() bool { return true }
		h.c.pickFolder = func(context.Context, string, string) (string, error) {
			close(open)
			<-release
			return "", nil
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			call("POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`)
		}()
		<-open
		must(t, call, "POST", "/v1/settings/workdir/pick", `{"for":"scratchpads"}`, http.StatusConflict)
		close(release)
		<-done
	})
}
