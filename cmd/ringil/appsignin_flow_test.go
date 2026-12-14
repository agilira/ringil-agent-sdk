// appsignin_flow_test.go: a sign-in ends with its serve
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// A sign-in under way stops when serve does, and stop waits for it: it
// wrote in serve's folder after serve ended (14/12, macOS CI: a test's
// folder not empty when removed).
func TestSignInEndsWithServe(t *testing.T) {
	var f signInFlow
	var ended atomic.Bool
	if _, ok := f.begin(); !ok {
		t.Fatal("no sign-in began")
	}
	f.run(func(ctx context.Context) {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond) // what it keeps, after
		ended.Store(true)
	})
	f.stop()
	if !ended.Load() {
		t.Fatal("stop returned before the sign-in ended")
	}
	f.stop() // twice, and with none under way: nothing
	var none signInFlow
	none.stop()
}

// Each serve has its own sign-in: one's is never another's.
func TestSignInIsServes(t *testing.T) {
	a, b := newCLI(nil, nil, nil), newCLI(nil, nil, nil)
	if _, ok := a.gptFlow.begin(); !ok {
		t.Fatal("a began none")
	}
	if got := b.gptFlow.get(); got.State != "" {
		t.Fatalf("b sees a's: %+v", got)
	}
}

// A sign-in asked as serve stops is never begun: none runs after stop
// returns, however the two meet (audit 14/12: one past begin started
// after stop, and nothing ended it). Serve open again, one begins.
func TestSignInNotAfterStop(t *testing.T) {
	for range 500 {
		var f signInFlow
		var running atomic.Int32
		done := make(chan bool)
		go func() {
			done <- f.run(func(ctx context.Context) {
				running.Add(1)
				<-ctx.Done()
				running.Add(-1)
			})
		}()
		f.stop()
		if running.Load() != 0 {
			t.Fatal("a sign-in runs after stop")
		}
		if began := <-done; began {
			f.stop() // it began before: this stop waited, ended it
		}
		if running.Load() != 0 {
			t.Fatal("a sign-in runs after stop")
		}
	}
	var f signInFlow
	f.stop()
	if f.run(func(context.Context) {}) {
		t.Fatal("began after stop")
	}
	f.open()
	if !f.run(func(context.Context) {}) {
		t.Fatal("none began once open again")
	}
	f.stop()
}
