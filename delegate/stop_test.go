// stop_test.go: the person stops one worker; the agent is told, the
// others go on.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package delegate

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// waitRunning waits until task id runs (Stop has something to stop).
func waitRunning(t *testing.T, crew *Crew, id int) {
	t.Helper()
	eventually.True(t, fmt.Sprintf("task %d never ran", id), func() bool {
		crew.mu.Lock()
		defer crew.mu.Unlock()
		tk, ok := crew.tasks[id]
		return ok && tk.stop != nil
	})
}

func TestStopEndsAForegroundTask(t *testing.T) {
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: hanging()}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	errc := make(chan error, 1)
	go func() {
		_, err := crew.call(bg, taskIn{Worker: "w", Task: "x"})
		errc <- err
	}()
	waitRunning(t, crew, 1)
	if !crew.Stop(1) {
		t.Fatal("a running task was not stopped")
	}
	select {
	case err := <-errc:
		if !errors.HasCode(err, ErrStopped) || !strings.Contains(err.Error(), "The user stopped task 1") {
			t.Fatalf("the model is not told the user stopped it: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stopped task did not end")
	}
	if crew.Stop(1) || crew.Stop(9) {
		t.Fatal("a task not running was stopped")
	}
}

func TestStopOneBackgroundTaskOthersGoOn(t *testing.T) {
	crew, err := NewCrew(Team{Workers: []Worker{
		{Name: "hang", Description: "h", Provider: hanging()},
		{Name: "quick", Description: "q", Provider: fake.New(fake.Reply("done"))},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	if _, err := crew.call(bg, taskIn{Worker: "hang", Task: "x", Background: true}); err != nil {
		t.Fatal(err)
	}
	waitRunning(t, crew, 1)
	if !crew.Stop(1) {
		t.Fatal("the background task was not stopped")
	}
	ctx, cancel := context.WithTimeout(bg, 5*time.Second)
	defer cancel()
	f, ok := crew.Next(ctx)
	if !ok || !errors.HasCode(f.Err, ErrStopped) {
		t.Fatalf("stopped task %+v %v", f, ok)
	}
	notice := Notice(f).Text()
	if strings.Contains(notice, "failed") || !strings.Contains(notice, "The user stopped task 1") {
		t.Fatalf("the notice says it failed: %q", notice)
	}
	// the crew still works
	if _, err := crew.call(bg, taskIn{Worker: "quick", Task: "y"}); err != nil {
		t.Fatalf("after a stop: %v", err)
	}
}

// hanging is a worker's model that answers only when its call ends.
func hanging() hangUntilDone { return hangUntilDone{slow{fake.New(fake.Reply("never")), 0}} }

// Watch sees a worker's events, marked with who it is, to its end.
func TestWatchSeesTheWorkers(t *testing.T) {
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: fake.New(fake.Reply("done"))}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	var mu sync.Mutex
	var seen []agent.Event
	ctx := Watch(bg, func(ev agent.Event) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, ev)
	})
	if _, err := crew.call(ctx, taskIn{Worker: "w", Task: "x"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 2 || seen[0].Kind != agent.EventStarted || seen[len(seen)-1].Kind != agent.EventDone {
		t.Fatalf("events %+v", seen)
	}
	for _, ev := range seen {
		if ev.Worker != "w" || ev.Task != 1 {
			t.Fatalf("an event not marked: %+v", ev)
		}
	}
}

// A workflow step (RunCounted) stops too: its row in the dock has a stop.
func TestStopAWorkflowStep(t *testing.T) {
	crew, err := NewCrew(Team{Workers: []Worker{{Name: "w", Description: "w", Provider: hanging()}}})
	if err != nil {
		t.Fatal(err)
	}
	defer crew.Close()
	errc := make(chan error, 1)
	go func() {
		_, _, err := crew.RunCounted(bg, "w", "x")
		errc <- err
	}()
	waitRunning(t, crew, 1)
	if !crew.Stop(1) {
		t.Fatal("a workflow step was not stopped")
	}
	select {
	case err := <-errc:
		if !errors.HasCode(err, ErrStopped) {
			t.Fatalf("a stopped step: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stopped step did not end")
	}
}
