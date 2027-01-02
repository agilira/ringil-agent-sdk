//go:build desktop

// desktop_signin_test.go: the window signed in again by ringil
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"testing"
	"time"
)

// Only the page's message, with its key, signs the window in again; never
// twice within againEvery.
func TestSignInAgain(t *testing.T) {
	opened := 0
	s := &signInAgain{key: "K3Y", open: func() { opened++ }}
	for _, m := range []string{"", "ringil:signin:", "ringil:signin:K3", "ringil:signin:K3YX", "wails:drag", "K3Y"} {
		s.asked(m)
	}
	if opened != 0 {
		t.Fatalf("signed in on a message not the page's: %d", opened)
	}
	s.asked("ringil:signin:K3Y")
	s.asked("ringil:signin:K3Y")
	if opened != 1 {
		t.Fatalf("opened %d times, want once", opened)
	}
	s.last = time.Now().Add(-againEvery)
	s.asked("ringil:signin:K3Y")
	if opened != 2 {
		t.Fatalf("not signed in again after againEvery: %d", opened)
	}
	var none signInAgain
	none.asked("ringil:signin:") // no window yet, no key: nothing
}

// Only the page, with the window's key, prints: an artifact's frame on
// the same channel never knows it (18/12, a Canvas's Print).
func TestOnlyThePagePrints(t *testing.T) {
	printed := 0
	for _, m := range []string{"", "ringil:print:", "ringil:print:K3Y", "ringil:print:K3YX", "ringil:signin:K3", "wails:drag"} {
		printAsked("K3", m, func() { printed++ })
	}
	printAsked("", "ringil:print:", func() { printed++ })
	if printed != 0 {
		t.Fatal("printed without the key", printed)
	}
	printAsked("K3", "ringil:print:K3", func() { printed++ })
	if printed != 1 {
		t.Fatal("the page's ask not printed")
	}
}
