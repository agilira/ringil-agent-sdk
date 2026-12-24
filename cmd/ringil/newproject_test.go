// newproject_test.go: "let's make a project", in the chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The forms as a model fills them in.
var (
	callsIt    = fake.Call(createProjectTool, `{}`)
	unsaid     = fake.Reply(`{"about":"","welcome":"Che bello! Di cosa si tratta?"}`)
	subject    = fake.Reply(`{"about":"il lancio del panettone","welcome":"x"}`)
	questions  = fake.Reply(`{"opening":"Il progetto Panettone e' nato!","question_on_what_they_have_in_mind":"Cosa hai in mente?","question_on_their_goal":"Dove vuoi arrivare?"}`)
	noTwin     = fake.Reply(`{"number":0}`)
	noQuestion = fake.Reply(`{"opening":"Fatto","question_on_what_they_have_in_mind":" ","question_on_their_goal":""}`)
	answers    = fake.Reply(`{"user_answered":true,"project_description":"Lancio, tono caldo, clienti del quartiere","files_the_user_said_they_have":[]}`)
	proposals  = fake.Reply(`{"opening":"Grazie!","missing":"","proposals":[{"what":"Scrivere un post","why":"Per farlo sapere."},{"what":"Preparare un volantino","why":"Per la vetrina."}],"ask":"Da quale partiamo?"}`)
	saidItAll  = "creiamo un progetto per il lancio del panettone"
	madeByHand = `{"name":"A","brief":"b","chat":"c"}`
)

// sheetWith is a sheet filled in, with changes to its fields.
func sheetWith(t *testing.T, changes string) fake.Step {
	t.Helper()
	sheet := map[string]any{"user_still_wants_the_project": true, "user_said_what_it_is_about": true, "project_name": "Panettone", "project_description": "Lancio", "chat_title": "Idee per il lancio", "project_icon": "gift", "project_color": "red", "folder_the_user_named": "", "files_the_user_said_they_have": []string{}, "other_work_asked_for_now": ""}
	if err := json.Unmarshal([]byte(changes), &sheet); err != nil {
		t.Fatal(err)
	}
	return fake.Reply(saidJSON(sheet))
}

// theProjects are the projects there are, no workspaces.
func theProjects(t *testing.T, call appCall) []ProjectOut {
	t.Helper()
	var list []ProjectOut
	if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects", "", http.StatusOK)), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// says sends what to chat c-1 and returns the answer; nothing may be asked
// of the user on the way.
func says(t *testing.T, srv *serve.Server, project, what string) string {
	t.Helper()
	sn, err := srv.StartFrom(serve.Request{Profile: "default", Conversation: "c-1", Project: project, Input: agent.UserText(what)})
	if err != nil {
		t.Fatal(err)
	}
	if sn, err = srv.Wait(t.Context(), sn.ID); err != nil || sn.State != serve.Completed {
		t.Fatalf("%v %+v", err, sn)
	}
	return sn.Text
}

// "Let's make a project": what about? Once said, the project is made, the
// chat goes in it with a title of its own and asks what it needs; the
// answers fill it in, and what to begin with is proposed. Then the chat is
// the model's again.
func TestCreateProject(t *testing.T) {
	steps := []fake.Step{callsIt, unsaid, sheetWith(t, `{}`), questions, answers, proposals, fake.Reply("Comincio")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		if out := says(t, srv, "", "creiamo un progetto"); out != "Che bello! Di cosa si tratta?" || len(theProjects(t, call)) != 0 {
			t.Fatalf("asked: %s", out)
		}
		if out := says(t, srv, "", "il lancio del panettone"); out != "Il progetto Panettone e' nato!\n\n1. Cosa hai in mente?\n2. Dove vuoi arrivare?" {
			t.Errorf("made: %s", out)
		}
		id := wantProject(t, call, "Panettone|Lancio|gift|red")
		if out := says(t, srv, id, "si, quelli del quartiere"); !strings.Contains(out, "1. **Scrivere un post**") || !strings.HasSuffix(out, "Da quale partiamo?") {
			t.Errorf("proposed: %s", out)
		}
		wantProject(t, call, "Panettone|Lancio, tono caldo, clienti del quartiere|gift|red")
		if out := must(t, call, "GET", "/v1/conversations?project="+id, "", http.StatusOK); !strings.Contains(out, `"title":"Idee per il lancio"`) {
			t.Errorf("the chat: %s", out)
		}
		if out := says(t, srv, id, "la prima"); out != "Comincio" {
			t.Errorf("not over: %s", out)
		}
		wantRails(t, h)
	})
}

// wantProject is the one project's ID, its name, brief, icon and colour
// being want.
func wantProject(t *testing.T, call appCall, want string) string {
	t.Helper()
	list := theProjects(t, call)
	if len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	if p := list[0]; strings.Join([]string{p.Name, p.Brief, p.Icon, p.Color}, "|") != want {
		t.Errorf("%+v", p)
	}
	return list[0].ID
}

// wantRails: the model is offered create_project alone, never a worker, and
// its forms are filled in from the chat, with no tool at hand.
func wantRails(t *testing.T, h *harness) {
	t.Helper()
	reqs := h.script.Requests()
	for _, r := range []*agent.Request{reqs[0], reqs[6]} {
		if !hasTool(r, createProjectTool) || hasTool(r, startProject) {
			t.Error("not offered, or its inner step is")
		}
	}
	for _, r := range reqs[1:6] {
		if r.Format == nil || !strings.Contains(requestText(r), "User: creiamo un progetto") {
			t.Errorf("not a form of this chat: %s", requestText(r))
		}
	}
}

func TestCreateProjectIsTheChatsOwn(t *testing.T) {
	if !personal[startProject] || !personal[createProjectTool] {
		t.Error("a worker is given it")
	}
}

// requestText is all a request says.
func requestText(r *agent.Request) string {
	var b strings.Builder
	for _, m := range r.Messages {
		b.WriteString(m.Text() + "\n")
		if m.Result != nil {
			b.WriteString(m.Result.Content + "\n")
		}
	}
	return b.String()
}

// All said at once: nothing is asked. With a work to make too, the model
// makes it there.
func TestCreateProjectSaidAtOnce(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{}`), noQuestion, proposals}, func(_ *harness, srv *serve.Server, call appCall) {
		if out := says(t, srv, "", saidItAll); !strings.HasSuffix(out, "Da quale partiamo?") {
			t.Error(out)
		}
		wantProject(t, call, "Panettone|Lancio|gift|red")
	})
	steps := []fake.Step{callsIt, subject, sheetWith(t, `{"other_work_asked_for_now":"scrivi una nota"}`), fake.Call("write_file", `{"path":"nota.md","content":"x"}`), fake.Reply("Scritta")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(_ *harness, _ *serve.Server, call appCall) {
		sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"`+saidItAll+`, e scrivi una nota","conversation":"c-1","mode":"accept-edits"}`, 201)))
		if sn.State != serve.Completed || sn.Text != "Scritta" {
			t.Fatalf("%+v", sn)
		}
		if _, err := os.Stat(filepath.Join(theProjects(t, call)[0].Folder, "nota.md")); err != nil {
			t.Error("the work asked for is not done there")
		}
	})
}

// Asked, the user speaks of something else: the model answers them, and
// the workflow is over, before the project is made or after.
func TestCreateProjectLeft(t *testing.T) {
	steps := []fake.Step{callsIt, unsaid, sheetWith(t, `{"user_still_wants_the_project":false}`), fake.Reply("Sono le tre"), fake.Reply("Prego")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", "creiamo un progetto")
		if out := says(t, srv, "", "lascia stare, che ore sono?"); out != "Sono le tre" {
			t.Error(out)
		}
		if out := says(t, srv, "", "grazie"); out != "Prego" || len(theProjects(t, call)) != 0 {
			t.Errorf("not over: %s", out)
		}
	})
	steps = []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions, fake.Reply(`{"user_answered":false,"project_description":"","files_the_user_said_they_have":[]}`), fake.Reply("Sono le tre")}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		id := wantProject(t, call, "Panettone|Lancio|gift|red")
		if out := says(t, srv, id, "che ore sono?"); out != "Sono le tre" {
			t.Error(out)
		}
		wantProject(t, call, "Panettone|Lancio|gift|red")
	})
}

// What the user wrote in the project meanwhile stays; one deleted
// meanwhile leaves the chat to the model.
func TestCreateProjectChangedMeanwhile(t *testing.T) {
	steps := []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions, answers, proposals}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		id := wantProject(t, call, "Panettone|Lancio|gift|red")
		must(t, call, "PATCH", "/v1/projects/"+id, `{"brief":"MIA"}`, http.StatusOK)
		says(t, srv, id, "si")
		wantProject(t, call, "Panettone|MIA|gift|red")
	})
}

// A form filled in badly is asked again, then the model goes on; what
// cannot be is told by the model, and nothing is made. start_project alone
// does nothing.
func TestCreateProjectNotMade(t *testing.T) {
	for name, c := range map[string]struct {
		steps []fake.Step
		want  string
	}{
		"a key":     {[]fake.Step{callsIt, fake.Reply("no"), subject, sheetWith(t, `{"project_description":"[hidden-key:openai:abc234]"}`), noTwin}, "stands for a key"},
		"taken":     {[]fake.Step{callsIt, subject, sheetWith(t, `{"folder_the_user_named":"lancio del panettone"}`), noTwin}, "already"},
		"by itself": {[]fake.Step{fake.Call(startProject, madeByHand)}, "call create_project"},
		"no form":   {[]fake.Step{callsIt, fake.Reply("no"), fake.Reply("no")}, "nothing is made"},
	} {
		t.Run(name, func(t *testing.T) {
			appAPI(t, "models: [openai:m]\n", append(c.steps, fake.Reply("Non si puo")), func(h *harness, srv *serve.Server, call appCall) {
				newProject(t, call, `{"name":"Lancio del panettone"}`)
				if out := says(t, srv, "", saidItAll); out != "Non si puo" {
					t.Error(out)
				}
				if told := requestText(h.script.Requests()[len(c.steps)]) + h.script.Requests()[len(c.steps)].System; !strings.Contains(told, c.want) {
					t.Errorf("not told why: %s", told[max(0, len(told)-500):])
				}
				if n := len(theProjects(t, call)); n != 1 {
					t.Errorf("%d projects", n)
				}
			})
		})
	}
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{callsIt, fake.Reply("nel piano")}, func(_ *harness, _ *serve.Server, call appCall) {
		sn := settled(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"creiamo un progetto","conversation":"c-1","mode":"plan"}`, 201)))
		if sn.Text != "nel piano" {
			t.Errorf("plan mode: %+v", sn)
		}
	})
}

// A chat of another project stays there, its works with it.
func TestCreateProjectFromAnother(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{}`), fake.Reply("Ci andiamo?")}, func(h *harness, srv *serve.Server, call appCall) {
		p := newProject(t, call, `{"name":"Forno"}`)
		if out := says(t, srv, p.ID, saidItAll); out != "Ci andiamo?" || len(theProjects(t, call)) != 2 {
			t.Errorf("not made: %s", out)
		}
		if out := must(t, call, "GET", "/v1/conversations?project="+p.ID, "", http.StatusOK); !strings.Contains(out, `"id":"c-1"`) {
			t.Errorf("the chat left its project: %s", out)
		}
		if told := requestText(h.script.Requests()[3]); !strings.Contains(told, "ask whether to go there") {
			t.Errorf("%s", told)
		}
	})
}

// The context: found by the code, chosen by the model among those found.
func TestCreateProjectFindsItsContext(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		script := fake.New(fake.Reply(`{"numbers":[1,99]}`))
		f := &forms{ctx: t.Context(), p: script}
		var in projectToMake
		var st projectSteps
		err := railed{script, c, script}.context(f, "", []projectThing{{"picture", "le foto della vetrine"}, {"picture", "unicorno"}}, &in, &st)
		if err != nil || strings.Join(st.Lacking, ",") != `picture "unicorno"` || len(in.Media)+len(in.Library) != 1 {
			t.Fatalf("%+v %v %+v", st, err, in)
		}
		p, err := c.postProject(t.Context(), in, "")
		if err == nil {
			t.Fatalf("no name: %+v", p)
		}
		in.Name, in.Brief = "N", "b"
		if p, err = c.postProject(t.Context(), in, ""); err != nil {
			t.Fatal(err)
		}
		if told := c.fillNew(t.Context(), p.ID, projectToMake{Media: []string{ids["media"]}}); told != " Things in its context: 1." {
			t.Error(told)
		}
		if told := c.fillNew(t.Context(), p.ID, projectToMake{Media: []string{"none"}}); !strings.Contains(told, "Not put there: 1") {
			t.Errorf("a context not taken is not told: %q", told)
		}
	})
}

// Several pictures of one name are asked about; a title of one, and works,
// go in.
func TestCreateProjectPicturesAlike(t *testing.T) {
	var in projectToMake
	all := []candidate{{"media", "a", "cornetto.png"}, {"media", "b", "cornetto.png"}, {"library", "c", "cornetto.png"}, {"media", "d", "altro"}, {"media", "d", "altro"}}
	alike := putChosen(all, []int{1, 2, 3, 4, 9}, &in)
	if strings.Join(alike, ",") != "cornetto.png" || strings.Join(in.Media, ",") != "d" || strings.Join(in.Library, ",") != "c" {
		t.Errorf("%v %+v", alike, in)
	}
}

// They are shown in the chat's grid, the user says which by number, and
// that one goes in; then what to begin with is proposed.
func TestCreateProjectAsksWhichPicture(t *testing.T) {
	withThings(t, func(c *cli, ids map[string]string) {
		data := t.TempDir()
		c.runConversation, c.dataDir = "c-which", func() (string, error) { return data, nil }
		script := fake.New(fake.Reply(`{"ask":"Quali di queste?"}`), fake.Reply(`{"answered":true,"numbers":[2]}`), fake.Reply(`{"ask":"E di queste?"}`), fake.Reply(`{"answered":true,"numbers":[]}`), proposals)
		r := railed{script, c, script}
		p, err := c.postProject(t.Context(), projectToMake{Name: "N", Brief: "b"}, "")
		if err != nil {
			t.Fatal(err)
		}
		st := projectSteps{ID: p.ID, Name: "N", Alike: []string{"cornetto.png", "crostata.png"}}
		resp, err := r.show(&forms{ctx: t.Context(), p: script}, st)
		if err != nil || !strings.Contains(saidJSON(resp.Message.Calls), `"show":true`) {
			t.Fatalf("not shown: %+v %v", resp, err)
		}
		grid := seenSaid + "\n" + `[{"id":"none","number":1},{"id":"` + ids["media"] + `","number":2}]`
		req := &agent.Request{Messages: []agent.Message{agent.ToolMessage(agent.ToolResult{Content: grid})}}
		for _, want := range []string{"Quali di queste?", "", "E di queste?", "Da quale partiamo?"} {
			if resp, err = r.step(&forms{ctx: t.Context(), p: script}, req); err != nil || !strings.Contains(resp.Message.Text(), want) {
				t.Fatalf("%q: %+v %v", want, resp, err)
			}
		}
		d, err := c.contextOfThing(t.Context(), things["project"], p.ID)
		if err != nil || len(d.Context) != 1 {
			t.Errorf("%+v %v", d, err)
		}
	})
}

// What was looked for in vain is said, and only then.
func TestCreateProjectSaysWhatIsMissing(t *testing.T) {
	p := projectProposals{Opening: "Grazie", Missing: "Non trovo i cornetti", Ask: "Quale?"}
	if !strings.Contains(p.text(true), "Non trovo i cornetti") || strings.Contains(p.text(false), "cornetti") {
		t.Error(p.text(true), p.text(false))
	}
}

// A folder nobody named is left out.
func TestCreateProjectFolderMadeUp(t *testing.T) {
	chat := []serve.HistoryMessage{{Role: agent.RoleAssistant, Text: "Documenti/altro"}, {Role: agent.RoleUser, Text: "un progetto nella cartella Desktop/Forno"}}
	for folder, want := range map[string]string{"desktop/forno": "desktop/forno", "B&B Matera": "", "Documenti/altro": "", " ": ""} {
		if got := folderSaid(chat, folder); got != want {
			t.Errorf("%q: %q", folder, got)
		}
	}
}

// A title the user gave the chat stays.
func TestCreateProjectKeepsTheUsersTitle(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, unsaid, sheetWith(t, `{}`), noQuestion, proposals}, func(_ *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", "creiamo un progetto")
		must(t, call, "PATCH", "/v1/conversations/c-1", `{"title":"La mia chat"}`, http.StatusNoContent)
		says(t, srv, "", "il panettone")
		if out := must(t, call, "GET", "/v1/conversations?limit=5", "", http.StatusOK); !strings.Contains(out, `"title":"La mia chat"`) {
			t.Error(out)
		}
	})
}

// "The photos of the croissants" finds the one called croissant, whatever
// the ending, and for a context it is for the agent alone: no numbers, so
// the chat shows none, and no question on which.
func TestFindingForAContext(t *testing.T) {
	all := []map[string]any{{"id": "a", "title": "cornetto.png"}, {"id": "b", "title": "Cornetti al bar"}, {"id": "c", "title": "Panettone"}}
	find := func(in detailsIn) string {
		return things["media"].sayFound(all, in, nil, func(map[string]any) {})
	}
	out := find(detailsIn{Find: "cornetti", Quiet: true, Show: true})
	if !strings.Contains(out, `"id":"a"`) || !strings.Contains(out, `"id":"b"`) || strings.Contains(out, `"id":"c"`) || strings.Contains(out, "number") {
		t.Error(out)
	}
	if out := find(detailsIn{Find: "cornetti"}); !strings.Contains(out, "which one?") {
		t.Error(out)
	}
	for said, want := range map[string]string{"Foto cornetti": "foto cornett", "*": "", "cakes": "cake", "tè": "tè"} {
		if got := strings.Join(detailsIn{Find: said}.words(), " "); got != want {
			t.Errorf("%s: %q", said, got)
		}
	}
}

// Stopped, or failed, between two steps: the user's next words are the
// model's to answer, and nothing is made of a project given up. A chat
// deleted leaves no steps (audit 24/12).
func TestCreateProjectBrokenOff(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", []fake.Step{fake.Reply("Sono le tre"), callsIt, unsaid}, func(h *harness, srv *serve.Server, call appCall) {
		c := h.c.forRun()
		defer c.shutdown()
		c.runConversation = "c-1"
		for _, st := range []string{stepSubject, stepShown, stepMade} {
			if !brokenOff(st, &agent.Request{Messages: []agent.Message{agent.UserText("che ore sono?")}}) {
				t.Errorf("%s goes on", st)
			}
		}
		if err := c.setStep(projectSteps{Step: stepSubject}); err != nil {
			t.Fatal(err)
		}
		if out := says(t, srv, "", "lascia stare, che ore sono?"); out != "Sono le tre" || c.projectStep().Step != "" || len(theProjects(t, call)) != 0 {
			t.Errorf("%q %+v", out, c.projectStep())
		}
		says(t, srv, "", "creiamo un progetto")
		if c.projectStep().Step != stepNaming {
			t.Fatalf("%+v", c.projectStep())
		}
		must(t, call, "DELETE", "/v1/conversations/c-1", "", http.StatusNoContent)
		if c.projectStep().Step != "" {
			t.Error("the steps outlive the chat")
		}
	})
}

// wantIn: said has every one of words.
func wantIn(t *testing.T, said string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(said, w) {
			t.Errorf("%q is not told: %s", w, said[max(0, len(said)-600):])
		}
	}
}

// modelsLast is the last request but the forms': its words, then what it
// was told beside them.
func modelsLast(h *harness) string {
	reqs := h.script.Requests()
	r := reqs[len(reqs)-1]
	return requestText(r) + r.System
}

// A form the model cannot fill in loses nothing: what the user answered is
// in the description as they wrote it, and the model is told; so is a key
// in it, which is not kept. What the forms used is counted.
func TestCreateProjectAnswersAreNotLost(t *testing.T) {
	no := fake.Reply("no")
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions, no, no, fake.Reply("Segnato"), fake.Reply("Prego")}, func(h *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		id := wantProject(t, call, "Panettone|Lancio|gift|red")
		says(t, srv, id, "clienti del quartiere, entro Pasqua")
		wantProject(t, call, "Panettone|Lancio\nclienti del quartiere, entro Pasqua|gift|red")
		if told := modelsLast(h); !strings.Contains(told, "was added to its description") {
			t.Errorf("not told: %s", told[max(0, len(told)-600):])
		}
		if out := says(t, srv, id, "grazie"); out != "Prego" {
			t.Error("not over")
		}
	})
	key := fake.Reply(`{"user_answered":true,"project_description":"[hidden-key:openai:abc234]","files_the_user_said_they_have":[]}`)
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions, key, proposals}, func(h *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		says(t, srv, wantProject(t, call, "Panettone|Lancio|gift|red"), "ecco")
		if told := modelsLast(h); !strings.Contains(told, "there is a key in them") {
			t.Error("a description not kept is not told")
		}
	})
}

// What fails after the description is written leaves it the app's: the
// user's next words change it. Those they wrote by hand stay.
func TestCreateProjectGoesOnAfterAFailure(t *testing.T) {
	tourists := fake.Reply(`{"user_answered":true,"project_description":"Per i turisti","files_the_user_said_they_have":[]}`)
	steps := []fake.Step{callsIt, subject, sheetWith(t, `{}`), questions, answers, fake.Fail(errors.New("no network")), tourists, proposals}
	appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		id := wantProject(t, call, "Panettone|Lancio|gift|red")
		sn, err := srv.StartFrom(serve.Request{Profile: "default", Conversation: "c-1", Project: id, Input: agent.UserText("quelli del quartiere")})
		if err != nil {
			t.Fatal(err)
		}
		if sn, _ = srv.Wait(t.Context(), sn.ID); sn.State == serve.Completed {
			t.Fatalf("it did not fail: %+v", sn)
		}
		wantProject(t, call, "Panettone|Lancio, tono caldo, clienti del quartiere|gift|red")
		says(t, srv, id, "anzi, e' per i turisti")
		wantProject(t, call, "Panettone|Per i turisti|gift|red")
	})
}

// Asked, the user has not said what it is about ("regenerate"): they are
// asked once more, then the model helps; nothing is made of nothing.
func TestCreateProjectOfNothing(t *testing.T) {
	unsaidYet := sheetWith(t, `{"user_said_what_it_is_about":false}`)
	steps := []fake.Step{callsIt, unsaid, unsaidYet, unsaid, unsaidYet, fake.Reply("Partiamo da te")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		for _, want := range []string{"Di cosa si tratta?", "Di cosa si tratta?", "Partiamo da te"} {
			if out := says(t, srv, "", "creiamo un progetto"); !strings.HasSuffix(out, want) || len(theProjects(t, call)) != 0 {
				t.Fatalf("%q, not %q", out, want)
			}
		}
		if !strings.Contains(modelsLast(h), "has not said what it is about") {
			t.Error("the model is not told")
		}
	})
}

// With a work to do at once, what was not found is told all the same, and
// which of the pictures of one name is asked before it is done.
func TestCreateProjectWithAWorkForgetsNothing(t *testing.T) {
	st := projectSteps{Lacking: []string{`picture "listino"`}, Alike: []string{"cornetto.png"}, Then: "un post"}
	wantIn(t, leftToSay(st), "listino", "cornetto.png", "un post")
	withThings(t, func(c *cli, ids map[string]string) {
		data := t.TempDir()
		c.runConversation, c.dataDir = "c-work", func() (string, error) { return data, nil }
		r := railed{fake.New(), c, fake.New()}
		f := &forms{ctx: t.Context(), p: r.Provider}
		if resp, err := r.made(f, st); err != nil || !strings.Contains(saidJSON(resp.Message.Calls), "cornetto.png") || c.projectStep().Step != stepShown {
			t.Fatalf("which picture is not asked: %+v %v", resp, err)
		}
		st.Alike = nil
		if resp, err := r.show(f, st); resp != nil || err != nil || c.projectStep().Step != "" {
			t.Errorf("the work is not gone on with: %+v %v", resp, err)
		}
		wantIn(t, f.note, "un post", "listino")
	})
	appAPI(t, "models: [openai:m]\n", []fake.Step{callsIt, subject, sheetWith(t, `{"files_the_user_said_they_have":[{"kind":"document","words":"listino"}],"other_work_asked_for_now":"scrivi un post"}`), fake.Reply("Ecco")}, func(h *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", saidItAll)
		wantIn(t, modelsLast(h), "not found: document", "listino")
	})
}

// In plan mode the workflow waits where it is, and what forms used before
// the model's own answer is counted with it.
func TestCreateProjectWaitsInPlanMode(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", []fake.Step{callsIt, unsaid, fake.Reply("nel piano")}, func(h *harness, srv *serve.Server, call appCall) {
		says(t, srv, "", "creiamo un progetto")
		must(t, call, "PATCH", "/v1/conversations/c-1", `{"mode":"plan"}`, http.StatusNoContent)
		if out := says(t, srv, "", "il panettone"); out != "nel piano" || len(theProjects(t, call)) != 0 {
			t.Error(out)
		}
		c := h.c.forRun()
		defer c.shutdown()
		if c.runConversation = "c-1"; c.projectStep().Step != stepNaming {
			t.Errorf("the step is lost: %+v", c.projectStep())
		}
	})
	r := railed{fake.New(), &cli{}, fake.New(fake.Reply("ciao"))}
	f := &forms{ctx: t.Context(), usage: agent.Usage{Input: 1000}, last: &agent.Response{}, note: "NOTA"}
	resp, err := r.own(f, &agent.Request{System: "S", Messages: []agent.Message{agent.UserText("x")}}, nil)
	if err != nil || resp.Usage.Input < 1000 {
		t.Errorf("%+v %v", resp, err)
	}
}

// A file sent with the request is known to the forms by its name, and is
// read first in the project; a picture is no brief.
func TestCreateProjectFromAFile(t *testing.T) {
	chat := []serve.HistoryMessage{{Role: agent.RoleUser, Text: "creiamo un progetto da questo", Attachments: []serve.Attachment{{Type: agent.PartDocument, Name: "brief.pdf"}, {Type: agent.PartImage, Name: "logo.png"}}}}
	if said := chatWords(chat); !strings.Contains(said, `"brief.pdf"`) || !strings.Contains(said, `"logo.png"`) {
		t.Error(said)
	}
	if then := filesFirst(chat, "un post"); !strings.Contains(then, "brief.pdf") || strings.Contains(then, "logo.png") || !strings.HasSuffix(then, "un post") {
		t.Error(then)
	}
	if then := filesFirst(nil, "un post"); then != "un post" {
		t.Error(then)
	}
}

// Two pictures of one name and a post to write: which is asked first, by
// the code, then the post is gone on with.
func TestCreateProjectAsksWhichThenWorks(t *testing.T) {
	steps := []fake.Step{callsIt, subject, sheetWith(t, `{"files_the_user_said_they_have":[{"kind":"picture","words":"vetrina"}],"other_work_asked_for_now":"prepara il listino"}`), fake.Reply(`{"numbers":[1,2]}`), fake.Reply(`{"ask":"Quali di queste?"}`), fake.Reply(`{"answered":true,"numbers":[1]}`), fake.Reply("Ecco il listino")}
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		_, gal, err := h.c.appKept()
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"a", "b"} {
			if _, _, err := gal.Add(t.Context(), "vetrina.svg", strings.NewReader("<svg xmlns='http://www.w3.org/2000/svg' id='"+id+"'/>"), gallery.Meta{}); err != nil {
				t.Fatal(err)
			}
		}
		if out := says(t, srv, "", saidItAll); out != "Quali di queste?" {
			t.Fatal(out)
		}
		if out := says(t, srv, theProjects(t, call)[0].ID, "la prima"); out != "Ecco il listino" {
			t.Error(out)
		}
		wantIn(t, modelsLast(h), "prepara il listino")
	})
}
