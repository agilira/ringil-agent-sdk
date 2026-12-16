// desktopnotes_test.go: what the desktop app tells with the system's
// notifications
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"sync"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// heldNotes keeps the notes told.
type heldNotes struct {
	mu   sync.Mutex
	seen []desktopNote
}

func (h *heldNotes) note(n desktopNote) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seen = append(h.seen, n)
}

// drop is kept as a note of kind "dropped".
func (h *heldNotes) drop(id string) { h.note(desktopNote{ID: id, Kind: "dropped"}) }

// titled is a store whose List gives one chat with a title.
type titled struct {
	agent.Store
	id, title string
}

func (s titled) List(context.Context) ([]agent.SessionInfo, error) {
	return []agent.SessionInfo{{ID: s.id, Title: s.title}}, nil
}

func TestRunNotes(t *testing.T) {
	store := titled{id: "c-1", title: "Piano Q1"}
	for _, tc := range []struct {
		name string
		in   serve.RunNotice
		want []desktopNote
	}{
		{"a chat done", serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Completed},
			[]desktopNote{{ID: "run-r1", Kind: noteDone, Name: "Piano Q1", Path: "/chat/c-1"}}},
		{"a chat failed", serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Failed},
			[]desktopNote{{ID: "run-r1", Kind: noteFailed, Name: "Piano Q1", Path: "/chat/c-1"}}},
		{"a chat cancelled: the person did it", serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Cancelled}, nil},
		{"a call waiting", serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Waiting, Approval: "a1"},
			[]desktopNote{{ID: "run-r1-a1", Kind: noteWaiting, Name: "Piano Q1", Path: "/chat/c-1"}}},
		{"an automation's call waiting", serve.RunNotice{Run: "r2", Source: triggerSource + "k", State: serve.Waiting, Approval: "a1"},
			[]desktopNote{{ID: "run-r2-a1", Kind: noteWaiting, Path: "/automations"}}},
		{"an automation's run ending: told as the automation", serve.RunNotice{Run: "r2", Source: triggerSource + "k", State: serve.Completed}, nil},
		{"a workflow's call waiting", serve.RunNotice{Run: "r5", State: serve.Waiting, Approval: "a2"},
			[]desktopNote{{ID: "run-r5-a2", Kind: noteWaiting, Path: "/workflows"}}},
		{"a call decided: its note goes", serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Running, Approval: "a1", Decided: true},
			[]desktopNote{{ID: "run-r1-a1", Kind: "dropped"}}},
		{"a compaction: no answer to tell", serve.RunNotice{Run: "r6", Conversation: "c-1", State: serve.Completed, Compaction: true}, nil},
		{"a run without a chat", serve.RunNotice{Run: "r3", State: serve.Completed}, nil},
		{"a chat with an id to escape", serve.RunNotice{Run: "r4", Conversation: "a b/c", State: serve.Completed},
			[]desktopNote{{ID: "run-r4", Kind: noteDone, Path: "/chat/a%20b%2Fc"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got heldNotes
			c := &cli{desktopNotes: &got}
			c.runNotice(store)(tc.in)
			if len(got.seen) != len(tc.want) {
				t.Fatalf("%+v", got.seen)
			}
			for i := range tc.want {
				if got.seen[i] != tc.want[i] {
					t.Fatalf("%+v, want %+v", got.seen[i], tc.want[i])
				}
			}
		})
	}
}

func TestNoNotesOutsideTheDesktop(t *testing.T) {
	c := &cli{}
	c.runNotice(titled{})(serve.RunNotice{Run: "r1", Conversation: "c-1", State: serve.Completed})
	c.tellDesktop(desktopNote{Kind: noteRestart})
}

func TestNoteWords(t *testing.T) {
	for _, tc := range []struct {
		lang        string
		n           desktopNote
		title, body string
	}{
		{"it", desktopNote{Kind: noteDone, Name: "Piano Q1"}, "Piano Q1", "Ringil ha finito."},
		{"it", desktopNote{Kind: noteDone}, "Nuova chat", "Ringil ha finito."},
		{"en", desktopNote{Kind: noteFailed, Name: "Q1"}, "Q1", "Ringil stopped on an error."},
		{"it", desktopNote{Kind: noteWaiting}, "Ringil", "Ringil aspetta il tuo ok per continuare."},
		{"it", desktopNote{Kind: noteAutomation, Name: "Report"}, "Report", "Automazione eseguita."},
		{"en", desktopNote{Kind: noteAutomationFailed, Name: "Report"}, "Report", "The automation failed."},
		{"it", desktopNote{Kind: noteRestart}, "Ringil", "Una modifica alle impostazioni vale dal prossimo riavvio."},
		{"fr", desktopNote{Kind: noteDone, Name: "x"}, "x", "Ringil is done."},
	} {
		title, body := noteWords(tc.lang, tc.n)
		if title != tc.title || body != tc.body {
			t.Errorf("%s %+v: %q %q", tc.lang, tc.n, title, body)
		}
	}
}

func TestAutomationNotes(t *testing.T) {
	var got heldNotes
	c := &cli{desktopNotes: &got}
	c.automationNote("Report", nil)
	c.automationNote("Report", context.DeadlineExceeded)
	c.automationNote("Report", context.Canceled) // serve stopping: nothing to tell
	want := []desktopNote{
		{ID: "automation-Report", Kind: noteAutomation, Name: "Report", Path: "/automations"},
		{ID: "automation-Report", Kind: noteAutomationFailed, Name: "Report", Path: "/automations"},
	}
	if len(got.seen) != 2 || got.seen[0] != want[0] || got.seen[1] != want[1] {
		t.Fatalf("%+v", got.seen)
	}
}

// A change that needs a restart is told once, until another one needs it.
func TestRestartNoteOnce(t *testing.T) {
	var got heldNotes
	c := &cli{desktopNotes: &got}
	c.restartNote("")
	c.restartNote("serve.listen")
	c.restartNote("serve.listen")
	c.restartNote("serve.listen, channels")
	if len(got.seen) != 2 || got.seen[0].Kind != noteRestart || got.seen[0].Path != "/settings" {
		t.Fatalf("%+v", got.seen)
	}
}

// A trigger's run the person cancelled is no failed automation (audit
// 16/12: told "The automation failed").
func TestCancelledAutomationIsNoFailure(t *testing.T) {
	var got heldNotes
	c := &cli{desktopNotes: &got}
	cancelled := runEnded(serve.Snapshot{State: serve.Cancelled, Error: &serve.ErrorInfo{Code: "CANCELLED", Message: "The run was cancelled."}})
	if cancelled == nil || cancelled.Error() != "[USAGE]: cancelled: The run was cancelled." {
		t.Fatalf("%v", cancelled)
	}
	c.automationNote("Report", cancelled)
	c.automationNote("Report", runEnded(serve.Snapshot{State: serve.Failed, Error: &serve.ErrorInfo{Message: "x"}}))
	c.automationNote("Report", runEnded(serve.Snapshot{State: serve.Completed}))
	if len(got.seen) != 2 || got.seen[0].Kind != noteAutomationFailed || got.seen[1].Kind != noteAutomation {
		t.Fatalf("%+v", got.seen)
	}
}
