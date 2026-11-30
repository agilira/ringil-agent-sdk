// shortcut_unix_test.go: Ringil in the applications menu
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows && !darwin

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Each argument of Exec in double quotes, the specification's escapes
// twice over for \, % doubled; a control character refused.
func TestExecArg(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/ringil":      `"/usr/bin/ringil"`,
		"/home/a b/ringil":     `"/home/a b/ringil"`,
		`--config=/x/"y".yaml`: `"--config=/x/\\"y\\".yaml"`,
		"$HOME`id`":            "\"\\\\$HOME\\\\`id\\\\`\"",
		`a\b`:                  `"a\\\\b"`,
		"100%":                 `"100%%"`,
	} {
		if got, err := execArg(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := execArg("a\nExec=evil"); err == nil {
		t.Fatal("a new line in Exec")
	}
}

// The entry and its icon land in the person's data directory, made anew
// each time; --remove takes both away.
func TestShortcutLinux(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\nserve: {app: "+strconv.Quote(t.TempDir())+"}\n")
	if code := h.run("shortcut"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	desktop := checkDesktop(t, data)
	if code := h.run("--no-memory", "shortcut"); code != exitOK {
		t.Fatalf("again: %s", h.err)
	}
	if b, _ := os.ReadFile(desktop); !strings.Contains(string(b), `"--no-memory=true" app --from-icon`) {
		t.Fatalf("the flags given: %s", b)
	}
	if code := h.run("shortcut", "--remove"); code != exitOK {
		t.Fatalf("remove: %s", h.err)
	}
	if _, err := os.Stat(desktop); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
}

// checkDesktop: the entry runs ringil app with no terminal; the icon is
// there. It says where the entry is.
func checkDesktop(t *testing.T, data string) string {
	t.Helper()
	desktop := filepath.Join(data, "applications", "ringil.desktop")
	b, err := os.ReadFile(desktop)
	if err != nil || !strings.Contains(string(b), "\nExec=\"") || !strings.Contains(string(b), "\" app --from-icon\n") || !strings.Contains(string(b), "Terminal=false") {
		t.Fatalf("%s %v", b, err)
	}
	if svg, err := os.ReadFile(filepath.Join(data, "icons", "hicolor", "scalable", "apps", "ringil.svg")); err != nil || !strings.Contains(string(svg), "<svg") {
		t.Fatalf("icon: %v", err)
	}
	return desktop
}
