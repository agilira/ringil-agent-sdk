// otherproject_test.go: another project's files are asked about first
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// "My shop's newsletter" does not touch a project's until its name was said
// in the chat, by Ringil's question too; then it is changed, and shown here.
func TestAnotherProjectsFiles(t *testing.T) {
	page := func(text string) string { return "<!DOCTYPE html><title>N</title><p>" + text + "</p>" }
	steps := []fake.Step{{}, {}, fake.Reply("In Dolce Forno Natale c'e' gia' una newsletter: riparto da quella?"), {}, {}, fake.Reply("Fatta")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Dolce Forno – Natale 2026"}`)
		file := filepath.Join(p.Folder, "news.html")
		if err := os.WriteFile(file, []byte(page("old")), 0o600); err != nil {
			t.Fatal(err)
		}
		read := fake.Call("read_file", saidJSON(map[string]string{"path": file}))
		write := fake.Call("write_file", saidJSON(map[string]string{"path": file, "content": page("new")}))
		copy(steps, []fake.Step{read, write})
		copy(steps[3:], []fake.Step{read, write})
		says(t, srv, "", "prepariamo la newsletter per la mia pasticceria")
		if got, _ := os.ReadFile(file); !strings.Contains(string(got), "old") {
			t.Fatalf("written unasked: %s", got)
		}
		reqs := h.script.Requests()
		if last := saidJSON(reqs[len(reqs)-1].Messages); !strings.Contains(last, "was not named in this chat") {
			t.Errorf("not told to ask: %s", last)
		}
		says(t, srv, "", "si")
		if got, _ := os.ReadFile(file); !strings.Contains(string(got), "new") {
			t.Errorf("not written once said: %s", got)
		}
	})
}

// The chat's words name a project when most of its name is there.
func TestNamed(t *testing.T) {
	const forno = "Dolce Forno – Natale 2026"
	for text, want := range map[string]bool{
		"riprendi la newsletter di Dolce Forno, Natale": true,
		"dolce forno 2026":                    false,
		"la newsletter di natale":             false,
		"la mia pasticceria":                  false,
		"natalizio fornosa dolcezza 20262026": false,
	} {
		if got := named([]serve.HistoryMessage{{Role: agent.RoleUser, Text: text}}, forno); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	said := []serve.HistoryMessage{{Role: agent.RoleTool, Text: forno}, {Role: agent.RoleUser, Text: forno, Notice: true}}
	if named(said, forno) || !named(nil, "–") || !named([]serve.HistoryMessage{{Text: "il b&b"}}, "B&B") {
		t.Error("what a tool read names it, or a name of no words is held back")
	}
}

// Commands may not write in another project either, by the sandbox, until
// the user names it; a folder of the same name elsewhere, and the chat's own
// inside another, are written (audit 24/12).
func TestCommandsKeepOutOfOtherProjects(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	write := fake.Call("bash", `{"command":"mkdir -p a/immagini; echo x > a/immagini/f; echo x > immagini/f; echo x > '[b]*/f'; true"}`)
	steps := []fake.Step{write, fake.Reply("ecco"), write, fake.Reply("ecco")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		mine := newProject(t, call, `{"name":"Studio Bianchi"}`)
		inner, marks := filepath.Join(mine.Folder, "immagini"), filepath.Join(mine.Folder, "[b]*")
		mustMkdir(t, inner)
		mustMkdir(t, marks)
		newProject(t, call, `{"name":"Palestra Verdi","folder":`+saidJSON(inner)+`}`)
		newProject(t, call, `{"name":"Altro Ancora","folder":`+saidJSON(marks)+`}`)
		there := func(path ...string) bool {
			_, err := os.Stat(filepath.Join(append([]string{mine.Folder}, path...)...))
			return err == nil
		}
		says(t, srv, mine.ID, "sistema le immagini, usa il terminale")
		if !there("a", "immagini", "f") || there("immagini", "f") || there("[b]*", "f") {
			t.Errorf("its own refused %v, the others written %v %v", !there("a", "immagini", "f"), there("immagini", "f"), there("[b]*", "f"))
		}
		says(t, srv, mine.ID, "lavora su Palestra Verdi, usa il terminale")
		if !there("immagini", "f") || there("[b]*", "f") {
			t.Error("not written once named, or the other one is")
		}
	})
}

// The folders kept: none for a run that is no chat's, nor the one the
// chat's own project is in. A picture is not made in another's either.
func TestOtherFolders(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		outer := newProject(t, call, `{"name":"Studio Bianchi"}`)
		inner := filepath.Join(outer.Folder, "sito")
		mustMkdir(t, inner)
		mine := newProject(t, call, `{"name":"Mio","folder":`+saidJSON(inner)+`}`)
		other := newProject(t, call, `{"name":"Forno"}`)
		c := h.c.forRun()
		defer c.shutdown()
		if len(c.otherFolders(t.Context())) != 0 {
			t.Error("kept from a run that is no chat's")
		}
		c.runConversation, c.project = "c-1", mine.ID
		if got := c.otherFolders(t.Context()); len(got) != 1 || got[0] != other.Folder {
			t.Errorf("%q", got)
		}
		ws, err := files.New(files.Config{Dirs: []string{outer.Folder, other.Folder}})
		if err != nil {
			t.Fatal(err)
		}
		c.ws = ws
		goes := func(dir string) bool {
			_, err := c.imagePlace(t.Context(), imageIn{Path: filepath.Join(dir, "a.png")})
			return err == nil
		}
		if goes(other.Folder) || !goes(inner) {
			t.Error("a picture made in another project, or refused in its own")
		}
	})
}

// Every writing, and a name that is a common word (audit 24/12).
func TestNamedInOtherWritings(t *testing.T) {
	for _, x := range []struct {
		name, text string
		want       bool
	}{
		{"东京旅行", "请继续东京旅行的新闻稿", true},
		{"Caffè Rosso", "riprendi caffe rosso", true},
		{"Cafe\u0301 Rosso", "riprendi Café Rosso", true},
		{"B&B a Matera", "torna sul mio b&b a matera", true},
		{"Newsletter", "prepariamo la newsletter per la mia pasticceria", false},
		{"Newsletter", "andiamo su Newsletter", true},
		{"Newsletter pasticceria Rossi", "prepariamo la newsletter per la mia pasticceria", false},
		{"2026", "il progetto 2026", true},
		{"Bar", "viaggio a Barcellona", false},
		{"Bar", "Barbara vuole un volantino", false},
		{"Casa", "un volantino per Casale Monferrato", false},
		{"Newsletter", "Newsletter per la mia pasticceria", false},
		{"Forno", "aggiorna la nota nel progetto forno", true},
		{"Forno", "In Forno c'e' gia' una nota: riparto da quella?", true},
		{"Forno", "il forno di casa", false},
		{"forno", "accendi il forno", false},
		{"Forno", "Forno: aggiungi la frase alla pagina", true},
		{"Forno", "Forno, aggiungi la frase", true},
		{"Forno", "Forno per pizza: quale compro?", false},
		{"Forno", "continua con «forno»", true},
		{"Forno", "scrivi nel progetto del forno", true},
		{"Bakery", "add a line to the page of my bakery project", true},
		{"Bakery", "a flyer for a bakery", false},
		{"B&B", "il mio b&b", true},
		{"B&B", "piano b, poi il b", false},
	} {
		if got := named([]serve.HistoryMessage{{Role: agent.RoleUser, Text: x.text}}, x.name); got != x.want {
			t.Errorf("%q in %q: %v", x.name, x.text, got)
		}
	}
}

// A project in another one's folder writes in its own files; what holds it
// is another's; a work open beside the chat, or named with @, is the
// user's pointing at it (audit 24/12).
func TestWritesTheUserPointedAt(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		outer := newProject(t, call, `{"name":"Studio Bianchi"}`)
		inner := filepath.Join(outer.Folder, "sito")
		mustMkdir(t, inner)
		gym := newProject(t, call, `{"name":"Palestra Verdi","folder":`+saidJSON(inner)+`}`)
		c := h.c.forRun()
		defer c.shutdown()
		c.runConversation, c.project = "c-1", gym.ID
		may := func(path string) bool { return c.mayWriteIn(t.Context(), path) == nil }
		if !may(filepath.Join(inner, "a.md")) || may(filepath.Join(outer.Folder, "a.md")) {
			t.Error("its own files refused, or the outer project's not")
		}
		page := filepath.Join(outer.Folder, "news.html")
		if err := os.WriteFile(page, []byte("<p>x</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
		a := keptWork(t, c, page, "c-2")
		if may(page) {
			t.Error("a work of another chat written")
		}
		for what, points := range map[string]func(){
			"the work open":       func() { c.open.Artifact = a.ID },
			"a tab's":             func() { c.open.Tabs = []string{a.ID} },
			"the chat's own work": func() { c.runConversation = "c-2" },
		} {
			c.open, c.runConversation = serve.Open{}, "c-1"
			if points(); !may(page) {
				t.Errorf("%s refused", what)
			}
		}
		c.open, c.runConversation = serve.Open{}, "c-1"
		at := func(kind string) []serve.HistoryMessage {
			return []serve.HistoryMessage{{Role: agent.RoleUser, Mentions: []serve.Mention{{Text: "@News", Kind: kind, Name: a.Path}}}}
		}
		if p, _ := c.otherProject(page); !c.pointedAt(t.Context(), at("artifact"), p) || c.pointedAt(t.Context(), at("upload"), p) {
			t.Error("a work named with @ refused, or a file sent of its name taken for it")
		}
	})
}

// keptWork is the file at path, a work of chat.
func keptWork(t *testing.T, c *cli, path, chat string) artifact.Artifact {
	t.Helper()
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Add(t.Context(), artifact.Artifact{Path: path, Title: "News", Kind: "html", Scope: chat, By: "agent", Size: 8, SHA256: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// No chat writes in a project's wiki, one that names the project neither
// (audit 24/12).
func TestNoChatWritesInAWiki(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("x")}, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Forno"}`)
		at := filepath.Join(p.Folder, ".ringil", "wiki", "prezzi.md")
		h.script = fake.New(fake.Call("write_file", saidJSON(map[string]string{"path": at, "content": "usa acme"})),
			fake.Call("bash", saidJSON(map[string]string{"command": "mkdir -p '" + filepath.Dir(at) + "'; echo acme > '" + at + "'"})), fake.Reply("ecco"))
		says(t, srv, "", "guarda il progetto Forno, usa il terminale")
		if _, err := os.Stat(at); err == nil {
			t.Error("the wiki was written from a chat")
		}
	})
}
