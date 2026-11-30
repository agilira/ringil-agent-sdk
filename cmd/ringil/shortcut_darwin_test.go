// shortcut_darwin_test.go: Ringil.app in ~/Applications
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

func TestShellQuote(t *testing.T) {
	if got := shellQuote(`/a b/it's`); got != `'/a b/it'\''s'` {
		t.Fatal(got)
	}
}

// Ringil.app: a runnable script that opens the app, its icon, its plist;
// --remove takes it away, and leaves an app that is not ringil's.
func TestShortcutMac(t *testing.T) {
	h := newHarness(t, "")
	writeConfig(t, h.dir, "models: [openai:m]\nserve: {app: "+strconv.Quote(t.TempDir())+"}\n")
	t.Setenv("HOME", h.dir)
	if code := h.run("shortcut"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	app := checkBundle(t, filepath.Join(h.dir, "Applications", "Ringil.app"))
	if code := h.run("shortcut", "--remove"); code != exitOK {
		t.Fatalf("remove: %s", h.err)
	}
	if _, err := os.Stat(app); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	// an app of the name, not ringil's (its icon too): never written over
	// nor removed
	if err := os.MkdirAll(filepath.Join(app, "Contents", "Resources"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Resources", "ringil.icns"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := h.run("shortcut", "--remove"); code == exitOK {
		t.Fatal("an app not ringil's was removed")
	}
	if code := h.run("shortcut"); code == exitOK {
		t.Fatal("an app not ringil's was written over")
	}
}

// checkBundle: a runnable script that opens the app, the icon, the plist.
func checkBundle(t *testing.T, app string) string {
	t.Helper()
	script := filepath.Join(app, "Contents", "MacOS", "Ringil")
	b, err := os.ReadFile(script)
	info, _ := os.Stat(script)
	if err != nil || !strings.HasPrefix(string(b), "#!/bin/sh\nexec '") || !strings.HasSuffix(string(b), "' app --from-icon\n") || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("%s %v", b, err)
	}
	for _, f := range []string{"Info.plist", "Resources/ringil.icns", "Resources/" + bundleMarker} {
		if _, err := os.Stat(filepath.Join(app, "Contents", f)); err != nil {
			t.Fatal(err)
		}
	}
	return app
}
