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
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// The app reads the folder, sets one (kept in ringil.yaml, for serve's
// next start), and goes back to the default; what is no folder for the
// chats is refused.
func TestWorkdirFromTheApp(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		var got workdirIO
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK)), &got)
		if got.Default != filepath.Join(h.dir, "Documents", "Ringil") || got.Dir == "" || got.Fixed != "" {
			t.Fatalf("GET: %+v", got)
		}
		chosen := filepath.Join(t.TempDir(), "Lavori")
		body, _ := json.Marshal(map[string]string{"dir": chosen})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusNoContent)
		data, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml"))
		if !strings.Contains(string(data), "workdir: "+chosen) {
			t.Fatalf("not kept in ringil.yaml:\n%s", data)
		}
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK)), &got)
		if got.Set != chosen {
			t.Fatalf("not read back: %+v", got)
		}
		must(t, call, "PUT", "/v1/settings/workdir", `{"dir":""}`, http.StatusNoContent)
		if data, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml")); strings.Contains(string(data), "workdir") {
			t.Fatalf("the default kept a workdir:\n%s", data)
		}
		for _, bad := range []string{"relative/x", filepath.Join(h.dir, "ringil", "x"), filepath.Join(t.TempDir(), ".ssh"), "/tmp/a\x00b"} {
			body, _ := json.Marshal(map[string]string{"dir": bad})
			must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusBadRequest)
		}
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
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusOK)), &got)
		if got.Dir != chosen || start == "" {
			t.Fatalf("pick: %+v from %q", got, start)
		}
		h.c.pickFolder = func(context.Context, string, string) (string, error) { return "", nil }
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusOK)), &got)
		if got.Dir != "" {
			t.Fatalf("a closed dialog chose %q", got.Dir)
		}
		h.c.cwd = func() (string, error) { return filepath.Join(h.dir, "moved", "away"), nil }
		h.c.pickFolder = func(_ context.Context, s, _ string) (string, error) { start = s; return "", nil }
		must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusOK)
		if start != h.dir {
			t.Fatalf("a gone folder started at %q, not %q", start, h.dir)
		}
		h.c.canPick = func() bool { return false }
		must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusConflict)
	})
}

// In a container the mounts decide: the app cannot change the folder.
func TestWorkdirFixedInAContainer(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\nserve: {container: true}\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); !strings.Contains(got, `"fixed":"container"`) {
			t.Fatalf("GET: %s", got)
		}
		must(t, call, "PUT", "/v1/settings/workdir", `{"dir":"/x"}`, http.StatusConflict)
		must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusConflict)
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

// A folder that would stop serve's next start is refused when it is set;
// the default is kept as the default (no restart for it).
func TestWorkdirUsableAndDefault(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		file := filepath.Join(t.TempDir(), "a-file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]string{"dir": file})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusBadRequest)
		body, _ = json.Marshal(map[string]string{"dir": filepath.Join(h.dir, "Documents", "Ringil")})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusNoContent)
		if data, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml")); strings.Contains(string(data), "workdir") {
			t.Fatalf("the default was written as a folder:\n%s", data)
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
			call("POST", "/v1/settings/workdir/pick", "")
		}()
		<-open
		must(t, call, "POST", "/v1/settings/workdir/pick", "", http.StatusConflict)
		close(release)
		<-done
	})
}

// Fixed, the file's folder is not what the next start takes: not told.
func TestWorkdirFixedHidesSet(t *testing.T) {
	// an absolute path on every system, quoted for Windows' backslashes
	set := strconv.Quote(filepath.Join(t.TempDir(), "x"))
	appAPIFlags(t, nil, "models: [openai:m]\nserve: {container: true, workdir: "+set+"}\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); strings.Contains(got, `"set"`) {
			t.Fatalf("GET: %s", got)
		}
	})
}

// Without a ringil.yaml to write to, PUT makes no folder on disk.
func TestWorkdirNoSideEffectWithoutFile(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		h.c.settings = nil
		missing := filepath.Join(t.TempDir(), "not-made")
		body, _ := json.Marshal(map[string]string{"dir": missing})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusConflict)
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatalf("folder made without a settings file: %v", err)
		}
	})
}

// A path whose holding folder is not there (a drive not plugged in) is
// refused and makes nothing; the folder missing at start is no longer
// told once another is chosen.
func TestWorkdirMissingDriveAndNewChoice(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		gone := filepath.Join(t.TempDir(), "usb", "Ringil")
		body, _ := json.Marshal(map[string]string{"dir": gone})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusBadRequest)
		if _, err := os.Stat(filepath.Dir(gone)); err == nil {
			t.Fatal("a missing drive's path was made on this disk")
		}
		h.c.workdirMissing = gone
		h.c.settings.current.Load().Serve.Workdir = gone // as serve found it at its start
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); !strings.Contains(got, `"missing"`) {
			t.Fatalf("not told missing: %s", got)
		}
		other := filepath.Join(t.TempDir(), "Altra")
		body, _ = json.Marshal(map[string]string{"dir": other})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusNoContent)
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); strings.Contains(got, `"missing"`) {
			t.Fatalf("still missing after another was chosen: %s", got)
		}
		h.c.settings.current.Load().Serve.Workdir = gone
		plugBack(t, gone)
		if got := must(t, call, "GET", "/v1/settings/workdir", "", http.StatusOK); strings.Contains(got, `"missing"`) {
			t.Fatalf("still missing once plugged back: %s", got)
		}
	})
}
