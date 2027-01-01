// signinpage_test.go: the sign-in link through a page only its owner reads
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/signin"
)

// A folder others write gets no page: ringil's own does. Once a code is
// spent its page goes, another code's stays.
func TestSignInPageOnlyPrivateAndForgotten(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows the link goes on the command line")
	}
	h, own, shared := pageDirs(t)
	opened := ""
	h.c.openURL = func(p string) error { opened = p; return nil }
	first, second := "http://127.0.0.1:1/signin?code=one", "http://127.0.0.1:1/signin?code=two"
	if err := h.c.openSignIn(first, shared); err != nil || filepath.Dir(opened) != own {
		t.Fatalf("a shared folder: %v %q", err, opened)
	}
	one := opened
	if err := h.c.openSignIn(second, own); err != nil || opened == one {
		t.Fatalf("%v %q", err, opened)
	}
	h.c.forgetSignInPage("one")
	if _, err := os.Lstat(one); !os.IsNotExist(err) {
		t.Fatalf("the spent page stayed: %v", err)
	}
	if _, err := os.Lstat(opened); err != nil {
		t.Fatalf("another code's page went: %v", err)
	}
}

// pageDirs: a harness, ringil's own folder, and a folder others write.
func pageDirs(t *testing.T) (h *harness, own, shared string) {
	t.Helper()
	h = newHarness(t, "")
	own, err := h.c.stateDir()
	if err != nil || os.MkdirAll(own, 0o700) != nil {
		t.Fatal(own, err)
	}
	shared = t.TempDir()
	if err := os.Chmod(shared, 0o777); err != nil { // #nosec G302 -- the case under test
		t.Fatal(err)
	}
	return h, own, shared
}

// An opener failure removes the page it wrote; expired pages are swept
// when a new one is written while fresh pages stay.
func TestSignInPageCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows no sign-in page is written")
	}
	h, own, _ := pageDirs(t)
	h.c.openURL = func(string) error { return os.ErrNotExist }
	if err := h.c.openSignIn("http://127.0.0.1:1/signin?code=fail", own); err == nil {
		t.Fatal("openSignIn succeeded despite opener failure")
	}
	if _, err := os.Lstat(filepath.Join(own, signin.Page("fail"))); !os.IsNotExist(err) {
		t.Fatalf("failed openSignIn left page behind: %v", err)
	}
	stale, err := signin.Write("http://127.0.0.1:1/signin?code=stale", own)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-20 * time.Minute)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	fresh, err := signin.Write("http://127.0.0.1:1/signin?code=fresh", own)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Fatalf("expired page stayed: %v", err)
	}
	if _, err := os.Lstat(fresh); err != nil {
		t.Fatalf("fresh page went: %v", err)
	}
}
