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
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The manifest in the binary names every system ringil ships for, each
// file one to trust.
func TestOwnComponentsManifest(t *testing.T) {
	k := ownComponents(nil)
	if len(k.list) != 3 || k.list[0].Name != "ffmpeg" || k.list[1].Name != "python" || k.list[2].Name != "office" {
		t.Fatalf("%+v", k.list)
	}
	for i, c := range k.list {
		if len(k.infos[i].Categories) == 0 {
			t.Errorf("%s: no category", c.Name)
		}
		if c.Name == "office" {
			assertLibrary(t, c)
			continue
		}
		assertEverySystem(t, c)
	}
}

// assertLibrary: c is one archive for every system.
func assertLibrary(t *testing.T, c component.Component) {
	t.Helper()
	f, ok := c.Files[component.Any]
	if sum, err := hex.DecodeString(f.SHA256); !ok || len(c.Files) != 1 || err != nil || len(sum) != sha256.Size || f.Size <= 0 || !strings.HasPrefix(f.URL, "https://") || f.Main == "" || f.Tree == "" {
		t.Errorf("%+v", c)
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
func served(t *testing.T, name string, refusals int32) (*components, string, *atomic.Int32) {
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
		component.Component{Name: name, Version: "1", Files: map[string]component.File{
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
	k, data, asked := served(t, "tool", 2)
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
	k, _, _ := served(t, "tool", 1<<30)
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

// A script that needs Python has it fetched at once, not at the next try,
// and the page says it is there; one that does not never waits for it.
func TestPythonForAScript(t *testing.T) {
	k, _, asked := served(t, "python", 1)
	k.retry = func(int) time.Duration { return time.Hour }
	if exe, err := k.python(t.Context(), false); exe != "" || err != nil || asked.Load() != 0 {
		t.Fatalf("%q %v, %d requests", exe, err, asked.Load())
	}
	defer k.start(t.Context(), slog.New(slog.DiscardHandler))()
	waitState(t, k, componentWaiting)
	exe, err := k.python(t.Context(), true)
	if err != nil || asked.Load() != 2 || k.states()[0].State != componentInstalled {
		t.Fatalf("%v, %d requests, %+v", err, asked.Load(), k.states())
	}
	if got, err := k.python(t.Context(), false); got != exe || err != nil {
		t.Fatalf("%q %v", got, err)
	}
}

// A script stopped while it waits says nothing of an install still going;
// a Python found broken is fetched again by itself.
func TestPythonStateIsTheTrueOne(t *testing.T) {
	k, data, asked := served(t, "python", 0)
	k.turns["python"] <- struct{}{} // another installs it
	k.set("python", func(i *componentInfo) { i.State = componentFetching })
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := k.python(gone, true); err == nil || k.states()[0].State != componentFetching {
		t.Fatalf("%v %+v", err, k.states())
	}
	<-k.turns["python"]
	defer k.start(t.Context(), slog.New(slog.DiscardHandler))()
	waitState(t, k, componentInstalled)
	found, _ := filepath.Glob(filepath.Join(data, "components", "python", "1", "python*"))
	if len(found) != 1 || os.Remove(found[0]) != nil {
		t.Fatalf("installed: %v", found)
	}
	k.broken["python"] <- struct{}{}
	for range 500 {
		if _, err := os.Stat(found[0]); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("not fetched again: %d requests", asked.Load())
}

// The skills' scripts run ringil's Python in every run of the server too.
func TestSkillsRunOwnPython(t *testing.T) {
	h := newHarness(t, "")
	h.c.newSandbox = func() (sandbox.Sandbox, error) { return &stubSandbox{}, nil }
	h.c.components = ownComponents(h.c.dataDir)
	for _, c := range []*cli{h.c, h.c.forRun()} {
		if c.skillOptions().Python == nil {
			t.Fatal("the system's Python")
		}
	}
}

// Regression: a cancelled caller in k.python(ctx, true) does not flip an
// installed component's state to waiting or enqueue a stale broken token.
func TestComponentsPythonCancelledDoesNotMarkWaitingOrWakeFetch(t *testing.T) {
	k, data, _ := served(t, "python", 0)
	defer k.start(t.Context(), slog.New(slog.DiscardHandler))()
	waitState(t, k, componentInstalled)
	// Remove the binary so Ensure cannot short-circuit on the cache if select
	// acquires the turn channel before observing ctx.Done().
	found, _ := filepath.Glob(filepath.Join(data, "components", "python", "1", "python*"))
	if len(found) != 1 || os.Remove(found[0]) != nil {
		t.Fatalf("installed: %v", found)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := k.python(cancelled, true); err == nil {
		t.Fatal("expected cancellation error")
	}
	if got := k.states()[0].State; got != componentInstalled {
		t.Fatalf("state flipped to %q on caller cancel", got)
	}
	select {
	case <-k.broken["python"]:
		t.Fatal("caller cancel enqueued a broken signal")
	default:
	}
}

// A script stopped in the middle of its own fetch leaves no fetch said to be
// going.
func TestAFetchStoppedIsNotGoing(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("prog"))
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	data := t.TempDir()
	k := newComponents(func() (string, error) { return data, nil }, &component.Store{Client: srv.Client()},
		component.Component{Name: "python", Version: "1", Files: map[string]component.File{
			component.Platform(): {URL: srv.URL, SHA256: strings.Repeat("a", 64), Size: 10}}})
	told := k.store.Progress
	k.store.Progress = func(name string, done, total int64) { told(name, done, total); cancel() }
	if _, err := k.python(ctx, true); err == nil || k.states()[0].State != componentWaiting {
		t.Fatalf("%v %+v", err, k.states())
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
		if len(list) != 3 {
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
