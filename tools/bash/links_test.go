// links_test.go: links granted inside a grant, told by real paths
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package bash

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// A home behind a link (macOS: /var -> /private/var): the links granted
// in it make no second mount at one path, and a link's secrets stay
// hidden in the home (CI 02/12: "mount targets must be distinct").
func TestLinksInsideAHomeBehindALink(t *testing.T) {
	realDir := t.TempDir()
	link := filepath.Join(t.TempDir(), "var")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"home/sdk/go1", "home/code/proj"} {
		if err := os.MkdirAll(filepath.Join(realDir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real, at := func(p string) string { return filepath.Join(realDir, p) }, func(p string) string { return filepath.ToSlash(filepath.Join(link, p)) }
	out := linksInside([]sandbox.Mount{
		{Source: real("home"), Target: at("home")},
		{Source: real("home/sdk/go1"), Target: at("home/sdk/current")},
		{Source: real("home/sdk/go1"), Target: at("home/latest")},
		{Source: real("home/code/proj"), Target: at("home/proj"), Hide: []string{".env"}},
	})
	if len(out) != 1 || out[0].Target != at("home") {
		t.Fatalf("%+v", out)
	}
	if !covers(out[0].Hide, "code/proj/.env") {
		t.Fatalf("hide %v", out[0].Hide)
	}
	twoLinksToOnePlace(t, real("home"), at)
}

// Two links to one place outside: one mount, at its own path, hiding
// what both hid.
func twoLinksToOnePlace(t *testing.T, home string, at func(string) string) {
	outside := t.TempDir()
	out := linksInside([]sandbox.Mount{
		{Source: home, Target: at("home")},
		{Source: outside, Target: at("home/a"), Hide: []string{"k"}},
		{Source: outside, Target: at("home/b"), Hide: []string{"k2"}},
	})
	if len(out) != 2 || out[1].Target != "" || out[1].Source != outside || !covers(out[1].Hide, "k") || !covers(out[1].Hide, "k2") {
		t.Fatalf("%+v", out)
	}
}
