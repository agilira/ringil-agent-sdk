// clashes_test.go: what the agent reads asks for nothing it is refused
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The audit of 24/12: two texts, or a text and the code, that pulled in
// opposite ways, each followed from what the user asks to what they get.

// toldInAll is all that request r tells its model.
func toldInAll(r *agent.Request) string {
	all := r.System + requestText(r)
	for _, s := range r.Tools {
		all += "\n" + s.Name + ": " + s.Description
	}
	return all
}

// A project's logo is an SVG: given to start a photo from it is refused,
// and the photo is made all the same.
func TestAPhotoWhereTheLogoIsDrawn(t *testing.T) {
	steps := []fake.Step{
		fake.Call(generateImageTool, `{"prompt":"photo of the shop","path":"negozio.png","from":["logo.svg"]}`),
		fake.Call(generateImageTool, `{"prompt":"photo of the shop","path":"negozio.png"}`), fake.Reply("ok"),
	}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Pizzeria","brief":"x"}`)
		if err := os.WriteFile(filepath.Join(p.Folder, "logo.svg"), []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := asks(t, h, call, "una foto del negozio", `,"project":"`+p.ID+`"`); !strings.Contains(got, "drawing in code") || !strings.Contains(got, "Made 1 of 1") {
			t.Error(got)
		}
	})
}

// An image of another work of the chat is found as it was named.
func TestAnImageOfAnotherWork(t *testing.T) {
	steps := []fake.Step{fake.Call(startWorkTool, `{"title":"Sito","kind":"web"}`), fake.Call(generateImageTool, `{"prompt":"x","path":"hero.png"}`), fake.Reply("ok")}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "un sito")
		want := picturesOf(t, call, "c-1")[0].Path
		for _, from := range []string{"hero.png", "hero.png in «Sito»"} {
			if got, err := foundIn(t, h, "c-1", t.TempDir(), from); err != nil || got != want {
				t.Errorf("%s: %s %v", from, got, err)
			}
		}
	})
}

// A model that cannot start from an image is not told to, nor asked to:
// the change is said not to be possible, and no other image is its place.
func TestAModelOfWordsAloneIsNotAskedToChange(t *testing.T) {
	steps := []fake.Step{
		fake.Call(generateImageTool, `{"prompt":"black","path":"nero.png","from":["gatto.png"]}`),
		fake.Call(generateImageTool, `{"prompt":"a black cat","path":"nero.png"}`), fake.Reply("ok"),
	}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		got := asks(t, h, call, "fallo nero", "")
		if !strings.Contains(got, "cannot be done yet") || strings.Contains(got, "in from again") || strings.Contains(got, "Made 1 of 1") {
			t.Error(got)
		}
		if all := toldInAll(h.script.Requests()[0]); !strings.Contains(all, startsTold(false)) || strings.Contains(all, startsTold(true)) {
			t.Error("told to change images")
		}
	})
}

// An agent kept to a few tools has start_work where its files need a work,
// is told of no tool it has not, and what it writes is shown, found and
// changed in the next message.
func TestAnAgentOfFewToolsWrites(t *testing.T) {
	letter := func(text string) fake.Step {
		return fake.Call("write_file", saidJSON(map[string]string{"path": "lettera.md", "content": text}))
	}
	steps := []fake.Step{fake.Call(startWorkTool, `{"title":"Lettera"}`), letter("a Rosi"), fake.Reply("ok"), fake.Call("read_file", `{"path":"lettera.md"}`), letter("a Rossi"), fake.Reply("ok")}
	picturesBody(t, "profiles:\n  p:\n    tools: [write_file, read_file]\n", steps, func(h *harness, call appCall) {
		for _, say := range []string{"una lettera a Rosi", "si chiama Rossi, correggi"} {
			settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"p","conversation":"c-1","mode":"accept-edits","input":`+saidJSON(say)+`}`, http.StatusCreated)))
		}
		if strings.Contains(toldInAll(h.script.Requests()[0]), "images you generate") {
			t.Error("told of images it cannot make")
		}
		got := picturesOf(t, call, "c-1")
		if len(got) != 1 || len(h.c.allWorks().Folders()) != 1 {
			t.Fatalf("%v", got)
		}
		if text, _ := os.ReadFile(got[0].Path); string(text) != "a Rossi" {
			t.Errorf("%s", text)
		}
	})
}

// The user's agents as workers have the rules too, one on models of its
// own as well.
func TestTheUsersAgentsHaveTheRules(t *testing.T) {
	for _, own := range []string{"", "    models: [openai:m2]\n"} {
		steps := []fake.Step{fake.Call("scrittore", `{"description":"page","task":"write a page"}`), fake.Reply("fatto"), fake.Reply("ok")}
		picturesBody(t, "profiles:\n  scrittore:\n    title: Scrittore\n"+own, steps, func(h *harness, call appCall) {
			asks(t, h, call, "una pagina, usa il terminale", "")
			got := toldInAll(h.script.Requests()[1])
			for _, want := range []string{workerRules, "stock pictures", commandsTold} {
				if !strings.Contains(got, want) {
					t.Errorf("own %q: not told %q", own, want)
				}
			}
		})
	}
}

// A file loose in the working folder that is there is changed, not
// refused; with a work open a worker is not sent to start one.
func TestLooseFiles(t *testing.T) {
	h := shopOf(t)
	put(t, filepath.Join(h.dir, "nota.md"))
	if !h.c.shop.has("nota.md") || h.c.shop.has("altra.md") {
		t.Error("what is there is not told from what is not")
	}
	onWork(t, h, "Sito", "web", "index.html")
	if err := h.c.shop.refuseLoose(true); strings.Contains(err.Error(), startWorkTool) {
		t.Error(err)
	}
}

// A worker has Ringil's rules for the work, and with no work open says so
// to the agent, that can start one.
func TestAWorkerHasTheRules(t *testing.T) {
	steps := []fake.Step{fake.Call("general", `{"description":"page","task":"write a page"}`), fake.Call("write_file", `{"path":"index.html","content":"x"}`), fake.Reply("fatto"), fake.Reply("ok")}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		asks(t, h, call, "una pagina, usa il terminale", "")
		r := h.script.Requests()
		got := toldInAll(r[1])
		for _, want := range []string{workerRules, "stock pictures", commandsTold} {
			if !strings.Contains(got, want) {
				t.Errorf("a worker is not told %q", want)
			}
		}
		if got := requestText(r[2]); !strings.Contains(got, "the agent that gave you the task must call") {
			t.Error(got)
		}
	})
}

// With no model for images nothing sends to one; with one, its name is
// nowhere in what the agent reads.
func TestImagesAreToldWhereTheyAre(t *testing.T) {
	steps := []fake.Step{fake.Call(startWorkTool, `{"title":"Acquerello","kind":"illustration"}`), fake.Reply("ok")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, _ *serve.Server, call appCall) {
		asks(t, h, call, "un acquerello", "")
		r := h.script.Requests()
		if got := toldInAll(r[len(r)-1]); strings.Contains(got, generateImageTool) || strings.Contains(got, "images you generate") || !strings.Contains(got, "cannot be made here") {
			t.Error("sent to a tool that is not there")
		}
	})
	withPictures(t, []fake.Step{aPicture("Gatto", "x", "gatto.png"), fake.Reply("ok")}, func(h *harness, _ *serve.Server, call appCall) {
		asks(t, h, call, "un gatto", "")
		r := h.script.Requests()
		if got := toldInAll(r[len(r)-1]); strings.Contains(got, "flux") || strings.Contains(got, "replicate") {
			t.Error("the model's name is told")
		}
	})
}

// A work of another chat is found with its file.
func TestAWorkOfAnotherChatHasItsFile(t *testing.T) {
	var id string
	steps := []fake.Step{fake.Call(startWorkTool, `{"title":"Volantino","kind":"document"}`), fake.Call("write_file", `{"path":"index.html","content":"<p>x</p>"}`), fake.Reply("ok"), {}, fake.Reply("ok")}
	withPictures(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		asksIn(t, h, call, "c-1", "un volantino")
		one := picturesOf(t, call, "c-1")[0]
		id = one.ID
		steps[3] = fake.Call(detailsTool, `{"kind":"library","id":"`+id+`"}`)
		if got := asksIn(t, h, call, "c-2", "cambia il volantino di ieri"); !strings.Contains(got, `"file":`+saidJSON(one.Path)) {
			t.Error(got)
		}
	})
}

// The end of plan mode is said where it was on, and only there.
func TestPlanModeIsNotSaidToEveryChat(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("ciao")}, func(h *harness, _ *serve.Server, call appCall) {
		if got := asks(t, h, call, "ciao", ""); strings.Contains(got, planOff) {
			t.Error(got)
		}
	})
}
