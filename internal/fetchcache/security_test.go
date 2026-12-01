// security_test.go: the cache at its limits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package fetchcache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// FuzzRead: whatever the file holds (damaged, changed by hand), reading
// it never panics, and what comes back is a document check accepted.
func FuzzRead(f *testing.F) {
	f.Add([]byte(`{"fetched":"2026-12-01T00:00:00Z","source":"https://x.example","body":{"data":[1]}}`))
	f.Add([]byte(`{"body":null}`))
	f.Add([]byte(`{"fetched":"9999-12-31T23:59:59Z","body":"x"}`))
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, b []byte) {
		c := &Cache{Path: filepath.Join(dir, "doc.json"), URL: "https://x.example", Max: 1 << 16, Code: code, What: "the list"}
		if err := os.WriteFile(c.Path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := c.read(accept)
		if err == nil && accept(s.Body) != nil {
			t.Fatalf("%q accepted", s.Body)
		}
	})
}

// A copy dated in the future is not fresh: it is downloaded again.
func TestFutureCopyNotFresh(t *testing.T) {
	c := &Cache{URL: "https://x.example", Now: time.Now}
	if c.fresh(saved{Source: c.URL, Fetched: time.Now().Add(time.Hour)}) {
		t.Fatal("a copy from the future is fresh")
	}
	if !c.fresh(saved{Source: c.URL, Fetched: time.Now().Add(-time.Hour)}) {
		t.Fatal("an hour-old copy is not fresh")
	}
}

// A document rich in <, > and & is saved at its own size, so a document
// near the limit can still be read back.
func TestSavedAtItsSize(t *testing.T) {
	body := `{"data":[1],"s":"` + strings.Repeat("<>&", 1000) + `"}`
	c := &Cache{Path: filepath.Join(t.TempDir(), "doc.json"), URL: "https://x.example", Max: int64(len(body)), Code: code, What: "the list"}
	if err := c.write(saved{Fetched: time.Now(), Source: c.URL, Body: []byte(body)}); err != nil {
		t.Fatal(err)
	}
	if s, err := c.read(accept); err != nil || string(s.Body) != body {
		t.Fatalf("%v", err)
	}
}
