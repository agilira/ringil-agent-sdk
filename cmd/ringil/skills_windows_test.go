// skills_windows_test.go: what the skills' scripts see on Windows
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// Audit 22/12: Node's folder there is in Program Files, and all of it was
// shown to the scripts; System32 too, when ringil started in it.
func TestSkillOptionsOnWindows(t *testing.T) {
	h := newHarness(t, "")
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", me.HomeDir) // the sandbox's own ledger is there, not in testhome's
	t.Setenv("LOCALAPPDATA", filepath.Join(me.HomeDir, "AppData", "Local"))
	h.c.newSandbox = sandbox.Posix
	h.c.components = &components{}
	apps := filepath.Join(t.TempDir(), "nodejs")
	if err := os.MkdirAll(apps, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps, "node.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", apps)
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	h.c.cwd = func() (string, error) { return system, nil }
	o := h.c.skillOptions()
	if o.NoScripts || o.Python == nil {
		t.Fatalf("no scripts: %+v", o)
	}
	if len(o.Mounts) != 0 || len(o.Runtimes) != 0 || len(o.MountsFunc()) != 0 {
		t.Fatalf("shown: %+v %+v %+v", o.Mounts, o.Runtimes, o.MountsFunc())
	}
}
