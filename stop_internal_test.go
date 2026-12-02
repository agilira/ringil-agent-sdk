// stop_internal_test.go: a no ends the runs below and above it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"testing"
)

// A no in a worker ends it and the runs above; a run beside it (another
// worker, a workflow's next step) sees it and stops asking; a background
// task is detached from both (audit 02/12).
func TestStopReachesTheChain(t *testing.T) {
	parent := &run{}
	worker := &run{above: parent}
	beside := &run{above: parent}
	worker.stopAll()
	if !parent.stopped() || !beside.stopped() || !worker.stopped() {
		t.Fatal("the no did not reach the chain")
	}
	ctx := context.WithValue(context.Background(), stopKey{}, parent)
	if r, _ := Detached(ctx).Value(stopKey{}).(*run); r != nil {
		t.Fatal("a background task keeps its parent")
	}
	if (&run{}).stopped() {
		t.Fatal("a fresh run is stopped")
	}
}
