// eventually_test.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package eventually

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// What comes late, after more looks than any count of tries would
// allow, is still waited for.
func TestWaitsByTimeNotByTries(t *testing.T) {
	var looks atomic.Int64
	start := time.Now()
	True(t, "the late value", func() bool {
		looks.Add(1)
		return time.Since(start) > 150*time.Millisecond
	})
	if looks.Load() < 2 {
		t.Fatalf("looked %d times", looks.Load())
	}
}

func TestUntilAtOnce(t *testing.T) {
	if !Until(func() bool { return true }) {
		t.Fatal("what holds at once was not seen")
	}
}

func TestUntilTimesOut(t *testing.T) {
	start := time.Now()
	if until(context.Background(), 20*time.Millisecond, 2*time.Millisecond, func() bool { return false }) {
		t.Fatal("never-true condition returned true")
	}
	if time.Since(start) < 20*time.Millisecond {
		t.Fatalf("timed out too early: %s", time.Since(start))
	}
}

func TestUntilStopsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if until(ctx, Wait, step, func() bool { return false }) {
		t.Fatal("cancelled context returned true")
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatalf("did not stop on cancel: %s", time.Since(start))
	}
}
