// projecttwin_test.go: a project asked for that is there already
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// One of the same thing is there: the user says whether to go there or to
// make a new one; speaking of something else, nothing is made.
func TestCreateProjectThereAlready(t *testing.T) {
	const ask = "Il lancio del panettone c'e' gia': ci andiamo o ne faccio uno nuovo?"
	twin := fake.Reply(`{"ask":"` + ask + `"}`)
	said := func(choice string) fake.Step { return fake.Reply(`{"choice":"` + choice + `"}`) }
	for choice, c := range map[string]struct {
		rest     []fake.Step
		projects int
		chats    int // in the one there was
		out      string
	}{
		"go":   {[]fake.Step{said("go"), fake.Reply("Eccoci")}, 1, 1, "Eccoci"},
		"new":  {[]fake.Step{said("new"), sheetWith(t, `{}`), noQuestion, proposals}, 2, 0, "Da quale partiamo?"},
		"else": {[]fake.Step{said("else"), fake.Reply("Fa bello")}, 1, 0, "Fa bello"},
	} {
		t.Run(choice, func(t *testing.T) {
			steps := append([]fake.Step{callsIt, subject, sheetWith(t, `{}`), fake.Reply(`{"number":1}`), twin}, c.rest...)
			appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
				p := newProject(t, call, `{"name":"Lancio Panettone"}`)
				newProject(t, call, `{"workspace":true,"folder":`+saidJSON(t.TempDir())+`}`)
				if out := says(t, srv, "", saidItAll); out != ask || len(theProjects(t, call)) != 1 {
					t.Fatalf("not asked: %s", out)
				}
				if out := says(t, srv, "", "dimmi tu"); !strings.Contains(out, c.out) {
					t.Errorf("%s", out)
				}
				if n := len(theProjects(t, call)); n != c.projects {
					t.Errorf("%d projects", n)
				}
				if n := strings.Count(must(t, call, "GET", "/v1/conversations?project="+p.ID, "", http.StatusOK), `"id":"c-1"`); n != c.chats {
					t.Errorf("%d chats there", n)
				}
			})
		})
	}
}

// Only a project like it is looked at, and one of another thing is no
// reason to ask.
func TestCreateProjectOnlyAlike(t *testing.T) {
	steps := []fake.Step{callsIt, subject, sheetWith(t, `{}`), noTwin, questions}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		newProject(t, call, `{"name":"Panettone per la scuola","brief":"il laboratorio"}`)
		newProject(t, call, `{"name":"Palestra"}`)
		if out := says(t, srv, "", saidItAll); !strings.HasPrefix(out, "Il progetto Panettone") || len(theProjects(t, call)) != 3 {
			t.Errorf("not made: %s", out)
		}
		if asked := requestText(h.script.Requests()[3]); !strings.Contains(asked, "il laboratorio") || strings.Contains(asked, "Palestra") {
			t.Errorf("looked at: %s", asked)
		}
	})
}

// The names that say the same need no model.
func TestSameName(t *testing.T) {
	for names, want := range map[[2]string]bool{
		{"Corso di ceramica", "Progetto corso di ceramica"}: true,
		{"B&B a Matera", "Il b&b a Matera"}:                 true,
		{"Panettone", "panettone"}:                          true,
		{"Matera", "Viaggio a Matera"}:                      false,
		{"Corso di ceramica", "Corso di yoga"}:              false,
		{"Io", "Tu"}:                                        false,
		{"B&B", "b & b"}:                                    true,
		{"SPA", "Spa"}:                                      true,
		{"Bar", "Bar Mario"}:                                false,
		{"東京", "東京"}:                                        true,
		{"עסק", "עסק"}:                                      true,
		{"!!!", "???"}:                                      false,
	} {
		if sameName(names[0], names[1]) != want || sameName(names[1], names[0]) != want {
			t.Errorf("%q: not %v", names, want)
		}
	}
}

// A name of three letters is found again; one archived is no reason to
// ask; the work asked for goes with the user where they go; one deleted
// while they are asked is made new.
func TestCreateProjectThereAlreadyShort(t *testing.T) {
	bar := sheetWith(t, `{"project_name":"Bar","other_work_asked_for_now":"prepara il listino"}`)
	ask, goes := fake.Reply(`{"ask":"Ci andiamo?"}`), fake.Reply(`{"choice":"go"}`)
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, bar, ask, goes, fake.Reply("Eccoci")}, func(h *harness, srv *serve.Server, call appCall) {
		newProject(t, call, `{"name":"BAR"}`)
		if out := says(t, srv, "", "un progetto per il bar"); out != "Ci andiamo?" {
			t.Fatal(out)
		}
		says(t, srv, "", "si")
		reqs := h.script.Requests()
		wantIn(t, requestText(reqs[len(reqs)-1]), "prepara il listino")
	})
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, bar, ask, goes, bar, fake.Reply("Fatto")}, func(_ *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Bar"}`)
		says(t, srv, "", "un progetto per il bar")
		must(t, call, "DELETE", "/v1/projects/"+p.ID, "", http.StatusNoContent)
		if out := says(t, srv, "", "si"); out != "Fatto" || len(theProjects(t, call)) != 1 {
			t.Errorf("not made new: %s", out)
		}
	})
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions}, func(_ *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Panettone"}`)
		must(t, call, "PATCH", "/v1/projects/"+p.ID, `{"archived":true}`, http.StatusOK)
		if out := says(t, srv, "", saidItAll); !strings.HasPrefix(out, "Il progetto Panettone") {
			t.Errorf("asked about one archived: %s", out)
		}
	})
}
