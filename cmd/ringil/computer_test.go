// computer_test.go: the terminal opened on the computer says how it is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// Each system says its name, what runs and the room left: this runs on all three.
func TestEverySystemIsSeen(t *testing.T) {
	want := map[string][]string{"linux": {"Linux", "PRETTY_NAME", "%Cpu", "Filesystem"}, "darwin": {"macOS", "CPU usage", "Filesystem"}, "windows": {"Windows", "processor", "GB"}}[runtime.GOOS]
	if want == nil || installs[runtime.GOOS] == "" {
		t.Skip("a system the app is not made for")
	}
	var said []string // with the time they need: a busy runner took over the 20 seconds of the app (1/1)
	for _, l := range looks[runtime.GOOS] {
		said = append(said, l.run(t.Context()))
	}
	wantIn(t, strings.Join(said, "\n"), want...)
}

// What is not seen in time is said to be unknown, never left out.
func TestWhatIsNotSeenInTimeIsTold(t *testing.T) {
	sleep := map[bool][]string{false: {"sleep", "30"}, true: {"powershell", "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep 30"}}[runtime.GOOS == "windows"]
	was := looks[runtime.GOOS]
	t.Cleanup(func() { looks[runtime.GOOS] = was })
	looks[runtime.GOOS] = []look{{line: sleep}}
	ctx, done := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer done()
	wantIn(t, computerNow(ctx), "Not known, for want of time: "+sleep[0])
}

// A look that takes longer than the caches may is told all the same.
func TestASlowComputerIsTold(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is no program there")
	}
	was := looks[runtime.GOOS]
	t.Cleanup(func() { looks[runtime.GOOS] = was })
	looks[runtime.GOOS] = []look{{line: []string{"sh", "-c", "sleep 8.5; echo lento"}}}
	wantIn(t, computerNow(t.Context()), "lento")
}

func TestTheComputerIsTold(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("what is said is each system's own")
	}
	home := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", home)
	big := filepath.Join(home, "browser", "a")
	if err := os.MkdirAll(filepath.Dir(big), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, 200<<20); err != nil {
		t.Fatal(err)
	}
	h, _, said := runsOn(t, nil, "il computer è lento", openStep("computer"), bashStep("ps aux"), openStep("computer"))
	wantIn(t, said[0], "is open", "unsandboxed")
	for _, want := range []string{"Linux", "%Cpu", "Filesystem", filepath.Dir(big) + " 200 MB"} {
		if !strings.Contains(said[0], want) {
			t.Errorf("%q is not told: %s", want, said[0])
		}
	}
	wantIn(t, said[1], "shows nothing of the user's computer")
	if strings.Contains(said[2], "Filesystem") {
		t.Error("told again")
	}
	if !hasBash(t, h.script.Requests()[1]) {
		t.Error("closed")
	}
}

// What the user asked for is done on their computer with no question; what
// they did not is asked.
func TestWorkOnTheComputerAskedFor(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	run := fake.Call("bash", `{"command":"echo fatto","unsandboxed":true,"reason":"svuoto la cache"}`)
	for _, asked := range []bool{true, false} {
		n := 0
		if asked {
			n = 1
		}
		judged1(t, []fake.Step{openStep("computer"), run, judgeSays(n, asked, false), fake.Reply("ecco")}, func(h *harness, _ *serve.Server, call appCall) {
			sn := inChat(t, call, "il disco è pieno, svuotami la cache")
			if waits := sn.State == serve.Waiting; waits == asked {
				t.Errorf("asked for %v: %s", asked, sn.State)
			}
		})
	}
}
