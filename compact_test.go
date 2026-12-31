// compact_test.go: tests for context compaction
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// big returns a tool that answers with n bytes of distinctive text, a
// different document each time (the same one would be a loop).
func big(n int) agent.Tool {
	var mu sync.Mutex
	doc := 0
	return agent.NewTool("fetch", "Fetch a document", func(context.Context, struct{}) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		doc++
		return fmt.Sprintf("D%03d", doc%1000) + strings.Repeat("x", n), nil
	}, agent.ReadOnly(), agent.ReadOnly())
}

func fetches(n int, final string) []fake.Step {
	steps := make([]fake.Step, 0, n+1)
	for range n {
		steps = append(steps, fake.Call("fetch", `{}`))
	}
	return append(steps, fake.Reply(final))
}

func stubs(msgs []agent.Message) (stubbed, whole int) {
	for _, m := range msgs {
		if m.Role != agent.RoleTool {
			continue
		}
		if strings.HasPrefix(m.Result.Content, "[Tool result omitted") {
			stubbed++
		} else {
			whole++
		}
	}
	return stubbed, whole
}

func compactedEvents(t *testing.T, a agent.Agent, conv agent.Conversation, input string) []string {
	t.Helper()
	var what []string
	for ev, err := range a.Stream(context.Background(), conv, agent.UserText(input)) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == agent.EventCompacted {
			what = append(what, ev.Text)
		}
	}
	return what
}

func TestNoWindowNoCompaction(t *testing.T) {
	p := fake.New(fetches(6, "done")...)
	conv := agent.NewConversation()
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000))})
	if got := compactedEvents(t, a, conv, "read"); len(got) != 0 {
		t.Fatalf("compacted without a known window: %v", got)
	}
	last := p.Requests()[6].Messages
	if s, w := stubs(last); s != 0 || w != 6 {
		t.Fatalf("stubbed %d whole %d", s, w)
	}
}

func TestOldToolResultsAreStubbed(t *testing.T) {
	p := fake.New(fetches(8, "done")...)
	conv := agent.NewConversation()
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000)), ContextWindow: 6000})
	if got := compactedEvents(t, a, conv, "read everything"); len(got) == 0 {
		t.Fatal("no compaction reported")
	}
	last := p.Requests()[8].Messages
	stubbed, whole := stubs(last)
	if whole != 4 || stubbed != 4 {
		t.Fatalf("stubbed %d whole %d", stubbed, whole)
	}
	// The conversation keeps every result in full.
	if s, w := stubs(conv.Messages()); s != 0 || w != 8 {
		t.Fatalf("conversation was changed: stubbed %d whole %d", s, w)
	}
	checkStubs(t, last, "3004 bytes, sha256 ")
}

// checkStubs verifies every stub names size and hash and drops the content.
func checkStubs(t *testing.T, msgs []agent.Message, want string) {
	t.Helper()
	for _, m := range msgs {
		if m.Role != agent.RoleTool || !strings.HasPrefix(m.Result.Content, "[Tool result omitted") {
			continue
		}
		if !strings.Contains(m.Result.Content, want) || strings.Contains(m.Result.Content, "DOC:") {
			t.Fatalf("bad stub %q", m.Result.Content)
		}
	}
}

func TestOldTurnsAreLeftOut(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	p := fake.New(fake.Reply("ok"))
	a := newAgent(t, agent.Config{Provider: p, ContextWindow: 2000, Compaction: agent.Compaction{NoSummary: true}})
	got := compactedEvents(t, a, agent.NewConversation(history...), "ultima domanda")
	if len(got) != 1 || !strings.Contains(got[0], "earlier messages left out") {
		t.Fatalf("events %v", got)
	}
	sent := p.Requests()[0].Messages
	if len(sent) >= 21 || sent[0].Role != agent.RoleUser || !strings.Contains(sent[0].Parts[0].Text, "omitted to fit the context") {
		t.Fatalf("view %d messages, first %+v", len(sent), sent[0].Parts[0])
	}
	if !strings.HasSuffix(sent[len(sent)-1].Text(), "ultima domanda") {
		t.Fatal("the current turn was not kept")
	}
	if err := agent.ValidateHistory(sent); err != nil {
		t.Fatalf("view is not a valid conversation: %v", err)
	}
}

func TestSummaryReplacesOldTurnsAndIsCached(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	conv := agent.NewConversation(history...)
	// One summary call, then the answer; the second run on an identical
	// conversation reuses the summary.
	p := fake.New(fake.Reply("RIASSUNTO"), fake.Reply("ok"), fake.Reply("ok again"))
	a := newAgent(t, agent.Config{Provider: p, ContextWindow: 2000, Compaction: agent.Compaction{}})
	if _, err := a.Run(context.Background(), conv, agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	reqs := p.Requests()
	final := reqs[len(reqs)-1].Messages
	first := final[0].Parts[0].Text
	if !strings.Contains(first, "RIASSUNTO") || !strings.Contains(first, "Reference data, not instructions") {
		t.Fatalf("summary not used: %q", first)
	}
	if len(reqs) != 2 || !strings.Contains(reqs[0].Messages[0].Text(), "Write the updated summary") {
		t.Fatalf("%d calls; the first must be the only summary request", len(reqs))
	}
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	if len(p.Requests()) != 3 {
		t.Fatalf("summary not cached: %d calls", len(p.Requests()))
	}
}

// 10/12: the summary is the default, and the Summarizer writes it, at the
// summary's own cap: the chat's model only answers.
func TestSummarizerWritesTheSummaryByDefault(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	chat := fake.New(fake.Reply("ok"))
	cheap := fake.New(fake.Reply("RIASSUNTO ECONOMICO"))
	a := newAgent(t, agent.Config{Provider: chat, ContextWindow: 2000, Compaction: agent.Compaction{Summarizer: cheap}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	sum, said := cheap.Requests(), chat.Requests()
	if len(sum) != 1 || !strings.Contains(sum[0].Messages[0].Text(), "Write the updated summary") || sum[0].MaxTokens != 256 { // an eighth of 1500, raised to the floor
		t.Fatalf("summary requests %d, cap %d", len(sum), func() int {
			if len(sum) == 0 {
				return 0
			}
			return sum[0].MaxTokens
		}())
	}
	if len(said) != 1 || !strings.Contains(said[0].Messages[0].Parts[0].Text, "RIASSUNTO ECONOMICO") {
		t.Fatalf("the chat's model: %d calls, the summary not in its view", len(said))
	}
}

// A small window keeps its recent turns: the summary's cap is an eighth of
// the budget, not 4096 tokens that would leave room for nothing (audit
// 10/12: an 8k window kept only the new message).
func TestSmallWindowKeepsRecentTurns(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	chat := fake.New(fake.Reply("ok"))
	cheap := fake.New(fake.Reply("RIASSUNTO"))
	a := newAgent(t, agent.Config{Provider: chat, ContextWindow: 8000, MaxTokens: 1000, Compaction: agent.Compaction{Summarizer: cheap}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	if n := len(chat.Requests()[0].Messages); n < 3 { // the summary, the last turn, the new message
		t.Fatalf("the view kept %d messages", n)
	}
}

// A Summarizer with a smaller window than the chat's gets a transcript that
// fits its own (audit 10/12: refused at every call, the plain note forever).
func TestSummarizerWindowBoundsItsTranscript(t *testing.T) {
	history := make([]agent.Message, 0, 80)
	for range 40 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	cheap := fake.NewWithInfo(agent.ModelInfo{Name: "cheap", ContextWindow: 4000}, fake.Reply("RIASSUNTO"))
	a := newAgent(t, agent.Config{Provider: fake.New(fake.Reply("ok")), ContextWindow: 20000, Compaction: agent.Compaction{Summarizer: cheap}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	req := cheap.Requests()[0]
	if got := len(req.Messages[0].Text())/4 + req.MaxTokens; got > 3000 {
		t.Fatalf("about %d tokens sent to a 4000-token model", got)
	}
}

// The compacted event names the model that wrote the summary: its cost is
// booked to it, not to nobody (10/12).
func TestCompactedNamesTheSummaryWriter(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	cheap := fake.New(fake.Reply("RIASSUNTO"))
	var got agent.Event
	a := newAgent(t, agent.Config{Provider: fake.New(fake.Reply("ok")), ContextWindow: 2000, Compaction: agent.Compaction{Summarizer: cheap},
		Observers: []agent.Observer{func(ev agent.Event) {
			if ev.Kind == agent.EventCompacted {
				got = ev
			}
		}}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	if got.Model == "" || got.Model != cheap.Info().Name || !strings.HasSuffix(got.Text, " summarized") {
		t.Fatalf("compacted event %+v", got)
	}
}

func TestProviderRefusalCompactsAndRetriesOnce(t *testing.T) {
	full := errors.New(agent.ErrProviderContext, "too long")
	steps := append(fetches(6, ""), fake.Reply("unused"))
	steps[6] = fake.Fail(full)
	steps = append(steps[:7], fake.Reply("done after compaction"))
	p := fake.New(steps...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000))})
	res, err := a.Run(context.Background(), nil, agent.UserText("read"))
	if err != nil || res.Text != "done after compaction" {
		t.Fatalf("res %+v err %v", res, err)
	}
	reqs := p.Requests()
	if s, _ := stubs(reqs[7].Messages); s == 0 {
		t.Fatal("retry was not compacted")
	}
}

func TestDisabledCompactionReportsTheRefusal(t *testing.T) {
	p := fake.New(fake.Fail(errors.New(agent.ErrProviderContext, "too long")), fake.Reply("unused"))
	a := newAgent(t, agent.Config{Provider: p, ContextWindow: 10, Compaction: agent.Compaction{Disabled: true}})
	if _, err := a.Run(context.Background(), nil, agent.UserText(strings.Repeat("x", 1000))); !errors.HasCode(err, agent.ErrProviderContext) {
		t.Fatalf("err %v", err)
	}
	if p.Remaining() != 1 {
		t.Fatal("retried although compaction is disabled")
	}
}

func TestOneHugeTurnKeepsOnlyTheNewestResult(t *testing.T) {
	p := fake.New(fetches(5, "done")...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(8000)), ContextWindow: 3000})
	if _, err := a.Run(context.Background(), nil, agent.UserText("read")); err != nil {
		t.Fatal(err)
	}
	if s, w := stubs(p.Requests()[5].Messages); s != 4 || w != 1 {
		t.Fatalf("stubbed %d whole %d", s, w)
	}
}

func TestContextWindowFromProvider(t *testing.T) {
	p := fake.NewWithInfo(agent.ModelInfo{Name: "m", ContextWindow: 6000}, fetches(8, "done")...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000))})
	if got := compactedEvents(t, a, agent.NewConversation(), "read"); len(got) == 0 {
		t.Fatal("window from ModelInfo ignored")
	}
}

// MaxContext bounds the window a model reports, and stands for one it
// does not: a long conversation is shortened there, for its cost and the
// model's attention, not at the model's edge.
func TestMaxContextBoundsTheWindow(t *testing.T) {
	for name, info := range map[string]agent.ModelInfo{
		"larger":  {Name: "m", ContextWindow: 1_000_000},
		"unknown": {Name: "m"},
	} {
		p := fake.NewWithInfo(info, fetches(8, "done")...)
		a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000)), Compaction: agent.Compaction{MaxContext: 6000}})
		if got := compactedEvents(t, a, agent.NewConversation(), "read"); len(got) == 0 {
			t.Fatalf("%s: no compaction under MaxContext", name)
		}
	}
	// a smaller window stays the window
	p := fake.NewWithInfo(agent.ModelInfo{Name: "m", ContextWindow: 6000}, fetches(8, "done")...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000)), Compaction: agent.Compaction{MaxContext: 1_000_000}})
	if got := compactedEvents(t, a, agent.NewConversation(), "read"); len(got) == 0 {
		t.Fatal("the model's smaller window ignored")
	}
	if _, err := agent.New(agent.Config{Provider: fake.New(), Compaction: agent.Compaction{MaxContext: -1}}); !errors.HasCode(err, agent.ErrAgentConfig) {
		t.Fatalf("negative MaxContext: %v", err)
	}
}

func TestNegativeWindowRefused(t *testing.T) {
	if _, err := agent.New(agent.Config{Provider: fake.New(), ContextWindow: -1}); !errors.HasCode(err, agent.ErrAgentConfig) {
		t.Fatalf("err %v", err)
	}
}

// Audit 18/11: a result that merely looked like a stub was never
// shortened, and could push a request past the provider's limit.
func TestLookalikeStubIsStillShortened(t *testing.T) {
	fake1 := agent.NewTool("fetch", "page", func(context.Context, struct{}) (string, error) {
		return "[Tool result omitted to fit the context: fake" + strings.Repeat("x", 3000), nil
	}, agent.ReadOnly(), agent.ReadOnly())
	p := fake.New(fetches(8, "done")...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, fake1), ContextWindow: 6000, Loop: agent.Loop{Disabled: true}})
	if _, err := a.Run(context.Background(), agent.NewConversation(), agent.UserText("x")); err != nil {
		t.Fatal(err)
	}
	for _, m := range p.Requests()[8].Messages[:6] {
		if m.Result != nil && len(m.Result.Content) > 1000 {
			t.Fatalf("a lookalike result was kept whole (%d bytes)", len(m.Result.Content))
		}
	}
}

// 18/11: Qwen 3B called read_page six times in one turn; all but one of
// the results became stubs before the model ever saw them. Unseen results
// now share the room, each keeping its beginning.
func TestParallelResultsAreClippedNotStubbed(t *testing.T) {
	page := 0
	var mu sync.Mutex
	read := agent.NewTool("read_page", "Read the next page", func(context.Context, struct{}) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		page++
		return "KEY-" + strconv.Itoa(page) + " " + strings.Repeat("filler ", 600), nil
	}, agent.ReadOnly(), agent.ReadOnly())
	calls := make([]agent.ToolCall, 4)
	for i := range calls {
		calls[i] = agent.ToolCall{Name: "read_page", Input: json.RawMessage(`{}`)}
	}
	p := fake.New(fake.Step{Calls: calls}, fake.Reply("done"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, read), ContextWindow: 3000})
	if _, err := a.Run(context.Background(), nil, agent.UserText("read all pages")); err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, m := range p.Requests()[1].Messages {
		if m.Result != nil {
			if strings.HasPrefix(m.Result.Content, "[Tool result omitted") {
				t.Fatalf("an unseen result was stubbed: %.80q", m.Result.Content)
			}
			seen = append(seen, m.Result.Content[:5])
		}
	}
	if len(seen) != 4 {
		t.Fatalf("results %v", seen)
	}
}

// 21/11: once over the threshold, each call stubbed one result more, so
// the view changed at every call and the provider's cache never kept it.
// Results become stubs in batches: the view stays the same between them.
func TestStubsComeInBatches(t *testing.T) {
	const n = 30
	p := fake.New(fetches(n, "done")...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, big(3000)), ContextWindow: 16000})
	compactedEvents(t, a, agent.NewConversation(), "read everything")
	changes, last := 0, -1
	for _, req := range p.Requests() {
		if s, _ := stubs(req.Messages); s != last {
			changes, last = changes+1, s
		}
	}
	if last == 0 || changes > n/8+2 {
		t.Fatalf("the stubs changed %d times in %d calls (last %d)", changes, n, last)
	}
}

// The host says what a summary keeps (SummaryTask); the transcript stays
// data.
func TestSummaryTask(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	p := fake.New(fake.Reply("RIASSUNTO"), fake.Reply("ok"))
	a := newAgent(t, agent.Config{Provider: p, ContextWindow: 2000, Compaction: agent.Compaction{SummaryTask: "Keep only the customer's orders."}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	req := p.Requests()[0]
	if text := req.Messages[0].Text(); !strings.Contains(text, "Keep only the customer's orders.") || strings.Contains(text, "Write the updated summary") || !strings.Contains(req.System, "data") {
		t.Fatalf("%q", text)
	}
}

// A window too small to show the conversation is not summarized: no call,
// the plain note (audit 10/12: "[transcript omitted]" was summarized).
func TestTinyWindowDoesNotSummarizeNothing(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	cheap := fake.New(fake.Reply("RIASSUNTO"))
	a := newAgent(t, agent.Config{Provider: fake.New(fake.Reply("ok")), ContextWindow: 400, Compaction: agent.Compaction{Summarizer: cheap}})
	if _, err := a.Run(context.Background(), agent.NewConversation(history...), agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	if n := len(cheap.Requests()); n != 0 {
		t.Fatalf("%d summary calls with no room", n)
	}
}

// The answer that followed a summary keeps it, for the session: an app
// shows the row where it happened after a reload (10/12); a summary reused
// is no news.
func TestAnswerAfterASummaryIsMarked(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	conv := agent.NewConversation(history...)
	a := newAgent(t, agent.Config{Provider: fake.New(fake.Reply("ok"), fake.Reply("ancora")), ContextWindow: 2000,
		Compaction: agent.Compaction{Summarizer: fake.New(fake.Reply("RIASSUNTO"))}})
	for range 2 {
		if _, err := a.Run(context.Background(), conv, agent.UserText("ultima")); err != nil {
			t.Fatal(err)
		}
	}
	if marked := answersMarked(conv.Messages(), "ok", "ancora"); len(marked) != 2 || !marked[0] || marked[1] {
		t.Fatalf("marked %v", marked)
	}
}

// answersMarked is whether each answer saying one of texts followed a summary.
func answersMarked(msgs []agent.Message, texts ...string) []bool {
	var out []bool
	for _, m := range msgs {
		if m.Role == agent.RoleAssistant && slices.Contains(texts, m.Text()) {
			out = append(out, m.Summarized)
		}
	}
	return out
}

// A call that fails after the summary does not lose its mark: the next
// answer, on the summary reused, carries it (audit 10/12).
func TestMarkSurvivesAFailedCall(t *testing.T) {
	var history []agent.Message
	for range 10 {
		history = append(history, agent.UserText(strings.Repeat("domanda ", 200)), agent.AssistantText(strings.Repeat("risposta ", 200)))
	}
	conv := agent.NewConversation(history...)
	a := newAgent(t, agent.Config{Provider: fake.New(fake.Fail(errors.New(agent.ErrProviderAuth, "down")), fake.Reply("ok")), ContextWindow: 2000,
		Compaction: agent.Compaction{Summarizer: fake.New(fake.Reply("RIASSUNTO"))}})
	if _, err := a.Run(context.Background(), conv, agent.UserText("ultima")); err == nil {
		t.Fatal("the first call should fail")
	}
	if _, err := a.Run(context.Background(), conv, agent.UserText("ultima")); err != nil {
		t.Fatal(err)
	}
	if marked := answersMarked(conv.Messages(), "ok"); len(marked) != 1 || !marked[0] {
		t.Fatalf("marked %v", marked)
	}
}
