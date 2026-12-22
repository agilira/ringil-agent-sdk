// components_test.go: the programs ringil runs beside itself
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/component"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The manifest in the binary names every system ringil ships for, each
// file one to trust.
func TestOwnComponentsManifest(t *testing.T) {
	k := ownComponents(nil)
	if len(k.list) != 2 || k.list[0].Name != "ffmpeg" || k.list[1].Name != "python" {
		t.Fatalf("%+v", k.list)
	}
	for i, c := range k.list {
		if len(k.infos[i].Categories) == 0 {
			t.Errorf("%s: no category", c.Name)
		}
		assertEverySystem(t, c)
	}
}

func assertEverySystem(t *testing.T, c component.Component) {
	t.Helper()
	for _, p := range []string{"linux/amd64", "linux/arm64", "windows/amd64", "darwin/amd64", "darwin/arm64"} {
		f, ok := c.Files[p]
		if sum, err := hex.DecodeString(f.SHA256); !ok || err != nil || len(sum) != sha256.Size || f.Size <= 0 || !strings.HasPrefix(f.URL, "https://") {
			t.Errorf("%s %s: %+v", c.Name, p, f)
		}
		if archive := c.Name == "python"; archive != (f.Exe != "" && f.Tree != "") {
			t.Errorf("%s %s: %+v", c.Name, p, f)
		}
	}
}

// served is a component served by a test server, refused the first
// refusals times.
func served(t *testing.T, refusals int32) (*components, string, *atomic.Int32) {
	t.Helper()
	body := bytes.Repeat([]byte("program "), 40_000)
	var asked atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) <= refusals {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(body)
	data := t.TempDir()
	k := newComponents(func() (string, error) { return data, nil }, &component.Store{Client: srv.Client()},
		component.Component{Name: "tool", Version: "1", Files: map[string]component.File{
			component.Platform(): {URL: srv.URL + "/tool", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}}})
	k.retry = func(int) time.Duration { return time.Millisecond }
	return k, data, &asked
}

func waitState(t *testing.T, k *components, want string) componentInfo {
	t.Helper()
	for range 500 {
		if s := k.states()[0]; s.State == want {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("state %+v, want %s", k.states(), want)
	return componentInfo{}
}

// Fetched by itself, tried again when it fails, and once there never
// fetched again.
func TestComponentsFetchedByThemselves(t *testing.T) {
	k, data, asked := served(t, 2)
	stop := k.start(t.Context(), slog.New(slog.DiscardHandler))
	got := waitState(t, k, componentInstalled)
	stop()
	if got.Done != got.Size || got.Size == 0 || asked.Load() != 3 {
		t.Fatalf("%+v after %d requests", got, asked.Load())
	}
	found, _ := filepath.Glob(filepath.Join(data, "components", "tool", "1", "tool*"))
	if len(found) != 1 {
		t.Fatalf("installed: %v", found)
	}
	stop = k.start(t.Context(), slog.New(slog.DiscardHandler))
	waitState(t, k, componentInstalled)
	stop()
	if asked.Load() != 3 {
		t.Fatalf("fetched again: %d requests", asked.Load())
	}
}

// serve ends at once while a component waits to be tried again.
func TestComponentsStopWhileWaiting(t *testing.T) {
	k, _, _ := served(t, 1<<30)
	k.retry = func(int) time.Duration { return time.Hour }
	stop := k.start(context.Background(), slog.New(slog.DiscardHandler))
	waitState(t, k, componentWaiting)
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serve waits for the component")
	}
}

func TestComponentNotForThisSystem(t *testing.T) {
	k := newComponents(func() (string, error) { return t.TempDir(), nil }, &component.Store{}, component.Component{Name: "tool", Version: "1"})
	defer k.start(t.Context(), slog.New(slog.DiscardHandler))()
	waitState(t, k, componentMissing)
}

// Regression: an invalid manifest is terminal and transitions to missing
// without retrying forever.
func TestComponentsStopOnBadManifest(t *testing.T) {
	bad := component.Component{
		Name:    "tool",
		Version: "1",
		Files: map[string]component.File{
			component.Platform(): {
				URL:    "http://insecure.example/tool",
				SHA256: strings.Repeat("a", 64),
				Size:   10,
			},
		},
	}
	k := newComponents(func() (string, error) { return t.TempDir(), nil }, &component.Store{}, bad)
	k.retry = func(int) time.Duration {
		t.Error("retried a bad manifest")
		return time.Hour
	}
	defer k.start(t.Context(), slog.New(slog.DiscardHandler))()
	waitState(t, k, componentMissing)
}

func TestComponentRetry(t *testing.T) {
	for failed, want := range map[int]time.Duration{1: 30 * time.Second, 2: time.Minute, 7: 30 * time.Minute, 1000: 30 * time.Minute} {
		if got := componentRetry(failed); got != want {
			t.Errorf("after %d: %v, want %v", failed, got, want)
		}
	}
}

func TestComponentsAPI(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		if got := strings.TrimSpace(must(t, call, "GET", "/v1/components", "", http.StatusOK)); got != "[]" {
			t.Fatalf("a ringil with none: %s", got)
		}
		h.c.components = ownComponents(h.c.dataDir)
		var list []componentInfo
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/components", "", http.StatusOK)), &list)
		if len(list) != 2 {
			t.Fatalf("%+v", list)
		}
		for _, i := range list {
			if !slices.Equal(i.Categories, []string{"required"}) || i.State != componentChecking {
				t.Errorf("%+v", i)
			}
			assertComponentPage(t, i, must(t, call, "GET", "/v1/components/"+i.Name, "", http.StatusOK))
		}
		missing := must(t, call, "GET", "/v1/components/other", "", http.StatusNotFound)
		if !strings.Contains(missing, "COMPONENT_NOT_FOUND") {
			t.Fatalf("expected JSON COMPONENT_NOT_FOUND, got %q", missing)
		}
		if _, err := os.Stat(filepath.Join(h.dir, "data", "components")); err == nil {
			t.Fatal("asking what there is fetched it")
		}
	})
}

// Its page is whole, and its changelog the installed version's: with a new
// manifest, its docs too.
func assertComponentPage(t *testing.T, i componentInfo, body string) {
	t.Helper()
	var page componentDetails
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	title, _, _ := strings.Cut(page.Changelog, "\n")
	if page.Readme == "" || !strings.HasSuffix(title, " "+i.Version) {
		t.Errorf("%s: readme or changelog not of %s: %q", i.Name, i.Version, title)
	}
	if page.Author == "" || page.License == "" || !strings.HasPrefix(page.Project, "https://") || !strings.HasPrefix(page.Source, "https://") {
		t.Errorf("%s: %+v", i.Name, page.componentAbout)
	}
}
