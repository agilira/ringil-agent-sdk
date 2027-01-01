// appanswers_test.go: the app's four answers, through ringil serve
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// settled is a run once it waits for an answer not given yet, or is over.
func settled(t *testing.T, call appCall, id string) serve.Snapshot {
	t.Helper()
	var sn serve.Snapshot
	eventually.True(t, "the run neither waited nor ended", func() bool {
		sn = serve.Snapshot{}
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/runs/"+id, "", http.StatusOK)), &sn)
		return (sn.State == serve.Waiting && len(sn.Pending) > 0) || !sn.Finished.IsZero()
	})
	return sn
}

// answer answers a run's question and waits until the run has taken it.
func answer(t *testing.T, call appCall, run, id, body string) {
	t.Helper()
	must(t, call, "POST", "/v1/runs/"+run+"/approvals/"+id, body, http.StatusNoContent)
	taken(t, call, run, id)
}

// taken waits until a run has taken the answer to its question: read at once,
// it may still show the question (audit 05/12, a macOS runner started the next
// run while this one was still going; CI 1/1, taken for a new question).
func taken(t *testing.T, call appCall, run, id string) {
	t.Helper()
	eventually.True(t, "the answer was not taken", func() bool {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/runs/"+run, "", http.StatusOK)), &sn)
		return !slices.ContainsFunc(sn.Pending, func(a serve.Approval) bool { return a.ID == id })
	})
}

func startIn(t *testing.T, call appCall, conversation string) string {
	t.Helper()
	var sn serve.Snapshot
	// Manual, as an API client may ask: a chat of the app with no mode is
	// Auto (14/12), and these tests are of the approvals asked
	_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"`+conversation+`","mode":"default","input":"note it"}`, http.StatusCreated)), &sn)
	return sn.ID
}

// "Yes, this session" holds in its conversation only; "yes, always" is
// kept in ringil.yaml.
func TestAppAnswersSessionAndAlways(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	steps := []fake.Step{write, fake.Reply("ok"), write, fake.Reply("ok"), write, fake.Reply("ok"), write, fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		r1 := startIn(t, call, "c1")
		sn := settled(t, call, r1)
		if len(sn.Pending) != 1 || sn.Pending[0].Rule == "" {
			t.Fatalf("the first call: %+v", sn)
		}
		answer(t, call, r1, sn.Pending[0].ID, `{"allow":true,"remember":"session"}`)
		settled(t, call, r1)
		if end := settled(t, call, startIn(t, call, "c1")); end.State == serve.Waiting {
			t.Fatalf("asked again in the same conversation: %+v", end)
		}
		if l, _ := h.c.labels.Labels(t.Context(), "c1"); len(l.Allowed[""]) != 1 { // kept with the conversation: a restart reads it there
			t.Fatalf("the answer is not with the conversation: %+v", l)
		}
		h.c.learned = &learnedRules{} // serve again, nothing in memory
		if end := settled(t, call, startIn(t, call, "c1")); end.State == serve.Waiting {
			t.Fatalf("the answer did not outlive a restart: %+v", end)
		}
		must(t, call, "DELETE", "/v1/conversations/c1", "", http.StatusNoContent)
		if l, _ := h.c.labels.Labels(t.Context(), "c1"); l.Allowed != nil {
			t.Fatalf("a deleted conversation kept its answers: %+v", l)
		}
		r3 := startIn(t, call, "c2")
		sn = settled(t, call, r3)
		if len(sn.Pending) != 1 {
			t.Fatalf("another conversation was not asked: %+v", sn)
		}
		answer(t, call, r3, sn.Pending[0].ID, `{"allow":true,"remember":"always"}`)
		settled(t, call, r3)
		data, _ := os.ReadFile(filepath.Join(h.dir, "ringil", "ringil.yaml"))
		if !strings.Contains(string(data), sn.Pending[0].Rule) {
			t.Fatalf("always was not kept:\n%s", data)
		}
	})
}

// Labels left by a conversation of the same id (deleted another way, or
// a run that never saved) are not a new conversation's: its first run
// starts with no answer kept.
func TestNewConversationKeepsNoOldAnswers(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		if err := h.c.labels.Label(t.Context(), "old", func(l *agent.Labels) { l.Allowed = map[string][]string{"": {"write_file"}} }); err != nil {
			t.Fatal(err)
		}
		if sn := settled(t, call, startIn(t, call, "old")); sn.State != serve.Waiting {
			t.Fatalf("a new conversation ran on old answers: %+v", sn)
		}
	})
}

func TestKeepRuleWithoutConfigAndImmediateSettle(t *testing.T) {
	c := newCLI(strings.NewReader(""), os.Stdout, os.Stderr)
	if err := c.keepRule(agent.Rule{Effect: agent.EffectAllow, Tool: "read_file"}); err == nil {
		t.Fatal("keepRule succeeded without a config file")
	}
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok"), write, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		r := startIn(t, call, "c1")
		sn := settled(t, call, r)
		answer(t, call, r, sn.Pending[0].ID, `{"allow":true,"remember":"always"}`)
		settled(t, call, r)
		if end := settled(t, call, startIn(t, call, "c-other")); end.State == serve.Waiting {
			t.Fatalf("always rule not in force on immediate next run: %+v", end.State)
		}
	})
}

// The mode a person chooses for a conversation (Auto = accept-edits,
// Manual = default) decides its runs' approvals from the next call, is
// listed with it, and can never turn the approvals off.
func TestConversationModeDecidesApprovals(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	steps := []fake.Step{write, fake.Reply("ok"), write, fake.Reply("ok")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c1","mode":"accept-edits","input":"note it"}`, http.StatusCreated)), &sn)
		if end := settled(t, call, sn.ID); end.State == serve.Waiting {
			t.Fatalf("Auto asked for an edit: %+v", end)
		}
		if l, _ := h.c.labels.Labels(t.Context(), "c1"); l.Mode != agent.ModeAcceptEdits {
			t.Fatalf("the mode is not kept with the conversation: %+v", l)
		}
		if !strings.Contains(must(t, call, "GET", "/v1/conversations", "", http.StatusOK), `"mode":"accept-edits"`) {
			t.Fatal("the list does not show the mode")
		}
		must(t, call, "PATCH", "/v1/conversations/c1", `{"mode":"default"}`, http.StatusNoContent)
		if end := settled(t, call, startIn(t, call, "c1")); end.State != serve.Waiting {
			t.Fatalf("Manual did not ask: %+v", end)
		}
		must(t, call, "PATCH", "/v1/conversations/c1", `{"mode":"bypass"}`, http.StatusBadRequest)
		must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c2","mode":"bypass","input":"x"}`, http.StatusBadRequest)
		must(t, call, "POST", "/v1/runs", `{"profile":"default","mode":"accept-edits","input":"x"}`, http.StatusBadRequest)
	})
}

// A label written by hand with bypass is not taken: the host's mode holds.
func TestHandWrittenBypassLabelIgnored(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		if _, mode := h.c.conversationLabels(t.Context(), "c1"); mode != "" {
			t.Fatalf("a mode without a conversation: %q", mode)
		}
		if err := h.c.labels.Label(t.Context(), "c1", func(l *agent.Labels) { l.Mode = agent.ModeBypass }); err == nil {
			if l, _ := h.c.labels.Labels(t.Context(), "c1"); l.Mode == agent.ModeBypass {
				t.Fatal("the store kept a bypass label")
			}
		}
		if sn := settled(t, call, startIn(t, call, "c1")); sn.State != serve.Waiting {
			t.Fatalf("a bypass label turned the approvals off: %+v", sn)
		}
	})
}

// A chat of the app is Auto, or Plan while it plans (14/12): one with no
// mode of its own runs Auto; there is no Manual to choose for the next
// chat, nor a setting to keep it in.
func TestAChatOfTheAppIsAuto(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok")}, func(_ *harness, _ *serve.Server, call appCall) {
		if got := must(t, call, "GET", "/v1/settings/chat_mode", "", http.StatusOK); got != "{}\n" {
			t.Fatalf("a choice reported where there is none: %s", got)
		}
		must(t, call, "PUT", "/v1/settings/chat_mode", `{"mode":"default"}`, http.StatusMethodNotAllowed)
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c1","input":"note it"}`, http.StatusCreated)), &sn)
		if end := settled(t, call, sn.ID); end.State == serve.Waiting {
			t.Fatalf("a chat with no mode asked for an edit: %+v", end)
		}
	})
}

// A channel's chat is its members' and the public's: a mode chosen for it
// in the app is not taken (only its owner approves, there).
func TestChannelChatIgnoresMode(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok")}, func(_ *harness, _ *serve.Server, call appCall) {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"telegram-12345","mode":"accept-edits","input":"note it"}`, http.StatusCreated)), &sn)
		if end := settled(t, call, sn.ID); end.State != serve.Waiting {
			t.Fatalf("a channel's chat ran an edit on Auto: %+v", end)
		}
	})
}

// A host in plan (or bypass) keeps its mode: the chats cannot widen it,
// and the app is told it is fixed.
func TestHostPlanBeatsChatMode(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\npermissions: {mode: plan}\n", []fake.Step{write, fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c1","mode":"accept-edits","input":"note it"}`, http.StatusCreated)), &sn)
		if end := settled(t, call, sn.ID); end.State == serve.Waiting || end.Finished.IsZero() {
			t.Fatalf("plan did not refuse: %+v", end)
		}
		work, _ := h.c.cwd()
		if _, err := os.Stat(filepath.Join(work, "notes", "a.txt")); err == nil {
			t.Fatal("a chat widened plan: the file was written")
		}
		if got := must(t, call, "GET", "/v1/settings/chat_mode", "", http.StatusOK); !strings.Contains(got, `"fixed":"plan"`) {
			t.Fatalf("the app is not told: %s", got)
		}
	})
	appAPIFlags(t, []string{"--no-approvals"}, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		if got := must(t, call, "GET", "/v1/settings/chat_mode", "", http.StatusOK); !strings.Contains(got, `"fixed":"bypass"`) {
			t.Fatalf("--no-approvals not reported as fixed: %s", got)
		}
	})
}

// A run's mode is a new conversation's: one going on keeps its own (a
// stale page cannot put it back), and a new one of an old id starts with
// the mode asked or none.
func TestRunModeOnlyForNewConversation(t *testing.T) {
	write := fake.Call("write_file", `{"path":"notes/a.txt","content":"x"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{write, fake.Reply("ok"), write, fake.Reply("ok"), fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c1","mode":"default","input":"note it"}`, http.StatusCreated)), &sn)
		first := settled(t, call, sn.ID)
		answer(t, call, sn.ID, first.Pending[0].ID, `{"allow":true}`)
		settled(t, call, sn.ID)
		_ = json.Unmarshal([]byte(must(t, call, "POST", "/v1/runs", `{"profile":"default","conversation":"c1","mode":"accept-edits","input":"note it"}`, http.StatusCreated)), &sn)
		if end := settled(t, call, sn.ID); end.State != serve.Waiting {
			t.Fatalf("a run's mode changed a conversation going on: %+v", end)
		}
		if err := h.c.labels.Label(t.Context(), "old", func(l *agent.Labels) { l.Mode = agent.ModeAcceptEdits }); err != nil {
			t.Fatal(err)
		}
		settled(t, call, startIn(t, call, "old")) // Manual asked
		if l, _ := h.c.labels.Labels(t.Context(), "old"); l.Mode != agent.ModeDefault {
			t.Fatalf("a new conversation took an old mode, not the one asked: %+v", l)
		}
	})
}
