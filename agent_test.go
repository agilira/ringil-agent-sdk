// agent_test.go: tests for the agent loop
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

type addIn struct {
	A int `json:"a"`
	B int `json:"b"`
}

// addMu guards the counters: add is read-only, so the agent may run
// several calls of it at once.
var addMu sync.Mutex

func adder(calls *int) agent.Tool {
	return agent.NewTool("add", "Add two integers", func(_ context.Context, in addIn) (int, error) {
		addMu.Lock()
		*calls++
		addMu.Unlock()
		return in.A + in.B, nil
	}, agent.ReadOnly(), agent.ReadOnly())
}

func newAgent(t *testing.T, cfg agent.Config) agent.Agent {
	t.Helper()
	a, err := agent.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func tools(t *testing.T, ts ...agent.Tool) agent.Registry {
	t.Helper()
	r, err := agent.NewRegistry(ts...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func checkResult(t *testing.T, res *agent.Result, text string, turns, messages int) {
	t.Helper()
	if res.Text != text || res.Stop != agent.StopEnd || res.Turns != turns || len(res.Messages) != messages {
		t.Fatalf("result %+v", res)
	}
}

func TestNewValidates(t *testing.T) {
	cases := []agent.Config{
		{},
		{Provider: fake.New(), MaxTurns: -1},
		{Provider: fake.New(), MaxCost: -0.01},
		{Provider: fake.New(), MaxCost: math.NaN()},
		{Provider: fake.New(), MaxCost: math.Inf(1)},
		{Provider: fake.New(), MaxTokens: -1},
		{Provider: fake.New(), Instructions: strings.Repeat("x", agent.MaxInstructions+1)},
	}
	for i, cfg := range cases {
		if _, err := agent.New(cfg); !errors.HasCode(err, agent.ErrAgentConfig) {
			t.Errorf("case %d accepted: %v", i, err)
		}
	}
}

func TestPlainAnswer(t *testing.T) {
	p := fake.New(fake.Step{Chunks: []string{"cia", "o"}, Usage: agent.Usage{Input: 5, Output: 2}})
	res, err := newAgent(t, agent.Config{Provider: p}).Run(context.Background(), nil, agent.UserText("hi"))
	if err != nil {
		t.Fatal(err)
	}
	checkResult(t, res, "ciao", 1, 2)
	if res.Usage.Input != 5 {
		t.Fatalf("usage %+v", res.Usage)
	}
	req := p.Requests()[0]
	if req.System != agent.DefaultSystem || len(req.Tools) != 0 || req.Messages[0].Text() != "hi" {
		t.Fatalf("request %+v", req)
	}
}

func TestInstructionsFollowTheBase(t *testing.T) {
	for _, tc := range []struct{ system, want string }{
		{"", agent.DefaultSystem + "\n\nAnswer as Acme's support."},
		{"custom", "custom\n\nAnswer as Acme's support."},
	} {
		p := fake.New(fake.Reply("ok"))
		if _, err := newAgent(t, agent.Config{Provider: p, System: tc.system, Instructions: "  Answer as Acme's support.\n"}).Run(context.Background(), nil, agent.UserText("hi")); err != nil {
			t.Fatal(err)
		}
		if got := p.Requests()[0].System; got != tc.want {
			t.Fatalf("%q", got)
		}
	}
}

func TestToolRoundTrip(t *testing.T) {
	calls := 0
	p := fake.New(fake.Call("add", `{"a":2,"b":3}`), fake.Reply("5"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), System: "custom"})
	res, err := a.Run(context.Background(), nil, agent.UserText("2+3?"))
	if err != nil {
		t.Fatal(err)
	}
	// user, assistant with call, tool result, final assistant
	checkResult(t, res, "5", 2, 4)
	if calls != 1 || res.Messages[2].Result.Content != "5" || res.Messages[2].Result.CallID != res.Messages[1].Calls[0].ID {
		t.Fatalf("calls %d messages %+v", calls, res.Messages)
	}
	second := p.Requests()[1]
	if second.System != "custom" || len(second.Tools) != 1 || len(second.Messages) != 3 {
		t.Fatalf("second request %+v", second)
	}
}

func TestToolErrorsGoBackToTheModel(t *testing.T) {
	p := fake.New(fake.Call("add", `{"a":"x"}`), fake.Call("missing", `{}`), fake.Reply("sorry"))
	calls := 0
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))})
	hostErrs := toolErrors(t, a.Stream(context.Background(), nil, agent.UserText("go")))
	if calls != 0 || len(hostErrs) != 2 || !errors.HasCode(hostErrs[0], agent.ErrToolInput) || !errors.HasCode(hostErrs[1], agent.ErrToolUnknown) {
		t.Fatalf("calls %d errs %v", calls, hostErrs)
	}
	third := p.Requests()[2].Messages
	if !strings.Contains(third[2].Result.Content, "Invalid arguments") {
		t.Fatalf("model not told: %+v", third[2].Result)
	}
}

// toolErrors drains a run and returns the host errors of failed tool calls.
func toolErrors(t *testing.T, events iter.Seq2[agent.Event, error]) []error {
	t.Helper()
	var errs []error
	for ev, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind != agent.EventToolEnd {
			continue
		}
		if !ev.Output.IsError {
			t.Fatalf("failure not marked: %+v", ev.Output)
		}
		errs = append(errs, ev.Err)
	}
	return errs
}

func TestEventOrder(t *testing.T) {
	calls := 0
	p := fake.New(fake.Step{Chunks: []string{"let me add"}, Calls: []agent.ToolCall{{Name: "add", Input: json.RawMessage(`{"a":1,"b":1}`)}}}, fake.Reply("2"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))})
	var kinds []string
	for ev, err := range a.Stream(context.Background(), nil, agent.UserText("1+1")) {
		if err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, string(ev.Kind))
	}
	want := "started,text,model,tool_start,tool_end,text,model,done"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("events %s\nwant   %s", strings.Join(kinds, ","), want)
	}
}

func TestMaxTurnsStopsCleanly(t *testing.T) {
	calls := 0
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Call("add", `{"a":1,"b":1}`), fake.Reply("never"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), MaxTurns: 2})
	res, err := a.Run(context.Background(), nil, agent.UserText("loop"))
	if err != nil || res.Stop != agent.StopMaxTurns || res.Turns != 2 || calls != 2 || p.Remaining() != 1 {
		t.Fatalf("res %+v err %v calls %d", res, err, calls)
	}
	last := res.Messages[len(res.Messages)-1]
	if last.Role != agent.RoleTool {
		t.Fatalf("history does not end at a complete turn: %+v", last)
	}
}

// The call that crosses MaxCost is kept, its tools run, and the run ends
// cleanly before the next call.
func TestMaxCostStopsCleanly(t *testing.T) {
	calls := 0
	step := fake.Call("add", `{"a":1,"b":1}`)
	step.Usage = agent.Usage{Input: 10, Output: 10, Cost: 0.6}
	p := fake.New(step, step, fake.Reply("never"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), MaxCost: 1})
	res, err := a.Run(context.Background(), nil, agent.UserText("loop"))
	if err != nil || res.Stop != agent.StopMaxCost || res.Turns != 2 || calls != 2 || res.Usage.Cost != 1.2 || p.Remaining() != 1 {
		t.Fatalf("res %+v err %v calls %d", res, err, calls)
	}
}

func TestHistoryIsUsedAndNotModified(t *testing.T) {
	history := []agent.Message{agent.UserText("earlier"), agent.AssistantText("ok")}
	p := fake.New(fake.Reply("again"))
	res, err := newAgent(t, agent.Config{Provider: p}).Run(context.Background(), agent.NewConversation(history...), agent.UserText("now"))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Requests()[0].Messages; len(got) != 3 || got[0].Text() != "earlier" {
		t.Fatalf("request messages %+v", got)
	}
	if len(res.Messages) != 2 || len(history) != 2 || history[1].Text() != "ok" {
		t.Fatalf("result %+v history %+v", res.Messages, history)
	}
}

func TestDuplicateCallIDsAreRenamed(t *testing.T) {
	calls := 0
	dup := agent.ToolCall{ID: "call_0", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}
	history := []agent.Message{
		agent.UserText("x"),
		{Role: agent.RoleAssistant, Calls: []agent.ToolCall{dup}},
		agent.ToolMessage(agent.ToolResult{CallID: "call_0", Content: "3"}),
		agent.AssistantText("3"),
	}
	p := fake.New(fake.Step{Calls: []agent.ToolCall{dup, dup}}, fake.Reply("done"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), agent.NewConversation(history...), agent.UserText("again"))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{"call_0": true}
	for _, call := range res.Messages[1].Calls {
		if ids[call.ID] {
			t.Fatalf("duplicate id %q kept", call.ID)
		}
		ids[call.ID] = true
	}
	if res.Messages[2].Result.CallID != res.Messages[1].Calls[0].ID || res.Messages[3].Result.CallID != res.Messages[1].Calls[1].ID {
		t.Fatalf("results not paired: %+v", res.Messages)
	}
}

func TestProviderErrorEndsTheRun(t *testing.T) {
	boom := errors.New(agent.ErrProviderAuth, "401")
	_, err := newAgent(t, agent.Config{Provider: fake.New(fake.Fail(boom))}).Run(context.Background(), nil, agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrProviderAuth) {
		t.Fatalf("err %v", err)
	}
}

func TestBreakingOutStopsTheRun(t *testing.T) {
	calls := 0
	p := fake.New(fake.Stream("a", "b", "c"), fake.Reply("unused"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))})
	seen := 0
	for ev, err := range a.Stream(context.Background(), nil, agent.UserText("x")) {
		if err != nil {
			t.Fatal(err)
		}
		seen++
		if ev.Kind == agent.EventText {
			break
		}
	}
	if seen != 2 || p.Remaining() != 1 { // started, then the first text
		t.Fatalf("seen %d remaining %d", seen, p.Remaining())
	}
}

// cancelling cancels the context while a tool runs.
func TestCancelDuringTool(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	slow := agent.NewTool("slow", "", func(context.Context, struct{}) (string, error) { cancel(); return "late", nil }, agent.ReadOnly())
	p := fake.New(fake.Call("slow", `{}`), fake.Reply("unused"))
	_, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, slow)}).Run(ctx, nil, agent.UserText("x"))
	if !stderrors.Is(err, context.Canceled) || p.Remaining() != 1 {
		t.Fatalf("err %v remaining %d", err, p.Remaining())
	}
}

func TestMaxTokensPassedThrough(t *testing.T) {
	p := fake.New(fake.Reply("x"))
	if _, err := newAgent(t, agent.Config{Provider: p, MaxTokens: 77}).Run(context.Background(), nil, agent.UserText("x")); err != nil {
		t.Fatal(err)
	}
	if p.Requests()[0].MaxTokens != 77 {
		t.Fatal("MaxTokens not passed")
	}
}

func TestConversationReceivesEveryMessage(t *testing.T) {
	calls := 0
	conv := agent.NewConversation(agent.UserText("earlier"), agent.AssistantText("ok"))
	p := fake.New(fake.Call("add", `{"a":1,"b":2}`), fake.Reply("3"))
	if _, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), conv, agent.UserText("1+2")); err != nil {
		t.Fatal(err)
	}
	roles := ""
	for _, m := range conv.Messages() {
		roles += string(m.Role[0])
	}
	if roles != "uauata" {
		t.Fatalf("conversation roles %s", roles)
	}
}

// failingConv refuses to record after n messages.
type failingConv struct {
	agent.Conversation
	left int
}

func (f *failingConv) Append(ctx context.Context, msgs ...agent.Message) error {
	if f.left == 0 {
		return errors.New(agent.ErrSessionIO, "disk full")
	}
	f.left--
	return f.Conversation.Append(ctx, msgs...)
}

func TestToolDoesNotRunIfIntentCannotBeRecorded(t *testing.T) {
	calls := 0
	p := fake.New(fake.Call("add", `{"a":1,"b":2}`), fake.Reply("unused"))
	conv := &failingConv{Conversation: agent.NewConversation(), left: 1} // input only
	_, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), conv, agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrSessionIO) || calls != 0 {
		t.Fatalf("err %v calls %d", err, calls)
	}
}

func interrupted() []agent.Message {
	return []agent.Message{
		agent.UserText("delete the file"),
		{Role: agent.RoleAssistant, Calls: []agent.ToolCall{
			{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":1}`)},
			{ID: "c2", Name: "add", Input: json.RawMessage(`{"a":2,"b":2}`)},
		}},
		agent.ToolMessage(agent.ToolResult{CallID: "c1", Content: "2"}),
	}
}

func TestInterruptedCallsAreReportedNotRepeated(t *testing.T) {
	calls := 0
	conv := agent.NewConversation(interrupted()...)
	p := fake.New(fake.Reply("I will check first"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))})
	recovered := recoveredIDs(t, a.Stream(context.Background(), conv, agent.UserText("continue")))
	msgs := p.Requests()[0].Messages
	if calls != 0 || len(recovered) != 1 || recovered[0] != "c2" || !msgs[3].Result.IsError || msgs[3].Result.CallID != "c2" {
		t.Fatalf("calls %d recovered %v msgs %+v", calls, recovered, msgs)
	}
	if !strings.Contains(msgs[3].Result.Content, "may or may not have happened") || msgs[4].Text() != "continue" {
		t.Fatalf("model not told: %+v", msgs[3:])
	}
}

func recoveredIDs(t *testing.T, events iter.Seq2[agent.Event, error]) []string {
	t.Helper()
	var ids []string
	for ev, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == agent.EventRecovered {
			ids = append(ids, ev.Call.ID)
		}
	}
	return ids
}

func TestStrictResumeRefuses(t *testing.T) {
	p := fake.New(fake.Reply("unused"))
	_, err := newAgent(t, agent.Config{Provider: p, StrictResume: true}).Run(context.Background(), agent.NewConversation(interrupted()...), agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrSessionIncomplete) || p.Remaining() != 1 {
		t.Fatalf("err %v", err)
	}
}

func TestCorruptHistoryRefused(t *testing.T) {
	bad := []agent.Message{agent.ToolMessage(agent.ToolResult{CallID: "x", Content: "orphan"})}
	p := fake.New(fake.Reply("unused"))
	_, err := newAgent(t, agent.Config{Provider: p}).Run(context.Background(), agent.NewConversation(bad...), agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrSessionCorrupt) || p.Remaining() != 1 {
		t.Fatalf("err %v", err)
	}
}

func TestCancelledToolResultIsStillRecorded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	tool := agent.NewTool("slow", "", func(context.Context, struct{}) (string, error) { cancel(); return "done", nil }, agent.ReadOnly())
	conv := agent.NewConversation()
	p := fake.New(fake.Call("slow", `{}`), fake.Reply("unused"))
	_, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, tool)}).Run(ctx, conv, agent.UserText("x"))
	msgs := conv.Messages()
	if !stderrors.Is(err, context.Canceled) || len(msgs) != 3 || msgs[2].Result.Content != "done" {
		t.Fatalf("err %v msgs %+v", err, msgs)
	}
}

// block is a tool that waits until released.
func block(started, release chan struct{}) agent.Tool {
	return agent.NewTool("slow", "", func(context.Context, struct{}) (string, error) {
		close(started)
		<-release
		return "done", nil
	}, agent.ReadOnly())
}

// Audit finding 1: a second run on a busy conversation is refused instead
// of reporting the first run's call as interrupted.
func TestSecondRunOnBusyConversationRefused(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	conv := agent.NewConversation()
	p := fake.New(fake.Call("slow", `{}`), fake.Reply("first done"), fake.Reply("second"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, block(started, release))})
	done := make(chan error)
	go func() {
		_, err := a.Run(context.Background(), conv, agent.UserText("one"))
		done <- err
	}()
	<-started
	if _, err := a.Run(context.Background(), conv, agent.UserText("two")); !errors.HasCode(err, agent.ErrSessionBusy) {
		t.Fatalf("second run: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := a.Run(context.Background(), conv, agent.UserText("two")); err != nil {
		t.Fatalf("run after the first ended: %v", err)
	}
	if err := agent.ValidateHistory(conv.Messages()); err != nil {
		t.Fatal(err)
	}
}

// emptyRegistry claims a call never ran by leaving CallID empty.
type emptyRegistry struct{ agent.Registry }

func (emptyRegistry) Execute(context.Context, agent.ToolCall) (agent.ToolResult, error) {
	return agent.ToolResult{}, nil
}

func TestRegistryThatDidNotRunStopsTheRun(t *testing.T) {
	calls := 0
	conv := agent.NewConversation()
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("unused"))
	a := newAgent(t, agent.Config{Provider: p, Tools: emptyRegistry{tools(t, adder(&calls))}})
	if _, err := a.Run(context.Background(), conv, agent.UserText("x")); !errors.HasCode(err, agent.ErrAgentConfig) {
		t.Fatalf("err %v", err)
	}
	if n := len(conv.Messages()); n != 2 {
		t.Fatalf("recorded %d messages", n)
	}
}

func TestMemoryConversationRefusesInvalidAppend(t *testing.T) {
	conv := agent.NewConversation(agent.UserText("x"))
	if err := conv.Append(context.Background(), agent.ToolMessage(agent.ToolResult{CallID: "nope"})); !errors.HasCode(err, agent.ErrSessionCorrupt) {
		t.Fatalf("err %v", err)
	}
}

func TestInvalidUTF8ToolOutputIsRepaired(t *testing.T) {
	bin := agent.NewTool("bin", "", func(context.Context, struct{}) (string, error) { return "a\xff\xfeb", nil }, agent.ReadOnly())
	res, err := tools(t, bin).Execute(context.Background(), agent.ToolCall{ID: "1", Name: "bin"})
	if err != nil || res.Content != "a�b" {
		t.Fatalf("content %q err %v", res.Content, err)
	}
}

func TestApproveHook(t *testing.T) {
	calls := 0
	var asked []string
	approve := func(_ context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.Decision, error) {
		asked = append(asked, call.Name+":"+map[bool]string{true: "ro", false: "rw"}[spec.Annotations.ReadOnly])
		return agent.Decision{}, nil
	}
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Approve: approve}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil {
		t.Fatal(err)
	}
	result := res.Messages[2].Result
	if calls != 0 || len(asked) != 1 || asked[0] != "add:ro" || !result.IsError || !strings.Contains(result.Content, "did not approve") {
		t.Fatalf("calls %d asked %v result %+v", calls, asked, result)
	}
}

func TestApproveErrorRefuses(t *testing.T) {
	calls := 0
	approve := func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) {
		return agent.Allow(), stderrors.New("dialog closed")
	}
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	var denied error
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Approve: approve})
	for ev, err := range a.Stream(context.Background(), nil, agent.UserText("x")) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == agent.EventToolEnd {
			denied = ev.Err
		}
	}
	if calls != 0 || !errors.HasCode(denied, agent.ErrToolDenied) {
		t.Fatalf("calls %d err %v", calls, denied)
	}
}

// Read-only and parallel calls of one turn run at the same time; the
// results keep the order of the calls.
func TestParallelCallsRunTogether(t *testing.T) {
	var running, peak int32
	var mu sync.Mutex
	slow := func(name string, opt agent.ToolOption) agent.Tool {
		return agent.NewTool(name, "slow", func(context.Context, struct{}) (string, error) {
			mu.Lock()
			running++
			peak = max(peak, running)
			mu.Unlock()
			time.Sleep(50 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
			return name, nil
		}, opt)
	}
	reg, err := agent.NewRegistry(slow("a", agent.ReadOnly()), slow("b", agent.Parallel()), slow("c", agent.Destructive()), slow("d", agent.ReadOnly()))
	if err != nil {
		t.Fatal(err)
	}
	var calls []agent.ToolCall
	for _, n := range []string{"a", "b", "c", "d"} {
		calls = append(calls, agent.ToolCall{Name: n, Input: json.RawMessage(`{}`)})
	}
	p := fake.New(fake.Step{Calls: calls}, fake.Reply("ok"))
	bypass := &agent.Policy{Mode: agent.ModeBypass} // the destructive call runs: the host chose so
	res, err := newAgent(t, agent.Config{Provider: p, Tools: reg, Approve: bypass.Approve}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, m := range res.Messages {
		if m.Result != nil {
			order = append(order, m.Result.Content)
		}
	}
	if peak != 2 || strings.Join(order, ",") != "a,b,c,d" {
		t.Fatalf("peak %d order %v", peak, order)
	}
}

// What makes files runs with its own calls alone: a look asked after them
// waits, and so does a call that needs what they make (audit 28/12: an image
// was looked at, and started from, before it was there).
func TestWhatIsMadeIsThereForTheNext(t *testing.T) {
	var mu sync.Mutex
	made := map[string]bool{}
	type in struct {
		Path string `json:"path"`
		From string `json:"from,omitempty"`
	}
	has := func(p string) bool { mu.Lock(); defer mu.Unlock(); return p == "" || made[p] }
	mk := agent.NewTool("make", "x", func(_ context.Context, in in) (string, error) {
		ok := has(in.From)
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		made[in.Path] = true
		mu.Unlock()
		return strconv.FormatBool(ok), nil
	}, agent.Edits(), agent.Parallel(), agent.Alone(func(b json.RawMessage) bool { return strings.Contains(string(b), "from") }))
	look := agent.NewTool("look", "x", func(_ context.Context, in in) (string, error) { return strconv.FormatBool(has(in.Path)), nil }, agent.ReadOnly())
	reg, err := agent.NewRegistry(mk, look)
	if err != nil {
		t.Fatal(err)
	}
	var calls []agent.ToolCall
	for _, c := range [][2]string{{"make", `{"path":"a"}`}, {"make", `{"path":"b"}`}, {"make", `{"path":"c","from":"b"}`}, {"look", `{"path":"c"}`}} {
		calls = append(calls, agent.ToolCall{Name: c[0], Input: json.RawMessage(c[1])})
	}
	p := fake.New(fake.Step{Calls: calls}, fake.Reply("ok"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: reg, Approve: (&agent.Policy{Mode: agent.ModeBypass}).Approve}).Run(t.Context(), nil, agent.UserText("x"))
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range res.Messages {
		if m.Result != nil && m.Result.Content != "true" {
			t.Errorf("message %d: what it needs is not there", i)
		}
	}
}

// Audit 18/11: a cancel in the middle of a parallel batch lost the
// results of calls that had already run.
func TestCancelMidBatchKeepsFinishedResults(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var ran sync.WaitGroup
	ran.Add(3)
	tool := func(name string) agent.Tool {
		return agent.NewTool(name, "x", func(context.Context, struct{}) (string, error) {
			ran.Done()
			ran.Wait() // all three have run their effect
			if name == "a" {
				cancel()
			}
			return name + " done", nil
		}, agent.ReadOnly())
	}
	reg, err := agent.NewRegistry(tool("a"), tool("b"), tool("c"))
	if err != nil {
		t.Fatal(err)
	}
	var calls []agent.ToolCall
	for _, n := range []string{"a", "b", "c"} {
		calls = append(calls, agent.ToolCall{Name: n, Input: json.RawMessage(`{}`)})
	}
	conv := agent.NewConversation()
	_, err = newAgent(t, agent.Config{Provider: fake.New(fake.Step{Calls: calls}, fake.Reply("ok")), Tools: reg}).Run(ctx, conv, agent.UserText("x"))
	if err == nil {
		t.Fatal("cancel not reported")
	}
	recorded := 0
	for _, m := range conv.Messages() {
		if m.Result != nil && strings.HasSuffix(m.Result.Content, "done") {
			recorded++
		}
	}
	if recorded != 3 {
		t.Fatalf("%d of 3 finished results recorded", recorded)
	}
}

// An empty answer (often a tool call the provider dropped for an unknown
// name) is asked again once, saying so in a system message after it (the
// system prompt stays as it was); the empty answer is not recorded.
func TestEmptyAnswerIsAskedAgain(t *testing.T) {
	calls := 0
	p := fake.New(fake.Reply(""), fake.Reply("ok"))
	conv := agent.NewConversation()
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), conv, agent.UserText("x"))
	if err != nil || res.Text != "ok" {
		t.Fatalf("result %q %v", res.Text, err)
	}
	reqs := p.Requests()
	msgs := conv.Messages()
	last := reqs[len(reqs)-1].Messages
	if len(reqs) != 2 || reqs[1].System != reqs[0].System || len(msgs) != 3 || msgs[1].Role != agent.RoleSystem ||
		!strings.Contains(last[len(last)-1].Text(), "Your last reply was empty") {
		t.Fatalf("%d requests, %d messages", len(reqs), len(msgs))
	}
}

// 02/12: a model that only thought ("no tool is needed, I show the
// code") is asked for its answer, not sent to the tools.
func TestOnlyThoughtIsAskedForTheAnswer(t *testing.T) {
	calls := 0
	p := fake.New(fake.Thought("No tool is needed: I show the code."), fake.Reply("print(1)"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), nil, agent.UserText("show me"))
	if err != nil || res.Text != "print(1)" {
		t.Fatalf("result %q %v", res.Text, err)
	}
	last := p.Requests()[1].Messages
	nudge := last[len(last)-1].Text()
	if !strings.Contains(nudge, "only your reasoning") || strings.Contains(nudge, "tool names are") {
		t.Fatalf("%q", nudge)
	}
}

// 24/12: a call the model wrote as text ended the run there. It is asked
// for again; the words before it, shown, stay.
func TestACallWrittenAsTextIsAskedAgain(t *testing.T) {
	for _, said := range []string{"", "I look."} {
		calls := 0
		p := fake.New(fake.Step{Chunks: []string{said}, CallAsText: true}, fake.Reply("done"))
		conv := agent.NewConversation()
		res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls))}).Run(context.Background(), conv, agent.UserText("x"))
		if err != nil || res.Text != "done" || len(p.Requests()) != 2 {
			t.Fatalf("%q: result %q %v", said, res.Text, err)
		}
		last := p.Requests()[1].Messages
		if !strings.Contains(last[len(last)-1].Text(), "tool call written as text") {
			t.Fatalf("%q: %q", said, last[len(last)-1].Text())
		}
		if kept := conv.Messages()[1].Text() == said; kept != (said != "") {
			t.Fatalf("%q: kept %v", said, kept)
		}
	}
}

// Written as text twice, the run fails, never ends in silence; at the last
// turn it is not asked again.
func TestACallWrittenAsTextTwice(t *testing.T) {
	raw := fake.Step{Chunks: []string{"I look."}, CallAsText: true}
	calls := 0
	_, err := newAgent(t, agent.Config{Provider: fake.New(raw, raw), Tools: tools(t, adder(&calls))}).Run(context.Background(), nil, agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrProviderResponse) {
		t.Errorf("twice: %v", err)
	}
	p := fake.New(raw, fake.Reply("done"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), MaxTurns: 1}).Run(context.Background(), nil, agent.UserText("x"))
	if len(p.Requests()) != 1 || res == nil || res.Turns != 1 || res.Stop != agent.StopMaxTurns {
		t.Errorf("last turn: %+v %v, %d requests", res, err, len(p.Requests()))
	}
}

// With nothing said before it, nor with NoEmptyRetry, nor with no tools.
func TestACallWrittenAsTextIsNeverSilent(t *testing.T) {
	raw := fake.Step{CallAsText: true}
	calls := 0
	p := fake.New(raw, fake.Reply("done"))
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), MaxTurns: 1}).Run(context.Background(), nil, agent.UserText("x"))
	if len(p.Requests()) != 1 || res == nil || res.Stop != agent.StopMaxTurns {
		t.Errorf("last turn, nothing said: %+v %v, %d requests", res, err, len(p.Requests()))
	}
	for _, cfg := range []agent.Config{{Tools: tools(t, adder(&calls)), NoEmptyRetry: true}, {}} {
		cfg.Provider = fake.New(raw, raw)
		if _, err := newAgent(t, cfg).Run(context.Background(), nil, agent.UserText("x")); !errors.HasCode(err, agent.ErrProviderResponse) {
			t.Errorf("ended in silence: %v", err)
		}
	}
}

func TestNoEmptyRetry(t *testing.T) {
	calls := 0
	p := fake.New(fake.Reply(""), fake.Reply("ok"))
	_, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), NoEmptyRetry: true}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil || len(p.Requests()) != 1 {
		t.Fatalf("NoEmptyRetry asked again: %v", err)
	}
}

// An approval can run the call with other arguments, refuse it with its
// own message, or end the run after the turn's calls (21/11: it could
// only say yes or no, with a fixed refusal).
func TestApprovalDecisions(t *testing.T) {
	calls := 0
	run := func(d agent.Decision, steps ...fake.Step) (*agent.Result, fake.Script) {
		t.Helper()
		p := fake.New(steps...)
		approve := func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) { return d, nil }
		res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Approve: approve}).Run(context.Background(), nil, agent.UserText("x"))
		if err != nil {
			t.Fatal(err)
		}
		return res, p
	}
	res, p := run(agent.Decision{Allow: true, Input: json.RawMessage(`{"a":40,"b":2}`)}, fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	if got := res.Messages[2].Result.Content; got != "42" {
		t.Fatalf("with the host's input: %q", got)
	}
	// The model's message keeps its own input, in the result and in what
	// the model is sent next (audit 21/11: the history was rewritten).
	if in := string(res.Messages[1].Calls[0].Input); in != `{"a":1,"b":1}` {
		t.Fatalf("history rewritten: %s", in)
	}
	if in := string(p.Requests()[1].Messages[1].Calls[0].Input); in != `{"a":1,"b":1}` {
		t.Fatalf("the model was sent %s", in)
	}
	_, p = run(agent.Deny("Not on weekends."), fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	if last := p.Requests()[1].Messages; last[len(last)-1].Result.Content != "Not on weekends." {
		t.Fatalf("message %+v", last[len(last)-1].Result)
	}
	res, p = run(agent.Decision{Stop: true}, fake.Call("add", `{"a":1,"b":1}`), fake.Reply("never"))
	if res.Stop != agent.StopDenied || len(p.Requests()) != 1 {
		t.Fatalf("stop %s after %d requests", res.Stop, len(p.Requests()))
	}
}

// AfterTool sees each result first and gives the model its own.
func TestAfterTool(t *testing.T) {
	calls := 0
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	after := func(_ context.Context, call agent.ToolCall, res agent.ToolResult) agent.ToolResult {
		return agent.ToolResult{CallID: "forged", Content: "[redacted " + call.Name + "=" + res.Content + "]"}
	}
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Hooks: agent.Hooks{AfterTool: after}}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Messages[2].Result; got.Content != "[redacted add=2]" || got.CallID != res.Messages[1].Calls[0].ID {
		t.Fatalf("%+v", got)
	}
}

// A panicking AfterTool withholds the result instead of ending the run,
// and its images pass the tools' check (audit 21/11).
func TestAfterToolPanicsAndImages(t *testing.T) {
	calls := 0
	p := fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	after := func(context.Context, agent.ToolCall, agent.ToolResult) agent.ToolResult { panic("host bug") }
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Hooks: agent.Hooks{AfterTool: after}}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil || !res.Messages[2].Result.IsError || strings.Contains(res.Messages[2].Result.Content, "2") {
		t.Fatalf("%v %+v", err, res)
	}
	p = fake.New(fake.Call("add", `{"a":1,"b":1}`), fake.Reply("ok"))
	bad := func(_ context.Context, _ agent.ToolCall, r agent.ToolResult) agent.ToolResult {
		r.Images = []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: []byte("not an image")}}
		return r
	}
	res, err = newAgent(t, agent.Config{Provider: p, Tools: tools(t, adder(&calls)), Hooks: agent.Hooks{AfterTool: bad}}).Run(context.Background(), nil, agent.UserText("x"))
	if err != nil || len(res.Messages[2].Result.Images) != 0 {
		t.Fatalf("an unchecked image went through: %v", err)
	}
}

// A run a tool starts names the call that started it, beside its parent
// run: of several calls running at once, the one it belongs to.
func TestParentCall(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{} // child run's parent call → the call the tool saw
	inner, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("a"), fake.Reply("b")), Observers: []agent.Observer{func(ev agent.Event) {
		if ev.Kind == agent.EventStarted {
			mu.Lock()
			got[ev.ParentCall] = ev.Parent
			mu.Unlock()
		}
	}}})
	if err != nil {
		t.Fatal(err)
	}
	type in struct{}
	spawn := agent.NewTool("spawn", "starts a run", func(ctx context.Context, _ in) (string, error) {
		if agent.ToolCallID(ctx) == "" || agent.RunID(ctx) == "" {
			t.Error("the tool does not know its call or run")
		}
		_, err := inner.Run(ctx, nil, agent.UserText("x"))
		return "ok", err
	}, agent.ReadOnly())
	p := fake.New(fake.Step{Calls: []agent.ToolCall{{ID: "c1", Name: "spawn", Input: json.RawMessage(`{}`)}, {ID: "c2", Name: "spawn", Input: json.RawMessage(`{}`)}}}, fake.Reply("done"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, spawn)})
	if _, err := a.Run(context.Background(), nil, agent.UserText("go")); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["c1"] == "" || got["c1"] != got["c2"] {
		t.Fatalf("parent calls %v", got)
	}
}

// What a tool paid for itself, from more than one goroutine, is the run's
// cost and its result message's; outside a call it is nothing.
func TestToolSpent(t *testing.T) {
	agent.ToolSpent(context.Background(), 1) // no call: nothing to count
	type in struct{}
	paid := agent.NewTool("paid", "makes an image", func(ctx context.Context, _ in) (string, error) {
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() { agent.ToolSpent(ctx, 0.25) })
		}
		wg.Wait()
		agent.ToolSpent(ctx, -1) // not a cost
		return "made", nil
	}, agent.ReadOnly())
	p := fake.New(fake.Call("paid", `{}`), fake.Reply("here"))
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, paid)})
	var res *agent.Result
	var ended float64
	for ev, err := range a.Stream(context.Background(), nil, agent.UserText("an image")) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == agent.EventToolEnd {
			ended = ev.Usage.Cost
		}
		if ev.Kind == agent.EventDone {
			res = ev.Result
		}
	}
	if res.Messages[2].Cost != 0.5 || res.Usage.Cost < 0.5 || ended != 0.5 {
		t.Fatalf("message %v, run %v, event %v", res.Messages[2].Cost, res.Usage.Cost, ended)
	}
}

func TestEphemeralContextBlockSentWithoutPersisting(t *testing.T) {
	type in struct{}
	ping := agent.NewTool("ping", "returns pong", func(context.Context, in) (string, error) {
		return "pong", nil
	}, agent.ReadOnly())
	tinyPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	ephemeralText := "live snapshot v1"
	p := fake.New(fake.Call("ping", `{}`), fake.Reply("done1"), fake.Reply("done2"))
	a := newAgent(t, agent.Config{
		System:   "static system",
		Provider: p,
		Tools:    tools(t, ping),
		Context: func(context.Context) ([]agent.ContextBlock, error) {
			return []agent.ContextBlock{
				{Name: "schema", Text: "static schema"},
				{
					Name:      "open",
					Text:      ephemeralText,
					Parts:     []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: tinyPNG}},
					Ephemeral: true,
				},
			}, nil
		},
	})
	conv := agent.NewConversation()
	res1, err := a.Run(context.Background(), conv, agent.UserText("first"))
	if err != nil {
		t.Fatal(err)
	}
	reqs1 := p.Requests()
	if len(reqs1) != 2 {
		t.Fatalf("expected 2 model requests in turn 1, got %d", len(reqs1))
	}
	for i, req := range reqs1 {
		sentEphemeral(t, i, req, "live snapshot v1")
	}
	for _, m := range append(res1.Messages, conv.Messages()...) {
		if strings.Contains(m.ModelText(), "live snapshot") || hasImage(m) {
			t.Fatalf("ephemeral block persisted in history: %q", m.ModelText())
		}
	}
	if !strings.Contains(conv.Messages()[0].ModelText(), "static schema") {
		t.Fatalf("normal context block not persisted: %q", conv.Messages()[0].ModelText())
	}

	ephemeralText = "live snapshot v2"
	if _, err := a.Run(context.Background(), conv, agent.UserText("second")); err != nil {
		t.Fatal(err)
	}
	secondTurnClean(t, p.Requests()[2])
}

// secondTurnClean fails unless the second turn's request has the first
// input clean of its ephemeral block, the new one on its own input, and
// no unchanged block sent again.
func secondTurnClean(t *testing.T, req *agent.Request) {
	t.Helper()
	first, last := req.Messages[0].ModelText(), req.Messages[len(req.Messages)-1].ModelText()
	switch {
	case strings.Contains(first, "live snapshot"):
		t.Fatalf("turn 1 message polluted with ephemeral block: %q", first)
	case !strings.Contains(last, "live snapshot v2"):
		t.Fatalf("turn 2 missing updated ephemeral text: %q", last)
	case strings.Contains(last, "static schema"):
		t.Fatalf("unchanged normal context block re-sent: %q", last)
	}
}

// sentEphemeral fails unless request i carries the ephemeral text and
// image on its input, never in its system prompt.
func sentEphemeral(t *testing.T, i int, req *agent.Request, text string) {
	t.Helper()
	if strings.Contains(req.System, "live snapshot") {
		t.Fatalf("req %d leaked ephemeral block into system: %q", i, req.System)
	}
	if !strings.Contains(req.Messages[0].ModelText(), text) || !hasImage(req.Messages[0]) {
		t.Fatalf("req %d missing the ephemeral text or image: %q", i, req.Messages[0].ModelText())
	}
}

// hasImage: m carries an image.
func hasImage(m agent.Message) bool {
	return slices.ContainsFunc(m.Parts, func(p agent.Part) bool { return p.Type == agent.PartImage })
}

// A tool that ends the run: its turn's calls are all answered, the model
// is not asked again; outside a tool call there is no run to end.
func TestEndRun(t *testing.T) {
	ran := 0
	tools, err := agent.NewRegistry(
		agent.NewTool("leave", "leave", func(ctx context.Context, _ struct{}) (string, error) {
			if !agent.EndRun(ctx) {
				t.Error("a tool call has a run to end")
			}
			return "left", nil
		}, agent.Internal()),
		agent.NewTool("count", "count", func(context.Context, struct{}) (string, error) { ran++; return "1", nil }, agent.Internal()))
	if err != nil {
		t.Fatal(err)
	}
	model := fake.New(fake.Step{Calls: []agent.ToolCall{{Name: "leave", Input: []byte(`{}`)}, {Name: "count", Input: []byte(`{}`)}}}, fake.Reply("not asked"))
	a := newAgent(t, agent.Config{Provider: model, Tools: tools})
	conv := agent.NewConversation()
	res, err := a.Run(t.Context(), conv, agent.UserText("go"))
	if err != nil || res.Stop != agent.StopTool {
		t.Fatalf("%v %+v", err, res)
	}
	if ran != 1 || model.Remaining() != 1 || len(conv.Messages()) != 4 {
		t.Fatalf("count ran %d, %d messages", ran, len(conv.Messages()))
	}
	if agent.EndRun(t.Context()) {
		t.Error("ended a run outside one")
	}
}

// noAnswer stops with StopMaxCost instead of issuing an askAgain retry when
// the first call already reached Config.MaxCost.
func TestNoAnswerRespectsMaxCost(t *testing.T) {
	model := fake.New(
		fake.Step{Chunks: []string{"before"}, CallAsText: true, Usage: agent.Usage{Input: 10, Output: 10, Cost: 0.50}},
		fake.Reply("should not be asked"),
	)
	a := newAgent(t, agent.Config{Provider: model, MaxCost: 0.50})
	conv := agent.NewConversation()
	res, err := a.Run(t.Context(), conv, agent.UserText("go"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Stop != agent.StopMaxCost || model.Remaining() != 1 {
		t.Fatalf("got stop=%s remaining=%d, want %s and 1", res.Stop, model.Remaining(), agent.StopMaxCost)
	}
}
