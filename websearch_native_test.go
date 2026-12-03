// websearch_native_test.go: the model's own web search, asked when the
// agent has no web_search tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// 03/12: the model searches by itself first, where its provider can; the
// host's web_search goes too, for a provider without (SearchTools).
func TestNativeSearchAsked(t *testing.T) {
	tool := agent.NewTool("web_search", "the host's", func(context.Context, struct{}) (string, error) { return "", nil })
	for name, c := range map[string]struct {
		on    bool
		tools []agent.Tool
		want  bool
	}{
		"on, no tool":  {true, nil, true},
		"on, the tool": {true, []agent.Tool{tool}, true},
		"off":          {false, nil, false},
	} {
		reg, err := agent.NewRegistry(c.tools...)
		if err != nil {
			t.Fatal(err)
		}
		p := fake.New(fake.Reply("ok"))
		if _, err := newAgent(t, agent.Config{Provider: p, Tools: reg, WebSearch: c.on}).Run(context.Background(), nil, agent.UserText("x")); err != nil {
			t.Fatal(err)
		}
		if got := p.Requests()[0].WebSearch; got != c.want {
			t.Errorf("%s: WebSearch %v", name, got)
		}
	}
}

// A search the model ran is kept with its answer, out of its text, and
// survives the session's JSON.
func TestSearchPartIsNotText(t *testing.T) {
	m := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{
		agent.SearchPart("gemini 4 neon", []agent.Page{{Title: "Neon", URL: "https://a.example/n"}}),
		{Type: agent.PartText, Text: "Neon è uscito."},
	}}
	if m.Text() != "Neon è uscito." || m.ModelText() != "Neon è uscito." {
		t.Fatalf("%q %q", m.Text(), m.ModelText())
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back agent.Message
	if err := json.Unmarshal(data, &back); err != nil || back.Parts[0].Type != agent.PartSearch || back.Parts[0].Found[0].URL != "https://a.example/n" {
		t.Fatalf("%s %+v %v", data, back, err)
	}
	if c := m.Clone(); &c.Parts[0].Found[0] == &m.Parts[0].Found[0] {
		t.Fatal("Clone shares the pages")
	}
}

// The searches go with the model's event, for the app to show them while
// the run goes.
func TestSearchesInTheModelEvent(t *testing.T) {
	search := agent.SearchPart("neon", []agent.Page{{URL: "https://a.example"}})
	p := fake.New(fake.Step{Chunks: []string{"ok"}, Searches: []agent.Part{search}})
	var got []agent.Part
	a := newAgent(t, agent.Config{Provider: p, WebSearch: true, Observers: []agent.Observer{func(ev agent.Event) {
		if ev.Kind == agent.EventModel {
			got = ev.Searches
		}
	}}})
	res, err := a.Run(context.Background(), nil, agent.UserText("x"))
	if err != nil || len(got) != 1 || got[0].Text != "neon" || res.Text != "ok" {
		t.Fatalf("%+v %v %+v", got, err, res)
	}
}

// The pages that support a text follow it as links, once each, by their
// site: the app shows them as chips. Only web addresses, written so that
// Markdown reads them whole.
func TestCiteSources(t *testing.T) {
	got := agent.CiteSources("Neon è uscito.", []agent.Page{
		{URL: "https://www.9to5google.com/n"},
		{URL: "https://9to5google.com/n"},
		{URL: "https://www.9to5google.com/n"},
		{URL: "javascript:alert(1)"},
		{URL: "https://it.wikipedia.org/wiki/Città_(film) x"},
		{Site: "Blog.Google", URL: "https://vertexaisearch.cloud.google.com/r/A"},
		{Title: "Introducing Neon - Google", URL: "https://blog.google/neon"},
		{Site: "a](x) [b.c", URL: "https://x.example/1"},
		{Title: "paypal.com", URL: "https://evil.example/p"},
	})
	want := "Neon è uscito. [9to5google.com](<https://www.9to5google.com/n>) [9to5google.com](<https://9to5google.com/n>)" +
		" [blog.google](<https://vertexaisearch.cloud.google.com/r/A>) [blog.google](<https://blog.google/neon>) [x.example](<https://x.example/1>) [evil.example](<https://evil.example/p>)"
	if got != want {
		t.Fatalf("%q", got)
	}
	if agent.CiteSources("x", nil) != "x" {
		t.Fatal("no pages")
	}
}

// Audit 03/12: a page a provider sends goes to the app as a link: only
// the web's, each once.
func TestSearchPartKeepsOnlyLinks(t *testing.T) {
	p := agent.SearchPart("q", []agent.Page{{URL: "javascript:alert(1)"}, {URL: "https://a.example/x"}, {URL: "https://a.example/x"}, {URL: "data:text/html,x"}, {URL: "https://b.example/<x>"}})
	p.AddPage(agent.Page{URL: "vbscript:x"})
	p.AddPage(agent.Page{URL: "http://c.example"})
	if len(p.Found) != 2 || p.Found[0].URL != "https://a.example/x" || p.Found[1].URL != "http://c.example" {
		t.Fatalf("%+v", p.Found)
	}
	for i := range 100 {
		p.AddPage(agent.Page{URL: "https://d.example/" + strconv.Itoa(i)})
	}
	if len(p.Found) != 50 {
		t.Fatalf("bounded: %d", len(p.Found))
	}
}

// Audit 03/12: a model or gateway without its own search refuses the
// request that asks for it; the run asks once more without, and does not
// ask for it again.
func TestNativeSearchRefusedGoesOnWithout(t *testing.T) {
	echo := agent.NewTool("echo", "echoes", func(context.Context, struct{}) (string, error) { return "x", nil })
	reg, err := agent.NewRegistry(echo)
	if err != nil {
		t.Fatal(err)
	}
	p := fake.NewWithInfo(agent.ModelInfo{Name: "m", OwnSearch: true}, fake.Fail(errors.New(agent.ErrProviderInput, "request refused 400")),
		fake.Call("echo", `{}`), fake.Reply("ok"))
	if _, err := newAgent(t, agent.Config{Provider: p, Tools: reg, WebSearch: true}).Run(context.Background(), nil, agent.UserText("x")); err != nil {
		t.Fatal(err)
	}
	var asked []bool
	for _, r := range p.Requests() {
		asked = append(asked, r.WebSearch)
	}
	if len(asked) != 3 || !asked[0] || asked[1] || asked[2] {
		t.Fatalf("asked %v", asked)
	}
}

// 03/12: an adapter with its own search leaves the host's out.
func TestSearchTools(t *testing.T) {
	req := &agent.Request{Tools: []agent.ToolSpec{{Name: "read"}, {Name: "web_search"}}}
	if len(agent.SearchTools(req)) != 2 {
		t.Fatal("off: all")
	}
	req.WebSearch = true
	if got := agent.SearchTools(req); len(got) != 1 || got[0].Name != "read" {
		t.Fatalf("%+v", got)
	}
}

// 03/12: a search's own rendering is kept, bounded, and only a search's.
func TestSearchWidget(t *testing.T) {
	p := agent.SearchPart("q", nil)
	p.SetWidget("<div>chip</div>")
	if p.Widget() != "<div>chip</div>" || p.Text != "q" {
		t.Fatalf("%+v", p)
	}
	big := agent.SearchPart("q", nil)
	big.SetWidget(strings.Repeat("x", 256<<10+1))
	img := agent.Part{Type: agent.PartImage, MIME: "text/html", Data: []byte("x")}
	if big.Widget() != "" || img.Widget() != "" {
		t.Fatal("too big, or not a search")
	}
}

// Audit 03/12: a conversation that called the host's web_search goes on
// with it: its own search is not used, the host's tool stays.
func TestOwnSearchNotAfterTheHosts(t *testing.T) {
	req := &agent.Request{WebSearch: true, Tools: []agent.ToolSpec{{Name: "web_search"}}, Messages: []agent.Message{
		agent.UserText("x"), {Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "c", Name: "web_search", Input: json.RawMessage(`{}`)}}}}}
	if agent.OwnSearch(req) || len(agent.SearchTools(req)) != 1 {
		t.Fatal("the host's goes on")
	}
	req.Messages = req.Messages[:1]
	if !agent.OwnSearch(req) || len(agent.SearchTools(req)) != 0 {
		t.Fatal("its own first")
	}
}

// 03/12 live: Gemini's citations go right after what they support, a site
// once at each place.
func TestCiteAt(t *testing.T) {
	text := "Neon è uscito. Costa 3 dollari."
	got := agent.CiteAt(text, []agent.Cite{
		{End: 15, Page: agent.Page{URL: "https://r.example/1", Site: "blog.google"}},
		{End: 15, Page: agent.Page{URL: "https://r.example/2", Site: "blog.google"}},
		{End: 15, Page: agent.Page{URL: "https://r.example/3", Site: "9to5google.com"}},
		{End: 99, Page: agent.Page{URL: "https://x.example/p"}},
		{End: 8, Page: agent.Page{URL: "javascript:x"}},
		{End: 6, Page: agent.Page{URL: "https://y.example/q"}},  // inside "è": after it
		{End: 31, Page: agent.Page{URL: "https://z.example/r"}}, // before the full stop: after it
	})
	want := "Neon è [y.example](<https://y.example/q>) uscito. [blog.google](<https://r.example/1>) [9to5google.com](<https://r.example/3>) Costa 3 dollari. [x.example](<https://x.example/p>) [z.example](<https://z.example/r>)"
	if got != want {
		t.Fatalf("%q", got)
	}
	if got := agent.CiteAt("«Sì»», ok", []agent.Cite{{End: 4, Page: agent.Page{URL: "https://a.example"}}}); got != "«Sì»», [a.example](<https://a.example>) ok" {
		t.Fatalf("%q", got)
	}
}

// audit 03/12: a model without a search of its own cannot have refused
// it: its refusal is said, not paid for again.
func TestRefusalOfAModelWithoutItsOwnSearch(t *testing.T) {
	p := fake.New(fake.Fail(errors.New(agent.ErrProviderInput, "request refused 400")), fake.Reply("never"))
	_, err := newAgent(t, agent.Config{Provider: p, WebSearch: true}).Run(context.Background(), nil, agent.UserText("x"))
	if !errors.HasCode(err, agent.ErrProviderInput) || len(p.Requests()) != 1 {
		t.Fatalf("%v, %d requests", err, len(p.Requests()))
	}
}

// audit 03/12: the queries of a search, each once, bounded.
func TestDistinctQueries(t *testing.T) {
	qs := []string{"a", "", "a", "b"}
	for i := range 100 {
		qs = append(qs, strconv.Itoa(i))
	}
	got := agent.DistinctQueries(qs)
	if len(got) != agent.MaxQueries || got[0] != "a" || got[1] != "b" {
		t.Fatalf("%v", got)
	}
	if parts := agent.SearchParts(nil, nil); len(parts) != 1 || parts[0].Text != "" {
		t.Fatalf("%+v", parts)
	}
}

// audit 03/12: the source links the adapters add go back to no model; the
// model's own links stay.
func TestAnswerTextWithoutAddedCites(t *testing.T) {
	text := agent.CiteAt("Neon è uscito. Costa poco.", []agent.Cite{{End: 15, Page: agent.Page{URL: "https://blog.google/n"}}})
	text = agent.CiteSources(text+" Vedi [la guida](https://x.example/g).", []agent.Page{{URL: "https://9to5google.com/n"}})
	m := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartText, Text: text}}}
	if got := m.AnswerText(); got != "Neon è uscito. Costa poco. Vedi [la guida](https://x.example/g)." {
		t.Fatalf("%q from %q", got, text)
	}
}
