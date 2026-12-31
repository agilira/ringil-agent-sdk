// loop_test.go: a model that goes round is brought to an answer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// constant is a tool that always gives the same answer and counts its runs.
func constant(name string, runs *atomic.Int32) agent.Tool {
	type in struct {
		A int `json:"a,omitempty"`
		B int `json:"b,omitempty"`
	}
	return agent.NewTool(name, "always the same", func(context.Context, in) (string, error) {
		runs.Add(1)
		return name + " result", nil
	}, agent.ReadOnly())
}

// loopRun runs the script and returns the tool results and loop events.
func loopRun(t *testing.T, cfg agent.Config, steps []fake.Step) (results, loops []string, res *agent.Result) {
	t.Helper()
	cfg.Provider = fake.New(steps...)
	a := newAgent(t, cfg)
	for ev, err := range a.Stream(context.Background(), nil, agent.UserText("go")) {
		if err != nil {
			t.Fatal(err)
		}
		switch ev.Kind {
		case agent.EventToolEnd:
			results = append(results, ev.Output.Content)
		case agent.EventLoop:
			loops = append(loops, ev.Call.Name+":"+ev.Text)
		case agent.EventDone:
			res = ev.Result
		}
	}
	return results, loops, res
}

func steps(n int, step fake.Step) []fake.Step { return slices.Repeat([]fake.Step{step}, n) }

const same = "[The same as"

// heads are the first letters of the results in msgs.
func heads(msgs []agent.Message) string {
	var got []string
	for _, m := range msgs {
		if m.Result != nil {
			got = append(got, m.Result.Content[:7])
		}
	}
	return strings.Join(got, "|")
}

// Asked again and again for one thing, it is given once; then it is not run,
// and the model is asked to answer.
func TestSameCallComesToAnAnswer(t *testing.T) {
	var runs atomic.Int32
	p := fake.New(append(steps(6, fake.Call("ping", `{}`)), fake.Reply("done"))...)
	a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, constant("ping", &runs))})
	res, err := a.Run(t.Context(), nil, agent.UserText("go"))
	if err != nil {
		t.Fatal(err)
	}
	if s := heads(res.Messages); s != "ping re|[The sa|[The sa|[The sa|Not run|Not run" {
		t.Fatal(s)
	}
	if runs.Load() != 4 || res.Text != "done" {
		t.Fatalf("%d runs, %q", runs.Load(), res.Text)
	}
	last := p.Requests()[6]
	if last.ToolChoice != agent.ToolChoiceNone || len(last.Tools) == 0 || !strings.Contains(last.Messages[len(last.Messages)-1].Text(), "answer the user") {
		t.Errorf("the last request: %q, %d tools", last.ToolChoice, len(last.Tools))
	}
}

// Real work of 23/12: three photos looked at fifteen times, in an order that
// was never the same. No cycle was seen in it.
func TestThreePhotosLookedAtForEver(t *testing.T) {
	runs := 0
	photo := agent.NewTool("view_media", "a photo", func(_ context.Context, in struct {
		Path string `json:"path"`
	}) (agent.ToolOutput, error) {
		runs++
		return agent.ToolOutput{Content: in.Path, Images: []agent.Part{picture(t, len(in.Path))}}, nil
	}, agent.ReadOnly())
	var script []fake.Step
	for _, p := range strings.Fields("a bb ccc bb a bb ccc a bb a bb a bb a bb") {
		script = append(script, fake.Call("view_media", `{"path":"`+p+`"}`))
	}
	// with the photos before the model, and taken away: each is given once more
	for keep, most := range []struct{ looks, calls int }{{6, 10}, {9, 12}} {
		runs = 0
		p := fake.New(script...)
		_, _ = newAgent(t, agent.Config{Provider: p, KeepImages: keep, Tools: tools(t, photo)}).Run(t.Context(), nil, agent.UserText("go"))
		if n := len(p.Requests()); runs > most.looks || n > most.calls {
			t.Errorf("keeping %d: %d looks, %d model calls", keep, runs, n)
		}
	}
}

func picture(t *testing.T, n int) agent.Part {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, n, n))); err != nil {
		t.Fatal(err)
	}
	p, err := agent.Image(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A result no longer before the model, its picture left out of the request,
// is given again whole.
func TestGivenAgainWhenTakenAway(t *testing.T) {
	photo := agent.NewTool("view", "a photo", func(_ context.Context, in struct {
		N int `json:"n"`
	}) (agent.ToolOutput, error) {
		return agent.ToolOutput{Content: "photo", Images: []agent.Part{picture(t, in.N)}}, nil
	}, agent.ReadOnly())
	for keep, want := range map[int]int{0: 0, 1: 1} {
		p := fake.New(fake.Call("view", `{"n":1}`), fake.Call("view", `{"n":2}`), fake.Call("view", `{"n":1}`), fake.Reply("done"))
		res, err := newAgent(t, agent.Config{Provider: p, KeepImages: keep, Tools: tools(t, photo)}).Run(t.Context(), nil, agent.UserText("go"))
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Messages[6].Images(); got != want {
			t.Errorf("keeping %d: given again with %d pictures", keep, got)
		}
	}
}

// file is a tool that writes, one that reads, and a check that always passes.
func files(t *testing.T) agent.Registry {
	type in struct {
		Path string `json:"path"`
		N    int    `json:"n,omitempty"`
		Part int    `json:"part,omitempty"`
	}
	n := 0
	return tools(t,
		agent.NewTool("write", "writes", func(context.Context, in) (string, error) { return "Wrote.", nil }, agent.Edits(), agent.Internal()),
		agent.NewTool("look", "looks", func(context.Context, in) (string, error) { n++; return "look " + strconv.Itoa(n), nil }, agent.ReadOnly()),
		agent.NewTool("check", "checks", func(context.Context, in) (string, error) { return "ok", nil }, agent.Internal()))
}

// What it made is looked at in one way and another, but not without end; once
// changed, it is looked at anew.
func TestOwnWorkIsNotCheckedForEver(t *testing.T) {
	look := func(n int) fake.Step {
		return fake.Call("look", `{"path":"/work/site/index.html","n":`+strconv.Itoa(n)+`}`)
	}
	write := func(n int) fake.Step {
		return fake.Call("write", `{"path":"site/index.html","n":`+strconv.Itoa(n)+`}`)
	}
	script := []fake.Step{write(1)}
	for i := range 6 {
		script = append(script, look(i))
	}
	script = append(script, write(2), look(9), fake.Reply("done"))
	got, _, _ := loopRun(t, agent.Config{Tools: files(t)}, script)
	if !strings.HasPrefix(got[5], "look 5") || !strings.Contains(got[6], "looked at site/index.html 5 times") || got[8] != "look 6" {
		t.Fatalf("%q", got)
	}
}

// A long work is read to its end, part after part.
func TestLongWorkIsReadWhole(t *testing.T) {
	script := []fake.Step{fake.Call("write", `{"path":"a"}`)}
	for i := range 12 {
		script = append(script, fake.Call("look", `{"path":"a","part":`+strconv.Itoa(i+1)+`}`))
	}
	got, _, _ := loopRun(t, agent.Config{Tools: files(t)}, append(script, fake.Reply("done")))
	if got[12] != "look 12" {
		t.Fatalf("%q", got)
	}
}

// Work that goes on is let go on: a check after each change gives the same,
// and says something each time.
func TestWorkIsNoRound(t *testing.T) {
	var script []fake.Step
	for i := range 20 {
		script = append(script, fake.Call("write", `{"path":"a","n":`+strconv.Itoa(i)+`}`), fake.Call("check", `{"path":"a"}`))
	}
	got, _, res := loopRun(t, agent.Config{Tools: files(t)}, append(script, fake.Reply("done")))
	if len(got) != 40 || res.Text != "done" || strings.Contains(strings.Join(got, ""), "Not run") {
		t.Fatalf("%d results, %q: %q", len(got), res.Text, got)
	}
}

// A repeated call whose result changes is progress (the next page).
func TestChangingResultsAreNoRound(t *testing.T) {
	page := 0
	next := agent.NewTool("read_page", "next page", func(context.Context, struct{}) (string, error) {
		page++
		return "page " + strconv.Itoa(page), nil
	}, agent.ReadOnly())
	_, loops, _ := loopRun(t, agent.Config{Tools: tools(t, next)}, append(steps(12, fake.Call("read_page", `{}`)), fake.Reply("done")))
	if page != 12 || len(loops) != 0 {
		t.Fatalf("%d pages, %v", page, loops)
	}
}

// A run that never ends is brought to an answer, in time to give it.
func TestLongRunAnswers(t *testing.T) {
	n := 0
	next := agent.NewTool("next", "next", func(context.Context, struct{}) (string, error) { n++; return strconv.Itoa(n), nil }, agent.ReadOnly())
	p := fake.New(append(steps(9, fake.Call("next", `{}`)), fake.Reply("so far"))...)
	res, err := newAgent(t, agent.Config{Provider: p, Tools: tools(t, next), Loop: agent.Loop{Turns: 10}}).Run(t.Context(), nil, agent.UserText("go"))
	if err != nil || res.Text != "so far" || res.Turns != 10 || n != 9 {
		t.Fatalf("%v: %+v, %d", err, res, n)
	}
}

// One that calls tools even so is ended.
func TestCallsAfterTheLastWord(t *testing.T) {
	var runs atomic.Int32
	_, loops, res := loopRun(t, agent.Config{Tools: tools(t, constant("ping", &runs))}, steps(20, fake.Call("ping", `{}`)))
	if res.Stop != agent.StopLoop || res.Turns != 7 || runs.Load() != 4 || loops[len(loops)-1] != "ping:stopped" {
		t.Fatalf("%s after %d, %d runs, %v", res.Stop, res.Turns, runs.Load(), loops)
	}
}

// The same arguments in another order or spacing, or with a default written
// out, are the same call; approval is not asked for one not run.
func TestSameMeaningIsTheSameCall(t *testing.T) {
	var runs, asked atomic.Int32
	script := []fake.Step{fake.Call("ping", `{"a":1}`), fake.Call("ping", `{"a":1,"b":0}`), fake.Call("ping", `{"b":null,"a":1}`), fake.Call("ping", `{ "a" : 1 }`),
		fake.Call("ping", `{"a":1}`), fake.Call("ping", `{"a":2}`), fake.Reply("done")}
	cfg := agent.Config{Tools: tools(t, constant("ping", &runs)), Approve: func(context.Context, agent.ToolCall, agent.ToolSpec) (agent.Decision, error) {
		asked.Add(1)
		return agent.Allow(), nil
	}}
	got, _, _ := loopRun(t, cfg, script)
	if runs.Load() != 5 || asked.Load() != 5 || !strings.HasPrefix(got[4], "Not run") || got[5] != "ping result" {
		t.Fatalf("%d runs, %d asked, %q", runs.Load(), asked.Load(), got)
	}
}

func TestExemptAndDisabled(t *testing.T) {
	for _, l := range []agent.Loop{{Exempt: []string{"ping"}}, {Disabled: true}} {
		var runs atomic.Int32
		_, loops, res := loopRun(t, agent.Config{Tools: tools(t, constant("ping", &runs)), Loop: l}, append(steps(12, fake.Call("ping", `{}`)), fake.Reply("done")))
		if runs.Load() != 12 || len(loops) != 0 || res.Text != "done" {
			t.Fatalf("%+v: %d runs, %v", l, runs.Load(), loops)
		}
	}
}

func TestLoopConfigValidated(t *testing.T) {
	for _, l := range []agent.Loop{{Turns: 1}, {Turns: -1}} {
		if _, err := agent.New(agent.Config{Provider: fake.New(), Loop: l}); !errors.HasCode(err, agent.ErrAgentConfig) {
			t.Errorf("%+v accepted: %v", l, err)
		}
	}
}

// Ten identical read-only calls in one turn bring their answer once.
func TestSameCallsTogether(t *testing.T) {
	var runs atomic.Int32
	calls := slices.Repeat([]agent.ToolCall{{Name: "ping", Input: json.RawMessage(`{}`)}}, 10)
	got, _, res := loopRun(t, agent.Config{Tools: tools(t, constant("ping", &runs))}, []fake.Step{{Calls: calls}, fake.Reply("done")})
	if got[0] != "ping result" || !strings.HasPrefix(got[1], same) || !strings.HasPrefix(got[9], same) || res.Text != "done" {
		t.Fatalf("%q %q", got, res.Text)
	}
}

// Real work of 31/12: a command refused, and others tried, all refused in the
// same words. Many refused together are one time.
func TestSameRefusalComesToAnAnswer(t *testing.T) {
	shell := func(o ...agent.ToolOption) agent.Tool {
		return agent.NewTool("bash", "Run", func(context.Context, struct {
			Command string `json:"command"`
		}) (string, error) {
			return "", agent.ToolError(agent.ErrToolInput, "Not run: there is a tool for it.")
		}, o...)
	}
	try := func(from, n int) fake.Step {
		calls := make([]agent.ToolCall, n)
		for i := range calls {
			calls[i] = agent.ToolCall{Name: "bash", Input: json.RawMessage(`{"command":"try ` + strconv.Itoa(from+i) + `"}`)}
		}
		return fake.Step{Calls: calls}
	}
	for _, c := range []struct {
		name  string
		tool  agent.Tool
		steps []fake.Step
		want  int
	}{
		{"one after another", shell(agent.ReadOnly()), []fake.Step{try(0, 1), try(1, 1), try(2, 1), try(3, 1), try(4, 1), try(5, 1), fake.Reply("done")}, 7},
		{"never allowed", shell(), []fake.Step{try(0, 1), try(1, 1), try(2, 1), try(3, 1), try(4, 1), try(5, 1), fake.Reply("done")}, 7},
		{"addresses", agent.NewTool("fetch", "Get", func(context.Context, struct {
			URL string `json:"url"`
		}) (string, error) {
			return "", agent.ToolError(agent.ErrToolInput, "HTTP 404 not found")
		}, agent.ReadOnly()), addresses(10), 11},
		{"together", shell(agent.ReadOnly()), []fake.Step{try(0, 9), try(9, 1), fake.Reply("done")}, 3},
	} {
		p := fake.New(c.steps...)
		a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, c.tool)})
		res, err := a.Run(t.Context(), nil, agent.UserText("go"))
		if err != nil || res.Text != "done" || len(p.Requests()) != c.want {
			t.Fatalf("%s: %v, %+v", c.name, err, res)
		}
		if last := p.Requests()[c.want-1].ToolChoice == agent.ToolChoiceNone; last != (c.want == 7) {
			t.Errorf("%s: closed %v", c.name, last)
		}
	}
}

// Real work of 31/12: a model tried commands on a PDF, all refused, and lost
// with them the tool made for it. Only the commands are put away.
func TestRefusedToolIsPutAway(t *testing.T) {
	var made atomic.Int32
	refuse := func(o ...agent.ToolOption) agent.Tool {
		return agent.NewTool("bash", "Run", func(context.Context, struct {
			Command string `json:"command"`
		}) (string, error) {
			return "", agent.ToolError(agent.ErrToolInput, "Not run: use make.")
		}, o...)
	}
	try := func(n int) fake.Step {
		return fake.Call("bash", `{"command":"try `+strconv.Itoa(n)+`"}`)
	}
	six := []fake.Step{try(0), try(1), try(2), try(3), try(4), try(5)}
	run := func(bash agent.Tool, more ...fake.Step) (fake.Script, *agent.Result) {
		return ranWith(t, tools(t, bash, constant("make", &made)), append(slices.Clone(six), more...)...)
	}
	p, res := run(refuse(agent.Internal()), fake.Call("make", `{}`), fake.Reply("done"))
	told := p.Requests()[6]
	if word := told.Messages[len(told.Messages)-1].Text(); !strings.HasPrefix(word, "bash refused you") || told.ToolChoice == agent.ToolChoiceNone {
		t.Errorf("%q, %q", word, told.ToolChoice)
	}
	if made.Load() != 1 || res.Text != "done" {
		t.Errorf("%d made, %q", made.Load(), res.Text)
	}
	// and one that goes on with it comes to its answer
	p, res = run(refuse(agent.Internal()), try(6), try(7), fake.Reply("done"))
	last := p.Requests()[8]
	if last.ToolChoice != agent.ToolChoiceNone || res.Text != "done" || !strings.Contains(last.Messages[len(last.Messages)-2].Result.Content, "put away") {
		t.Errorf("%q %q", last.ToolChoice, res.Text)
	}
	// what the user does not allow is not done in some other way
	if p, _ = run(refuse(), fake.Reply("done")); p.Requests()[6].ToolChoice != agent.ToolChoiceNone {
		t.Error("told to do with another tool what was not allowed")
	}
}

func ranWith(t *testing.T, with agent.Registry, steps ...fake.Step) (fake.Script, *agent.Result) {
	t.Helper()
	p := fake.New(steps...)
	res, err := newAgent(t, agent.Config{Provider: p, Tools: with}).Run(t.Context(), nil, agent.UserText("go"))
	if err != nil {
		t.Fatal(err)
	}
	return p, res
}

// Repeating the exact same refused call still puts only that tool away.
func TestRepeatedSameRefusalPutsAwayTool(t *testing.T) {
	var made atomic.Int32
	refuse := agent.NewTool("bash", "Run", func(context.Context, struct {
		Command string `json:"command"`
	}) (string, error) {
		return "", agent.ToolError(agent.ErrToolInput, "Not run: use make.")
	}, agent.Internal())
	try := func(n int) fake.Step {
		return fake.Call("bash", `{"command":"try `+strconv.Itoa(n)+`"}`)
	}
	for name, six := range map[string][]fake.Step{
		"at first":                    {try(0), try(0), try(1), try(2), try(3), try(4)},
		"when it is not run any more": {try(0), try(1), try(2), try(3), try(1), try(2)},
	} {
		made.Store(0)
		p := fake.New(append(six, fake.Call("make", `{}`), fake.Reply("done"))...)
		a := newAgent(t, agent.Config{Provider: p, Tools: tools(t, refuse, constant("make", &made))})
		res, err := a.Run(t.Context(), nil, agent.UserText("go"))
		if err != nil {
			t.Fatal(err)
		}
		told := p.Requests()[6]
		if word := told.Messages[len(told.Messages)-1].Text(); !strings.HasPrefix(word, "bash refused you") || told.ToolChoice == agent.ToolChoiceNone {
			t.Errorf("%s: %q, %q", name, word, told.ToolChoice)
		}
		if made.Load() != 1 || res.Text != "done" {
			t.Errorf("%s: %d made, %q", name, made.Load(), res.Text)
		}
	}
}

// addresses are n pages asked for one after the other, and an answer.
func addresses(n int) []fake.Step {
	var out []fake.Step
	for i := range n {
		out = append(out, fake.Step{Calls: []agent.ToolCall{{Name: "fetch", Input: json.RawMessage(`{"url":"https://a.it/` + strconv.Itoa(i) + `"}`)}}})
	}
	return append(out, fake.Reply("done"))
}

// work is a run of the tools real work is made of: one that changes a file, a
// command, one that reads and one that searches.
func work(t *testing.T) agent.Registry {
	type in struct {
		Path    string `json:"path,omitempty"`
		Old     string `json:"old,omitempty"`
		Pattern string `json:"pattern,omitempty"`
		Command string `json:"command,omitempty"`
	}
	n := 0
	see := func(_ context.Context, in in) (string, error) {
		n++
		return in.Path + in.Pattern + strconv.Itoa(n), nil
	}
	return tools(t,
		agent.NewTool("edit", "changes", func(_ context.Context, in in) (string, error) {
			if in.Old != "" {
				return "", agent.ToolError(agent.ErrToolInput, "It is not in the file.")
			}
			return "Edited.", nil
		}, agent.Edits(), agent.Internal()),
		agent.NewTool("bash", "runs", func(context.Context, in) (string, error) { return "(no output)", nil }, agent.Internal()),
		agent.NewTool("read", "reads", see, agent.ReadOnly()),
		agent.NewTool("grep", "searches", see, agent.ReadOnly()))
}

// Work that goes on is never stopped, however long, and whatever its checks
// say: all this was, before it was tried (31/12).
func TestRealWorkIsNeverStopped(t *testing.T) {
	times := func(n int, calls ...string) (out []fake.Step) {
		for i := range n {
			for _, c := range calls {
				name, input, _ := strings.Cut(strings.ReplaceAll(c, "#", strconv.Itoa(i)), " ")
				out = append(out, fake.Call(name, input))
			}
		}
		return out
	}
	const wrote = `edit {"path":"README.md"}`
	for name, script := range map[string][]fake.Step{
		"a change and its checks": times(10, `edit {"path":"a#.go"}`, `bash {"command":"build"}`, `bash {"command":"vet"}`, `bash {"command":"fmt"}`),
		"changes by command":      times(10, `bash {"command":"sed # a"}`, `bash {"command":"build"}`, `bash {"command":"vet"}`),
		"many changes":            times(80, `edit {"path":"slide#"}`),
		"one error, many files":   times(9, `edit {"path":"f#","old":"x"}`),
		"files of one name":       append(times(1, wrote), times(10, `read {"path":"/w/p#/README.md"}`)...),
		"searches in one file":    append(times(1, wrote), times(10, `grep {"path":"README.md","pattern":"#"}`)...),
		"a file commands change":  append(times(1, wrote), times(10, `bash {"command":"sed # README.md"}`, `read {"path":"README.md"}`)...),
	} {
		got, _, res := loopRun(t, agent.Config{Tools: work(t)}, append(script, fake.Reply("done")))
		if res.Text != "done" || len(got) != len(script) || strings.Contains(strings.Join(got, ""), "Not run") {
			t.Errorf("%s: %d of %d, %s %q", name, len(got), len(script), res.Stop, got)
		}
	}
}
