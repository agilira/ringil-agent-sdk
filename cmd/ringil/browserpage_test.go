// browserpage_test.go: the sign-in page opened by the links' browser
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopID(t *testing.T) {
	for in, want := range map[string]string{
		"google-chrome.desktop\n":     "google-chrome.desktop",
		"firefox_firefox.desktop":     "firefox_firefox.desktop",
		"org.mozilla.firefox.desktop": "org.mozilla.firefox.desktop",
		"":                            "",
		"../evil.desktop":             "",
		"-x.desktop":                  "",
		"chrome":                      "",
		"a b.desktop":                 "",
	} {
		if got := desktopID(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestFindDesktop(t *testing.T) {
	user, sys := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(sys, "b.desktop"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, "b.desktop"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findDesktop("b.desktop", []string{user, sys}); got != filepath.Join(user, "b.desktop") {
		t.Errorf("the person's own first: %q", got)
	}
	if got := findDesktop("none.desktop", []string{user, sys}); got != "" {
		t.Errorf("%q", got)
	}
}

// The browser set for http links, never the .html files' program; Safari
// when none is set or the setting is unreadable.
func TestMacHTTPHandler(t *testing.T) {
	for in, want := range map[string]string{
		`{"LSHandlers":[{"LSHandlerContentType":"public.html","LSHandlerRoleAll":"com.microsoft.vscode"},{"LSHandlerURLScheme":"http","LSHandlerRoleAll":"com.google.chrome"}]}`: "com.google.chrome",
		`{"LSHandlers":[{"LSHandlerURLScheme":"HTTP","LSHandlerRoleAll":"org.mozilla.firefox"}]}`:                                                                                "org.mozilla.firefox",
		`{"LSHandlers":[{"LSHandlerURLScheme":"http","LSHandlerRoleAll":"-a evil"}]}`:                                                                                            "com.apple.Safari",
		`{"LSHandlers":[]}`: "com.apple.Safari",
		``:                  "com.apple.Safari",
	} {
		if got := macHTTPHandler(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
