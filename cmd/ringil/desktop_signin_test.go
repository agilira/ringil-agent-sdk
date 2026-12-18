//go:build desktop

// desktop_signin_test.go: the window signed in again by ringil
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"errors"
	"testing"
	"time"
)

// againFor is a signInAgain on links counted, the window's in opened.
func againFor(links *int, opened *[]string, fails bool) *signInAgain {
	return &signInAgain{
		key: "K3Y",
		relink: func() (string, error) {
			*links++
			if fails {
				return "", errors.New("no serve")
			}
			return "http://127.0.0.1:8765/signin?code=c", nil
		},
		open: func(l string) { *opened = append(*opened, l) },
	}
}

// Only the page's message, with its key, signs the window in again, the
// key on the new link; never twice within againEvery.
func TestSignInAgain(t *testing.T) {
	var links int
	var opened []string
	s := againFor(&links, &opened, false)
	for _, m := range []string{"", "ringil:signin:", "ringil:signin:K3", "ringil:signin:K3YX", "wails:drag", "K3Y"} {
		s.asked(m)
	}
	if links != 0 || len(opened) != 0 {
		t.Fatalf("signed in on a message not the page's: %d %v", links, opened)
	}
	s.asked("ringil:signin:K3Y")
	s.asked("ringil:signin:K3Y")
	if want := "http://127.0.0.1:8765/signin?code=c#ringil-desktop=K3Y"; links != 1 || len(opened) != 1 || opened[0] != want {
		t.Fatalf("links %d opened %v, want once %s", links, opened, want)
	}
	s.last = time.Now().Add(-againEvery)
	s.asked("ringil:signin:K3Y")
	if links != 2 || len(opened) != 2 {
		t.Fatalf("not signed in again after againEvery: %d %v", links, opened)
	}
}

// A link not had leaves the window as it is (its signed-out page).
func TestSignInAgainNoLink(t *testing.T) {
	var links int
	var opened []string
	againFor(&links, &opened, true).asked("ringil:signin:K3Y")
	if links != 1 || len(opened) != 0 {
		t.Fatalf("links %d opened %v", links, opened)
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
