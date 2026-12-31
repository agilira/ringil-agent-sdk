// bash_windows_test.go: the agent's commands on Windows, end to end
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// 22/12: the agent looked for bash there, and every command failed.
func TestCommandsOnWindows(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(me.HomeDir, "ringil test ")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	input, _ := json.Marshal(map[string]string{"command": "'città' > a.txt; Get-Content a.txt"})
	h := newHarness(t, "", fake.Call("bash", string(input)), fake.Reply("ok"))
	t.Setenv("USERPROFILE", me.HomeDir) // the sandbox's own ledger is there, not in testhome's
	t.Setenv("LOCALAPPDATA", filepath.Join(me.HomeDir, "AppData", "Local"))
	h.c.newSandbox = sandbox.Posix // as the program sets it
	if code := h.run("run", "--workspace", dir, "use the terminal"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	last := h.script.Requests()[1].Messages
	got, _ := json.Marshal(last[len(last)-1])
	if !strings.Contains(string(got), `città`) || strings.Contains(h.err.String(), "wants to run") {
		t.Fatalf("%s\n%s", got, h.err)
	}
}
