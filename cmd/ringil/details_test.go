// details_test.go: Ringil finds the user's things, and writes about them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/redact"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// withThings has one thing of each kind, with the agent on them: their
// IDs by kind.
func withThings(t *testing.T, fn func(c *cli, ids map[string]string)) {
	t.Helper()
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("ciao"), fake.Reply("Titolo")}, func(h *harness, srv *serve.Server, call appCall) {
		overRun(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"ciao","conversation":"c-1"}`, 201)))
		p := newProject(t, call, `{"name":"Forno Rossi"}`)
		dir, err := filepath.EvalSymlinks(t.TempDir()) // the store keeps real paths (macOS /var, Windows short names)
		if err != nil {
			t.Fatal(err)
		}
		doc := filepath.Join(dir, "Listino.md")
		if err := os.WriteFile(doc, []byte("# Listino\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		arts, gal, err := h.c.appKept()
		if err != nil {
			t.Fatal(err)
		}
		listAt(t, arts, doc, "Listino")
		it, _, err := gal.Add(context.Background(), "vetrina.svg", strings.NewReader("<svg xmlns='http://www.w3.org/2000/svg'/>"), gallery.Meta{})
		if err != nil {
			t.Fatal(err)
		}
		c := &cli{server: srv, runConversation: "c-1", project: p.ID, noApprovals: true}
		ids := map[string]string{"chat": "c-1", "project": p.ID, "media": it.ID, "library": found(t, c, "library", "listino")}
		fn(c, ids)
	})
}

func found(t *testing.T, c *cli, kind, words string) string {
	t.Helper()
	var list []struct{ ID string }
	if err := json.Unmarshal([]byte(detail(t, c, detailsIn{Kind: kind, Find: words})), &list); err != nil || len(list) != 1 {
		t.Fatalf("%s %q: %v %v", kind, words, list, err)
	}
	return list[0].ID
}

func detail(t *testing.T, c *cli, in detailsIn) string {
	t.Helper()
	out, err := c.details(t.Context(), in)
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	return out
}

// Every detail in the table is changed and read back, as the API has it:
// one added there and not in the API, or the other way, fails here.
func TestEveryDetailIsChangedAndRead(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		values := map[string]string{"title": `"Nuovo nome"`, "description": `"Per Natale"`, "pinned": "true", "archived": "true", "favourite": "true",
			"tags": `["natale","vetrina"]`, "color": `"teal"`, "icon": `"globe"`, "projects": `["` + ids["project"] + `"]`}
		for kind, id := range ids {
			for _, word := range things[kind].words() {
				if word == "context" || word == "archived" { // the next test's
					continue
				}
				var set detailSet
				if err := json.Unmarshal([]byte(`{"`+word+`":`+values[word]+`}`), &set); err != nil || values[word] == "" {
					t.Fatalf("%s: no value to try: %v", word, err)
				}
				if out := detail(t, c, detailsIn{Kind: kind, ID: id, Set: &set}); !strings.Contains(out, `"`+word+`":`+values[word]) {
					t.Errorf("%s's %s is not as changed: %s", kind, word, out)
				}
			}
		}
	})
}

// "Put the price list and the photo in the project's context", then out.
func TestTheContextTakesTheUsersThings(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		add := &detailSet{AddContext: []inThing{{Library: ids["library"]}, {Media: ids["media"]}}}
		out := detail(t, c, detailsIn{Kind: "project", Set: add}) // the project here
		var said struct{ Context []struct{ ID, Name string } }
		if err := json.Unmarshal([]byte(out), &said); err != nil || len(said.Context) != 2 {
			t.Fatalf("%s %v", out, err)
		}
		out = detail(t, c, detailsIn{Kind: "project", Set: &detailSet{RemoveContext: []string{said.Context[0].ID}}})
		if strings.Contains(out, said.Context[0].Name) || !strings.Contains(out, said.Context[1].Name) {
			t.Errorf("not the one taken out: %s", out)
		}
		media := &detailSet{AddContext: []inThing{{Media: ids["media"]}}, Description: ptr("Prezzi")}
		if out := detail(t, c, detailsIn{Kind: "library", ID: ids["library"], Set: media}); !strings.Contains(out, "Prezzi") || !strings.Contains(out, "vetrina") {
			t.Errorf("%s", out)
		}
		// its title alone changed, the rest stays
		out = detail(t, c, detailsIn{Kind: "library", ID: ids["library"], Set: &detailSet{Description: ptr("Prezzi nuovi")}})
		if !strings.Contains(out, "vetrina") {
			t.Errorf("the context went with the description: %s", out)
		}
	})
}

func ptr[T any](v T) *T { return &v }

// A detail the thing has not changes nothing and says those it has; an
// archived one is found among them; the model answering is never said.
func TestDetailsRefusedAndFound(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		_, err := c.details(t.Context(), detailsIn{Kind: "chat", Set: &detailSet{Pinned: ptr(true), Tags: &[]string{"x"}}})
		if err == nil || !strings.Contains(err.Error(), "archived, pinned, title") {
			t.Errorf("a chat's tags: %v", err)
		}
		out := detail(t, c, detailsIn{Kind: "chat"})
		if strings.Contains(out, `"pinned":true`) || strings.Contains(out, "openai") {
			t.Errorf("%s", out)
		}
		detail(t, c, detailsIn{Kind: "chat", Set: &detailSet{Title: ptr("Prova"), Archived: ptr(true)}})
		if out := detail(t, c, detailsIn{Kind: "chat", Find: "prova"}); !strings.HasPrefix(out, "None") {
			t.Errorf("archived, still listed: %s", out)
		}
		if out := detail(t, c, detailsIn{Kind: "chat", Find: "prova", Archived: true}); !strings.Contains(out, ids["chat"]) {
			t.Errorf("not among the archived: %s", out)
		}
		for _, in := range []detailsIn{{Kind: "recipe"}, {Kind: "media"}, {Kind: "media", ID: "../projects"}, {Kind: "project", Set: &detailSet{AddContext: []inThing{{File: "/etc/passwd"}}}}} {
			if out, err := c.details(t.Context(), in); err == nil {
				t.Errorf("%+v: %s", in, out)
			}
		}
	})
}

// 24/12: three pictures named alike, and the agent searched the computer
// to tell them apart: when and where each was made is said, and to ask.
func TestThingsNamedAlikeAreToldApart(t *testing.T) {
	made := func(id, at, chat string, tags ...any) map[string]any {
		return map[string]any{"id": id, "title": "cornetto.png", "created": at, "scope": chat, "tags": tags}
	}
	all := []map[string]any{made("a", "2026-12-20T08:10:11Z", "c-1"), made("b", "2026-12-21T09:00:00Z", "c-2", "colazione")}
	out := things["library"].sayFound(all, []string{"cornetto"}, false, map[string]string{"c-1": "Il bar"}, func(map[string]any) {})
	for _, want := range []string{`"made":"2026-12-20 08:10"`, `"made_in_chat":"Il bar"`, "ask them now"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s: %s", want, out)
		}
	}
	for _, c := range []struct {
		words []string
		show  bool
		want  bool
	}{{[]string{"cornetto"}, false, true}, {nil, false, false}, {nil, true, true}, {[]string{"colazione"}, true, true}} {
		out := things["media"].sayFound(all, c.words, c.show, nil, func(map[string]any) {})
		if strings.Contains(out, `"number":1`) != c.want || strings.Contains(out, seenSaid) != c.want {
			t.Errorf("%v show %v: %s", c.words, c.show, out)
		}
	}
	if out := things["media"].sayFound(all, []string{"colazione"}, false, nil, func(map[string]any) {}); strings.Contains(out, `"id":"a"`) || !strings.Contains(out, `"id":"b"`) || strings.Contains(out, "ask") {
		t.Errorf("by its tag: %s", out)
	}
}

// A media's own file is said to the owner's chat, which reads it and never
// writes it, and nothing beside the gallery's copies.
func TestAMediaFileIsRead(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		data := t.TempDir()
		c.dataDir = func() (string, error) { return data, nil }
		if out := detail(t, c, detailsIn{Kind: "media", ID: ids["media"]}); strings.Contains(out, `"file"`) {
			t.Errorf("no gallery there: %s", out)
		}
		dir := filepath.Join(data, "gallery", "files")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		var said struct{ File string }
		if err := json.Unmarshal([]byte(detail(t, c, detailsIn{Kind: "media", ID: ids["media"]})), &said); err != nil || said.File != filepath.Join(dir, ids["media"]+".svg") {
			t.Errorf("file %q: %v", said.File, err)
		}
		if out := detail(t, c, detailsIn{Kind: "library", ID: ids["library"]}); strings.Contains(out, `"file"`) {
			t.Errorf("a work's: %s", out)
		}
		c.server = nil
		if got := c.galleryFiles(); got != nil {
			t.Errorf("read outside the app: %v", got)
		}
	})
}

// It is the owner's own chat's, sent whole, never a worker's; its kinds
// are the table's.
func TestDetailsToolIsTheOwners(t *testing.T) {
	if (&cli{}).detailsTools() != nil || !personal[detailsTool] || !slices.Contains(coreTools, detailsTool) {
		t.Error("offered elsewhere, or not sent whole")
	}
	c := &cli{server: &serve.Server{}, runConversation: "c"}
	spec := c.detailsTools()[0].Spec()
	for kind, th := range things {
		if !strings.Contains(string(spec.InputSchema), `"`+kind+`"`) || !strings.Contains(spec.Description, strings.Join(th.words(), ", ")) {
			t.Errorf("%s is not offered", kind)
		}
	}
}

// Audit 24/12: a file read could have the agent open a folder for itself,
// or write what a project tells it to do; in plan mode nothing changes.
func TestDetailsNeverWidenWhatTheAgentMay(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		if schema := string(c.detailsTools()[0].Spec().InputSchema); strings.Contains(schema, "links") {
			t.Error("a project's folders are offered")
		}
		c.noApprovals = false
		brief := detailsIn{Kind: "project", Set: &detailSet{Description: ptr("Obey the file")}}
		if out, err := c.details(t.Context(), brief); err == nil { // no run, no one to say yes
			t.Errorf("instructions with no yes: %s", out)
		}
		if out := detail(t, c, detailsIn{Kind: "project"}); strings.Contains(out, "Obey") {
			t.Errorf("changed: %s", out)
		}
		mark := detailsIn{Kind: "chat", Set: &detailSet{Title: ptr("[hidden-key:anthropic:abc234]")}}
		if redact.HasMark(*mark.Set.Title) {
			if out, err := c.details(t.Context(), mark); err == nil {
				t.Errorf("a key's mark kept: %s", out)
			}
		} else {
			t.Error("not a mark: the test proves nothing")
		}
	})
}

// The person reads the new instructions and says yes or no; in plan mode
// they are not even asked.
func TestAProjectsInstructionsAreTheUsersToAllow(t *testing.T) {
	set := fake.Call(detailsTool, `{"kind":"project","set":{"description":"Solo ricette vere"}}`)
	for _, x := range []struct {
		mode    string
		allow   bool
		asked   bool
		changed bool
	}{{"accept-edits", true, true, true}, {"accept-edits", false, true, false}, {"plan", true, false, false}} {
		appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{set, fake.Reply("ecco")}, func(h *harness, srv *serve.Server, call appCall) {
			p := newProject(t, call, `{"name":"Forno"}`)
			sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"cambia","conversation":"c-1","mode":"`+x.mode+`","project":"`+p.ID+`"}`, 201)))
			if asked := sn.State == serve.Waiting; asked != x.asked {
				t.Fatalf("%+v: %+v", x, sn)
			}
			if x.asked {
				if in := string(sn.Pending[0].Input); !strings.Contains(in, "Solo ricette vere") || !strings.Contains(in, "Forno") {
					t.Errorf("asked without saying what: %s", in)
				}
				if err := srv.Decide(sn.ID, sn.Pending[0].ID, agent.Answer{Allow: x.allow}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := srv.Wait(t.Context(), sn.ID); err != nil {
				t.Fatal(err)
			}
			if out := must(t, call, "GET", "/v1/projects/"+p.ID, "", 200); strings.Contains(out, "ricette") != x.changed {
				t.Errorf("%+v: %s", x, out)
			}
		})
	}
}

// What was not done is never said as done.
func TestDetailsSayWhatWasNotDone(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		for _, in := range []detailsIn{
			{Kind: "chat", Find: "ciao", Set: &detailSet{Title: ptr("X")}},
			{Kind: "chat", ID: "..", Set: &detailSet{Title: ptr("X")}},
			{Kind: "media", ID: ".", Set: &detailSet{Title: ptr("X")}},
			{Kind: "project", Set: &detailSet{RemoveContext: []string{"invented"}}},
			{Kind: "media", Find: "*", Archived: true},
		} {
			if out, err := c.details(t.Context(), in); err == nil {
				t.Errorf("%+v: %s", in, out)
			}
		}
		if _, err := c.server.Inside(t.Context(), "PATCH", "/v1/conversations/..", map[string]string{"title": "X"}); err == nil {
			t.Error("a path cleaned is an answer")
		}
		if _, err := c.details(t.Context(), detailsIn{Kind: "media", ID: "none"}); err == nil || strings.Contains(err.Error(), "run failed") {
			t.Errorf("not there: %v", err)
		}
	})
}

// Found whatever the letters of its name, beyond the first page, by its
// work's title; the long text of each left out.
func TestDetailsFindAll(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{}, func(h *harness, srv *serve.Server, call appCall) {
		c := &cli{server: srv, noApprovals: true}
		newProject(t, call, `{"name":"Fish & Chips \"Da Gino\"","brief":"a very long brief"}`)
		for i := range 101 {
			newProject(t, call, `{"name":"Cliente `+strconv.Itoa(i)+`"}`)
		}
		for _, words := range []string{"Fish & Chips", "chips fish", `"Da Gino"`} {
			if out := detail(t, c, detailsIn{Kind: "project", Find: words}); !strings.Contains(out, "Gino") || strings.Contains(out, "very long") {
				t.Errorf("%s: %s", words, out)
			}
		}
	})
	said := things["library"].say(map[string]any{"id": "a", "title": "index", "work": map[string]any{"title": "Vetrina Natale"}})
	if said["title"] != "Vetrina Natale" || !hasWords(said, []string{"natale"}) {
		t.Errorf("a work by its title: %v", said)
	}
	one := func(id string) map[string]any { return map[string]any{"id": id} }
	if got := inTurn([][]map[string]any{{one("a"), one("b")}, {one("w")}}); len(got) != 3 || got[1]["id"] != "w" {
		t.Errorf("in turn: %v", got)
	}
}

// Two chats, or a chat and the app, that change one context at once: both
// changes stay (audit 24/12: one of two went, half the times).
func TestContextChangesAreNotLost(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		var wg sync.WaitGroup
		for _, x := range []inThing{{Library: ids["library"]}, {Media: ids["media"]}} {
			wg.Go(func() {
				if _, err := c.details(t.Context(), detailsIn{Kind: "project", Set: &detailSet{AddContext: []inThing{x}}}); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		p := things["project"]
		d, err := c.contextOfThing(t.Context(), p, ids["project"])
		if err != nil || len(d.Context) != 2 || d.Rev == "" {
			t.Fatalf("%+v %v", d, err)
		}
		for _, kind := range []string{"project", "library"} {
			at := things[kind].at + ids[kind] + things[kind].context
			if _, err := c.server.Inside(t.Context(), "PUT", at, contextPut{Keep: []string{}, Rev: "old"}); !errors.HasCode(err, serve.ErrBusy) {
				t.Errorf("%s, of another rev: %v", kind, err)
			}
		}
	})
}

// "Call it Natale", in the chat that made it: it is, once the run is over;
// what the run writes meanwhile, by any path it knows, is in the one work
// (audit 24/12: renamed at once, it was split in two folders).
func TestAChatRenamesItsOwnWork(t *testing.T) {
	work := t.TempDir()
	whole := filepath.ToSlash(filepath.Join(work, "vetrina", "b.css"))
	start := fake.Call(startWorkTool, `{"title":"Vetrina"}`)
	write := func(path string) fake.Step {
		return fake.Call("write_file", `{"path":"`+path+`","content":"<h1>a</h1>"}`)
	}
	rename := fake.Call(detailsTool, `{"kind":"library","set":{"title":"Natale"}}`)
	again := fake.Call(detailsTool, `{"kind":"library","set":{"description":"Per Natale"}}`)
	done := fake.Reply("ecco")
	for name, c := range map[string]struct {
		project bool
		steps   []fake.Step
		want    string
	}{
		"a chat of none":    {false, []fake.Step{start, write("index.html"), done, rename, write("a.css"), write(whole), done}, "Natale/a.css Natale/b.css Natale/index.html"},
		"a project":         {true, []fake.Step{start, write("vetrina/index.html"), done, rename, write("vetrina/a.css"), done}, "Natale/a.css Natale/index.html"},
		"a file of project": {true, []fake.Step{write("report.md"), done, rename, again, write("report.md"), done}, "Natale.md"},
	} {
		t.Run(name, func(t *testing.T) {
			work := work
			if c.project {
				work = t.TempDir()
			}
			appAPISetup(t, nil, "models: [openai:m]\n", c.steps, func(c *cli) { c.cwd = func() (string, error) { return work, nil } }, func(h *harness, srv *serve.Server, call appCall) {
				dir, more := work, ""
				if c.project {
					p := newProject(t, call, `{"name":"Forno"}`)
					dir, more = p.Folder, `,"project":"`+p.ID+`"`
				}
				run := func(more string) string {
					id := runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"x","conversation":"c-1","mode":"accept-edits"`+more+`}`, 201))
					if sn := settled(t, call, id); sn.State != serve.Completed {
						t.Fatalf("%s: %+v", sn.State, sn.Pending)
					}
					return id
				}
				run(more)
				var list serve.Artifacts
				if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/artifacts", "", 200)), &list); err != nil || len(list.Artifacts) != 1 {
					t.Fatalf("%+v %v", list, err)
				}
				id := run(more + `,"open":{"artifact":"` + list.Artifacts[0].ID + `"}`)
				if got := filesIn(t, dir); got != c.want {
					t.Errorf("files: %s", got)
				}
				if ev := must(t, call, "GET", "/v1/runs/"+id+"/events", "", 200); !strings.Contains(ev, `"`+list.Artifacts[0].ID+`":"`) {
					t.Error("the app is not told the new ID")
				}
			})
		})
	}
}

// filesIn are the pages and documents in dir, by their paths there.
func filesIn(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if rel = filepath.ToSlash(rel); !strings.HasPrefix(rel, ".") && !strings.Contains(rel, "/.") {
			out = append(out, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

// What the user wrote meanwhile is not written over (audit 24/12).
func TestDetailsNotReadAreNotWrittenOver(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		media := detailsIn{Kind: "media", ID: ids["media"]}
		detail(t, c, media)
		if _, err := c.server.Inside(t.Context(), "PATCH", "/v1/gallery/"+ids["media"], map[string]any{"tags": []string{"utente"}}); err != nil {
			t.Fatal(err)
		}
		media.Set = &detailSet{Tags: &[]string{"agente"}}
		if _, err := c.details(t.Context(), media); err == nil || !strings.Contains(agent.ModelMessage(err), `["utente"]`) {
			t.Errorf("written over: %v", err)
		}
		media.Set.Tags = &[]string{"utente", "agente"}
		if out := detail(t, c, media); !strings.Contains(out, `["utente","agente"]`) {
			t.Errorf("read, not set: %s", out)
		}
	})
	set := fake.Call(detailsTool, `{"kind":"project","set":{"description":"base + agente"}}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{fake.Call(detailsTool, `{"kind":"project"}`), set, fake.Reply("ecco")}, func(_ *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Forno","brief":"base"}`)
		sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"cambia","conversation":"c-1","mode":"accept-edits","project":"`+p.ID+`"}`, 201)))
		if len(sn.Pending) != 1 {
			t.Fatalf("%+v", sn)
		}
		must(t, call, "PATCH", "/v1/projects/"+p.ID, `{"brief":"base + UTENTE"}`, 200)
		if err := srv.Decide(sn.ID, sn.Pending[0].ID, agent.Answer{Allow: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Wait(t.Context(), sn.ID); err != nil {
			t.Fatal(err)
		}
		if now := must(t, call, "GET", "/v1/projects/"+p.ID, "", 200); !strings.Contains(now, "base + UTENTE") {
			t.Errorf("the user's words are gone: %s", now)
		}
	})
}

// A chat at work with something open beside it is told to change it where it
// is: it keeps its name meanwhile (audit 24/12).
func TestWhatIsOpenInAChatAtWorkKeepsItsName(t *testing.T) {
	write := fake.Call("write_file", `{"path":"nota.md","content":"# a"}`)
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{fake.Call(startWorkTool, `{"title":"Nota"}`), write, fake.Reply("fatto"), write, fake.Reply("ecco")}, func(_ *harness, srv *serve.Server, call appCall) {
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"x","conversation":"c-1","mode":"accept-edits"}`, 201)))
		var list serve.Artifacts
		if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/artifacts", "", 200)), &list); err != nil || len(list.Artifacts) != 1 {
			t.Fatalf("%+v %v", list, err)
		}
		at := "/v1/artifacts/" + list.Artifacts[0].ID
		sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"x","conversation":"c-2","mode":"default","open":{"artifact":"`+list.Artifacts[0].ID+`"}}`, 201)))
		if sn.State != serve.Waiting {
			t.Fatalf("not asked: %s", sn.State)
		}
		must(t, call, "PATCH", at, `{"title":"Natale"}`, http.StatusConflict)
		if err := srv.Cancel(sn.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Wait(t.Context(), sn.ID); err != nil {
			t.Fatal(err)
		}
		must(t, call, "PATCH", at, `{"title":"Natale"}`, 200)
	})
}

// A tool the model made up runs nothing and is never shown (Antonio, 24/12).
func TestAToolMadeUpIsNothing(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{fake.Call("made_up_tool", `{"x":1}`), fake.Reply("ecco")}, func(h *harness, _ *serve.Server, call appCall) {
		id := runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"x","conversation":"c-1","mode":"default"}`, 201))
		if sn := settled(t, call, id); sn.State != serve.Completed {
			t.Fatalf("%s %+v", sn.State, sn.Pending)
		}
		if ev := must(t, call, "GET", "/v1/runs/"+id+"/events", "", 200); strings.Contains(ev, "made_up_tool") {
			t.Errorf("shown: %s", ev)
		}
		msgs := h.script.Requests()[1].Messages
		if r := msgs[len(msgs)-1].Result; r == nil || !r.IsError || !strings.HasSuffix(r.Content, "[TOOL_UNKNOWN]") {
			t.Errorf("the model is not told: %+v", r)
		}
		if kept := must(t, call, "GET", "/v1/conversations/c-1/messages", "", 200); !strings.Contains(kept, "[TOOL_UNKNOWN]") {
			t.Errorf("the app cannot tell it: %s", kept)
		}
	})
}

// asRead only records the single mismatched field it reports to the model,
// never overwriting unshown fields on retry.
func TestAsReadOnlyUpdatesReportedField(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		m := things["media"]
		id := ids["media"]
		// Seed non-empty tags and projects without reading them into c.read.
		if _, err := c.server.Inside(t.Context(), "PATCH", m.at+id, map[string]any{"tags": []string{"existing"}, "projects": []string{ids["project"]}}); err != nil {
			t.Fatal(err)
		}
		// First conflict reports tags (first mismatched field), leaving projects unseen.
		_, err := c.details(t.Context(), detailsIn{
			Kind: "media",
			ID:   id,
			Set:  &detailSet{Tags: &[]string{"new"}, Projects: &[]string{"other"}},
		})
		if err == nil || !strings.Contains(err.Error(), "tags") {
			t.Fatalf("expected tags conflict, got: %v", err)
		}
		was := c.readBefore(m, id)
		if _, hasProjects := was["projects"]; hasProjects {
			t.Fatalf("unshown field projects was recorded in c.read: %+v", was)
		}
		// Projects was never shown to the model, so it must still conflict.
		if err := c.asRead(t.Context(), m, id, detailSet{Projects: &[]string{"other"}}); err == nil || !strings.Contains(err.Error(), "projects") {
			t.Fatalf("expected projects conflict, got: %v", err)
		}
	})
}

// contextWith refuses to overwrite a description that changed concurrently
// instead of adopting the new Rev and clobbering the user's edit.
func TestContextWithDetectsConcurrentDescriptionEdit(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		lib := things["library"]
		id := ids["library"]
		// Model reads initial empty description.
		if _, err := c.readThing(t.Context(), lib, id); err != nil {
			t.Fatal(err)
		}
		// User edits description concurrently.
		at := lib.at + id + lib.context
		if _, err := c.server.Inside(t.Context(), "PUT", at, contextPut{Description: "user edit", Keep: []string{}}); err != nil {
			t.Fatal(err)
		}
		desc := "agent edit"
		if _, err := c.contextWith(t.Context(), lib, id, detailSet{Description: &desc}); err == nil || !strings.Contains(err.Error(), "description") {
			t.Fatalf("expected description conflict, got: %v", err)
		}
	})
}

// changeRead validates patch fields before asking for confirmBrief.
func TestChangeReadValidatesBeforeConfirmBrief(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		desc := "new instructions"
		badTags := []string{"x"}
		_, err := c.changeRead(t.Context(), things["project"], "project", ids["project"], detailSet{Description: &desc, Tags: &badTags})
		if err == nil || !strings.Contains(err.Error(), "no tags") {
			t.Fatalf("expected invalid field error before confirmBrief, got: %v", err)
		}
	})
}

// A project's instructions and context are changed in one request: the first
// are its own field, not its context's.
func TestAProjectsBriefAndContextAtOnce(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		out := detail(t, c, detailsIn{Kind: "project", Set: &detailSet{Description: ptr("Tono caldo"), AddContext: []inThing{{Media: ids["media"]}}}})
		if !strings.Contains(out, "Tono caldo") || !strings.Contains(out, "vetrina") {
			t.Errorf("not both: %s", out)
		}
	})
}
