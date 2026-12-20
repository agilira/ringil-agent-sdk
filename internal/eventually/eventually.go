// eventually.go: waiting in the tests for what happens in its own time
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package eventually waits, in the tests, for what a goroutine, a server
// or a child process does in its own time: by a deadline, never by a
// count of tries. A count is a time that shrinks on a slow machine (20/12:
// 400 tries of 10 ms failed a test on a macOS runner under -race, the run
// still on its way).
package eventually

import (
	"context"
	"testing"
	"time"
)

// Wait is how long a test waits for what it expects: far longer than
// any machine needs, so that only what never comes fails.
const Wait = 30 * time.Second

// step is the pause between two looks.
const step = 5 * time.Millisecond

// until polls ok every every until it returns true, wait elapses, or ctx
// is cancelled.
func until(ctx context.Context, wait, every time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(wait)
	for !ok() {
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		time.Sleep(every)
	}
	return true
}

// Until reports whether ok holds before Wait has passed, looking again
// every few milliseconds.
func Until(ok func() bool) bool {
	return until(context.Background(), Wait, step, ok)
}

// True waits until ok holds, failing the test with what when it never
// does or when t's context is cancelled. ok may itself fail the test (a
// wrong answer while waiting).
func True(t testing.TB, what string, ok func() bool) {
	t.Helper()
	if !until(t.Context(), Wait, step, ok) {
		t.Fatalf("not in %s: %s", Wait, what)
	}
}
