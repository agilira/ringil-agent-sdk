// later_test.go: checks that come back to their chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package channel

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

func codeOf(err error) errors.ErrorCode {
	var e *errors.Error
	if stderrors.As(err, &e) {
		return e.Code
	}
	return ""
}

// comeBack retries while the chat finishes what it was doing.
func comeBack(t *testing.T, b *Bridge, conv string) {
	t.Helper()
	for range 500 {
		err := b.ComeBack(conv, agent.NoticeText("check", "<check-later>look</check-later>"))
		if err == nil {
			return
		}
		if codeOf(err) != ErrBusy {
			t.Fatalf("come back: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the chat stayed busy")
}

func TestACheckComesBackToItsPrivateChat(t *testing.T) {
	r := newRig(t, true, fake.Call("delete_file", `{}`), fake.Reply("the download is done"), fake.Reply(" [quiet]\n"))
	r.app.say("clean up")
	r.app.next(t) // the question: the chat is in a run
	conv := r.bridge.current(room)
	if !r.bridge.Private(conv) {
		t.Fatal("a private chat's run is not private")
	}
	if err := r.bridge.ComeBack(conv, agent.NoticeText("check", "look")); codeOf(err) != ErrBusy {
		t.Fatalf("came back into a run: %v", err)
	}
	r.app.say("no")
	for r.app.next(t).Text != "Refused." { // a plain no ends the run (02/12): "Refused." is the last word
	}
	r.app.quiet(t)
	comeBack(t, r.bridge, conv)
	if got := r.app.next(t).Text; got != "the download is done" {
		t.Fatalf("%q", got)
	}
	// the check is kept as the host's notice, not as words of the chat
	// (03/12: the app's send again would have sent it as the person's)
	if h, err := r.srv.History(context.Background(), conv, -1, 0); err != nil || !lastUser(h).Notice {
		t.Fatalf("the check kept as %+v %v", lastUser(h), err)
	}
	comeBack(t, r.bridge, conv)
	r.app.quiet(t) // nothing new: nothing sent
	if r.ran.Load() {
		t.Fatal("the tool ran")
	}
}

func TestACheckEndsWithItsConversation(t *testing.T) {
	r := newRig(t, true, fake.Call("delete_file", `{}`))
	r.app.say("clean up")
	r.app.next(t) // Run runs
	if err := r.bridge.ComeBack("test-9", agent.NoticeText("check", "look")); codeOf(err) != ErrGone {
		t.Fatalf("a conversation never seen: %v", err)
	}
	conv := r.bridge.current(room)
	r.bridge.Private(conv)
	r.app.say("no")
	for r.app.next(t).Text != "Refused." { // a plain no ends the run (02/12): "Refused." is the last word
	}
	r.app.quiet(t)
	r.app.say("/new")
	r.app.next(t)
	// the run's end may still be on its way (a slow machine, CI 05/12):
	// busy until then, gone after
	err := r.bridge.ComeBack(conv, agent.NoticeText("check", "look"))
	for i := 0; i < 500 && codeOf(err) == ErrBusy; i++ {
		time.Sleep(5 * time.Millisecond)
		err = r.bridge.ComeBack(conv, agent.NoticeText("check", "look"))
	}
	if codeOf(err) != ErrGone {
		t.Fatalf("came back to a conversation the chat left: %v", err)
	}
}

func TestAGroupAndThePublicHaveNoChecks(t *testing.T) {
	b, _, _, _ := teamBridge(t, Config{})
	b.mu.Lock()
	b.chats["g"] = &chat{conv: "test-g", group: true, from: me, role: owner}
	b.chats["p"] = &chat{conv: "test-p", from: "999", role: public}
	b.mu.Unlock()
	if b.Private("test-g") || b.Private("test-p") || b.Private("test-none") {
		t.Fatal("private")
	}
}

func TestBacksAreBounded(t *testing.T) {
	b, _, _, _ := teamBridge(t, Config{})
	for i := range maxBacks + 5 {
		conv := "test-" + string(rune('a'+i%26)) + time.Duration(i).String()
		b.mu.Lock()
		b.chats["c"] = &chat{conv: conv, from: me, role: owner}
		b.mu.Unlock()
		b.Private(conv)
		b.Private(conv) // seen again: not counted twice
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.chats, "c")
	if len(b.backs) != maxBacks || len(b.backOrder) != maxBacks {
		t.Fatalf("%d backs, %d in order", len(b.backs), len(b.backOrder))
	}
}

// A check's run asks in its chat as any other run does.
func TestACheckAsksInItsChat(t *testing.T) {
	r := newRig(t, true, fake.Call("delete_file", `{}`), fake.Call("delete_file", `{}`))
	r.app.say("clean up")
	r.app.next(t)
	conv := r.bridge.current(room)
	r.bridge.Private(conv)
	r.app.say("no")
	for r.app.next(t).Text != "Refused." { // a plain no ends the run (02/12): "Refused." is the last word
	}
	r.app.quiet(t)
	comeBack(t, r.bridge, conv)
	if q := r.app.next(t); len(q.Buttons) == 0 {
		t.Fatalf("the check's call was not asked: %+v", q)
	}
	r.app.say("no")
	for r.app.next(t).Text != "Refused." {
	}
	r.app.quiet(t)
	if r.ran.Load() {
		t.Fatal("the tool ran unasked")
	}
}

// lastUser is h's last user message.
func lastUser(h serve.History) serve.HistoryMessage {
	for i := len(h.Messages) - 1; i >= 0; i-- {
		if h.Messages[i].Role == agent.RoleUser {
			return h.Messages[i]
		}
	}
	return serve.HistoryMessage{}
}
