//go:build desktop

// desktop_recover_test.go: the window's door, what it opens and when it asks
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// doorTo is a door open to an app that answers status, with its own clock;
// what it opens ("" the app's start), and how to open it: "asks" when it
// asks, "no" when it says the
// app did not open.
func doorTo(t *testing.T, status int) (*door, *time.Time, func() string) {
	t.Helper()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	t.Cleanup(app.Close)
	now := time.Unix(1_800_000_000, 0)
	d := &door{key: "KEY", now: func() time.Time { return now }, app: app.URL,
		relink: func() (string, error) { return "APP/signin?code=c", nil },
		looks:  func() (string, string) { return "it", "system" }}
	link, shut, err := d.serve()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(shut)
	return d, &now, func() string {
		page, code := doorGet(t, link)
		if code != http.StatusOK || !strings.Contains(page, "Riprova") {
			t.Fatalf("no door: %d %s", code, page)
		}
		if !strings.Contains(page, "  ask();") {
			return "asks"
		}
		to, code := doorGet(t, link+"ready")
		if code != http.StatusOK {
			return "no"
		}
		return strings.TrimPrefix(strings.TrimPrefix(to, "APP/signin?code=c#ringil-desktop=KEY"), "&to=")
	}
}

func doorGet(t *testing.T, link string) (string, int) {
	t.Helper()
	resp, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), resp.StatusCode
}

// Each fall, this long after the one before, and what follows it.
func TestPageFalls(t *testing.T) {
	type fall struct {
		after time.Duration
		file  string
		want  string
	}
	const a, closed = "%2Fchat%2Fa", "%2Fchat%2Fa%3Ffile%3Dclosed"
	for name, falls := range map[string][]fall{
		"once":                     {{0, "", a}},
		"same file again":          {{0, "f", a}, {5 * time.Minute, "f", closed}},
		"same file much later":     {{0, "f", a}, {11 * time.Minute, "f", a}},
		"another file":             {{0, "f", a}, {5 * time.Minute, "g", a}},
		"three at once":            {{0, "", a}, {30 * time.Second, "", a}, {30 * time.Second, "", "asks"}},
		"each as it is opened":     {{0, "", a}, {pageIn + doorIn, "", a}, {pageIn + doorIn, "", "asks"}},
		"file closed, still falls": {{0, "f", a}, {9 * time.Second, "f", closed}, {9 * time.Second, "", "asks"}},
		"three, slowly":            {{0, "", a}, {3 * time.Minute, "", a}, {3 * time.Minute, "", a}},
	} {
		d, now, open := doorTo(t, http.StatusOK)
		d.expect()
		if got := open(); got != "" {
			t.Errorf("%s: the start opened %q", name, got)
		}
		for i, f := range falls {
			*now = now.Add(f.after)
			d.asked(herePrefix + fmt.Sprintf(`KEY{"path":"/chat/a","file":"%s","said":"p.%d"}`, f.file, i+1)) // the page is back: nothing forgotten
			if got := open(); got != f.want {
				t.Errorf("%s: fall %d: %q, not %q", name, i+1, got, f.want)
			}
		}
	}
}

// A new sign-in asked by the page is no fall.
func TestPageAskedIsNoFall(t *testing.T) {
	d, _, open := doorTo(t, http.StatusOK)
	for range 2 * maxFalls {
		d.expect()
		if open() != "" {
			t.Fatal("an opening asked for counted as a fall")
		}
	}
}

// The page's place is its own to say, and an address of the app.
func TestPagePlace(t *testing.T) {
	d, _, open := doorTo(t, http.StatusOK)
	shut := 0
	d.close = func() { shut++ }
	for _, m := range []string{
		`BAD{"path":"/chat/b","said":"p.1"}`, `KEY{"path":"//elsewhere.example/x","said":"p.1"}`, `KEY{"path":"https://elsewhere.example/","said":"p.1"}`,
		`KEY{"path":"chat","said":"p.1"}`, `KEY`, `KE`, ``,
	} {
		d.asked(herePrefix + m)
		d.expect()
		if got := open(); got != "" {
			t.Errorf("%s: opened %s", m, got)
		}
	}
	for _, m := range []string{`"path":"/chat/b","kind":"mario rossi","said":"p.2"`, `"path":"/chat/late","said":"p.1"`, `"path":"/chat/unsaid"`} {
		d.asked(herePrefix + "KEY{" + m + "}")
	}
	if d.place.Path != "/chat/b" || d.place.Kind != "other" {
		t.Errorf("the page is at %+v", d.place)
	}
	d.asked(closePrefix + "BAD")
	if d.asked(closePrefix + "KEY"); shut != 1 {
		t.Errorf("closed %d times, want once", shut)
	}
}

// An app that answers an error, or gives no link, did not open; the door's
// address is not to be guessed.
func TestDoorSaysWhenTheAppFails(t *testing.T) {
	d, _, open := doorTo(t, http.StatusInternalServerError)
	d.expect()
	if got := open(); got != "no" {
		t.Errorf("an app in error opened %q", got)
	}
	d, _, open = doorTo(t, http.StatusOK)
	d.relink = func() (string, error) { return "", errors.New("no serve") }
	d.expect()
	if got := open(); got != "no" {
		t.Errorf("with no link, opened %q", got)
	}
	link, shut, err := d.serve()
	if err != nil {
		t.Fatal(err)
	}
	defer shut()
	if _, code := doorGet(t, strings.Replace(link, "KEY", "KEX", 1)); code != http.StatusNotFound {
		t.Errorf("another key opened the door: %d", code)
	}
}

// A system in neither language of the app has the door in English, its
// buttons named.
func TestDoorFirstStart(t *testing.T) {
	d, _, _ := doorTo(t, http.StatusOK)
	d.looks = func() (string, string) { return "c", "" } // LANG=C, no theme kept
	link, shut, err := d.serve()
	if err != nil {
		t.Fatal(err)
	}
	defer shut()
	page, _ := doorGet(t, link)
	for _, want := range []string{`lang="en"`, "Try again", "Close", "Ringil did not open.", "prefers-color-scheme"} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in the door", want)
		}
	}
}
