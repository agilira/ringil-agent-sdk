// shortcut_windows_test.go: Ringil in the Start menu, and the launcher
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The launcher (windowed), its target and the icon in ringil's own
// folder; Ringil.lnk in the Start menu; --remove takes the link away.
func TestShortcutWindows(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("makes and removes the Start menu's Ringil.lnk: on CI only")
	}
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\nserve: {app: "+strconv.Quote(t.TempDir())+"}\n")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if code := h.run("shortcut"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	checkLauncher(t)
	_, lnk, _ := strings.Cut(h.err.String(), "Ringil is in the system's menu: ")
	lnk, _, _ = strings.Cut(lnk, "\n")
	lnk = strings.TrimSpace(lnk)
	if _, err := os.Stat(lnk); err != nil || !strings.HasSuffix(lnk, "Ringil.lnk") {
		t.Fatalf("%q: %v", lnk, err)
	}
	if code := h.run("shortcut", "--remove"); code != exitOK {
		t.Fatalf("remove: %s", h.err)
	}
	if _, err := os.Stat(lnk); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}

// The launcher says what went wrong: a broken target, ringil moved.
func TestLauncherTarget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, launcherTarget)
	if msg := runTarget(path); !strings.Contains(msg, "broken") {
		t.Fatal(msg)
	}
	if err := os.WriteFile(path, []byte(`{"exe":"C:\\nowhere\\ringil.exe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if msg := runTarget(path); !strings.Contains(msg, "not at") {
		t.Fatal(msg)
	}
	if launchFromIcon() {
		t.Fatal("the test program taken for the launcher")
	}
}

// checkLauncher: the launcher (windowed), its target, the icon.
func checkLauncher(t *testing.T) {
	t.Helper()
	dir, err := launcherDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{launcherName, launcherTarget, "ringil.ico"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	w, _ := os.ReadFile(filepath.Join(dir, launcherName))
	if sub, err := subsystemAt(w); err != nil || w[sub] != peWindows {
		t.Fatalf("the launcher is not windowed: %v", err)
	}
}
