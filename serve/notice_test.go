// notice_test.go: what the host is told of a run as it happens
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// notices gathers what Config.Notice was told.
type notices struct {
	mu   sync.Mutex
	seen []RunNotice
}

func (n *notices) add(x RunNotice) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.seen = append(n.seen, x)
}

// wait returns the notices once there are count of them.
func (n *notices) wait(t *testing.T, count int) []RunNotice {
	t.Helper()
	deadline := time.Now().Add(runWait)
	for time.Now().Before(deadline) {
		n.mu.Lock()
		got := append([]RunNotice(nil), n.seen...)
		n.mu.Unlock()
		if len(got) >= count {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never told %d notices", count)
	return nil
}

func TestNoticeOfAnEndedRun(t *testing.T) {
	var got notices
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, Notice: got.add})
	run := a.start(`{"profile":"default","input":"x"}`)
	a.until(run.ID, over)
	n := got.wait(t, 1)[0]
	if n.Run != run.ID || n.State != Completed || n.Source != "" {
		t.Fatalf("%+v", n)
	}
}

func TestNoticeOfACallWaiting(t *testing.T) {
	for _, answer := range []bool{true, false} {
		var got notices
		var s *Server
		ran := false
		p := approvalProfile(t, &s, &ran, fake.Call("delete_file", `{}`), fake.Reply("ok"))
		a := newAPI(t, Config{Profiles: []Profile{p}, Notice: got.add})
		s = a.srv
		run := a.start(`{"profile":"default","input":"x"}`)
		w := a.until(run.ID, func(s Snapshot) bool { return s.State == Waiting })
		id := w.Pending[0].ID
		if n := got.wait(t, 1)[0]; n.Run != run.ID || n.State != Waiting || n.Approval != id || n.Decided {
			t.Fatalf("%+v", n)
		}
		end := Completed
		if answer {
			a.do("POST", "/v1/runs/"+run.ID+"/approvals/"+id, `{"allow":true}`)
		} else { // cancelled while it waits: the wait ends with the run
			a.do("POST", "/v1/runs/"+run.ID+"/cancel", "")
			end = Cancelled
		}
		a.until(run.ID, over)
		decidedThenEnded(t, got.wait(t, 3), id, end)
	}
}

// decidedThenEnded: after the call waiting, its decision and the run's
// end, once each (in either order: the end closes the wait).
func decidedThenEnded(t *testing.T, seen []RunNotice, id string, end State) {
	t.Helper()
	decided, ended := 0, 0
	for _, n := range seen[1:] {
		if n.Decided && n.Approval == id {
			decided++
		}
		if n.Approval == "" && n.State == end {
			ended++
		}
	}
	if decided != 1 || ended != 1 || len(seen) != 3 {
		t.Fatalf("%v: %+v", end, seen)
	}
}

// Every notice comes, in the order put, past a slow reader.
func TestNoticesInOrder(t *testing.T) {
	q := &noticeQueue{wake: make(chan struct{}, 1)}
	var got notices
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go q.run(ctx, func(n RunNotice) { time.Sleep(time.Millisecond); got.add(n) })
	for i := range 50 {
		q.put(RunNotice{Run: strconv.Itoa(i)})
	}
	for i, n := range got.wait(t, 50) {
		if n.Run != strconv.Itoa(i) {
			t.Fatalf("%d: %+v", i, n)
		}
	}
}
