// appworkdir_test.go: the folder serve's chats work in, from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
		var opened string
		h.c.openFolder = func(dir string) error { opened = dir; return nil }
		must(t, call, "POST", "/v1/settings/workdir/open", "", http.StatusNoContent)
		if opened != work {
			t.Fatalf("opened %q, not %q", opened, work)
		}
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
		h.c.openFolder = func(string) error { t.Fatal("opened in a container"); return nil }
		must(t, call, "POST", "/v1/settings/workdir/open", "", http.StatusConflict)
	})
}

// The dialog of each system, with the start folder and the title as its
// arguments, never in its script.
func TestPickerCommand(t *testing.T) {
	none := func(string) (string, error) { return "", os.ErrNotExist }
	odd := `C:\x'; rm -rf $env:HOME`
	win := pickerCommand(context.Background(), "windows", odd, "t", none)
	if win == nil || strings.Contains(strings.Join(win.Args, " "), odd) || !slices.Contains(win.Env, "RINGIL_PICK_START="+odd) {
		t.Errorf("windows: the folder must go by the environment: %v", win)
	}
	mac := pickerCommand(context.Background(), "darwin", odd, "t", none)
	if mac == nil || mac.Args[len(mac.Args)-2] != odd || strings.Contains(mac.Args[2], odd) {
		t.Errorf("darwin: the folder must be an argument of the script: %v", mac)
	}
}

// On Linux the dialog there is: zenity, else kdialog, else none.
func TestPickerCommandLinux(t *testing.T) {
	none := func(string) (string, error) { return "", os.ErrNotExist }
	zenity := func(n string) (string, error) {
		if n == "zenity" {
			return "/usr/bin/zenity", nil
		}
		return "", os.ErrNotExist
	}
	if cmd := pickerCommand(context.Background(), "linux", "/home/u", "t", zenity); cmd == nil || cmd.Args[0] != "/usr/bin/zenity" {
		t.Errorf("linux with zenity: %v", cmd)
	}
	if slices.Contains(pickerCommand(context.Background(), "linux", "", "t", zenity).Args, "--filename=/") {
		t.Error("zenity without a start folder started at /")
	}
	if cmd := pickerCommand(context.Background(), "linux", "/home/u", "t", none); cmd != nil {
		t.Errorf("linux with no dialog: %v", cmd)
	}
}

// A dialog closed is told from one that could not open, on each system.
func TestPickerCancelled(t *testing.T) {
	for _, c := range []struct {
		goos   string
		code   int
		stderr string
		want   bool
	}{
		{"darwin", 1, "execution error: User canceled. (-128)", true},
		{"darwin", 1, "No user interaction allowed. (-1713)", false},
		{"linux", 1, "Gtk-Message: mapped without a transient parent", true},
		{"linux", 255, "cannot open display", false},
		{"windows", 1, "", false},
	} {
		if got := cancelled(c.goos, c.code, c.stderr); got != c.want {
			t.Errorf("%s %d %q: %v", c.goos, c.code, c.stderr, got)
		}
	}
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
