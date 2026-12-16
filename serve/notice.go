// notice.go: what Config.Notice is told, in order, off the runs
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"sync"
)

// noticeQueue hands the notices to Config.Notice one at a time, in the
// order they came: a run's "waiting" never after its end. put never
// blocks (it runs under a run's lock).
type noticeQueue struct {
	mu   sync.Mutex
	q    []RunNotice
	wake chan struct{} // one wake-up held at most
}

func (n *noticeQueue) put(x RunNotice) {
	n.mu.Lock()
	n.q = append(n.q, x)
	n.mu.Unlock()
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// run tells f the notices until ctx ends (the server closed).
func (n *noticeQueue) run(ctx context.Context, f func(RunNotice)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.wake:
		}
		for x, ok := n.next(); ok && ctx.Err() == nil; x, ok = n.next() {
			f(x)
		}
	}
}

func (n *noticeQueue) next() (RunNotice, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.q) == 0 {
		return RunNotice{}, false
	}
	x := n.q[0]
	n.q[0] = RunNotice{}
	n.q = n.q[1:]
	if len(n.q) == 0 {
		n.q = nil
	}
	return x, true
}
