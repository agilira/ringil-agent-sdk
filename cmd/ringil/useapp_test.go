// useapp_test.go: Ringil goes where the person says, in its own app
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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The list of the app's actions holds those Ringil does, and its tool
// offers no other.
func TestAppActions(t *testing.T) {
	var list map[string]appAction
	if err := json.Unmarshal(appActionsJSON, &list); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{placeChoose, placeFolder} {
		if a, ok := list[id]; !ok || a.Does == "" {
			t.Errorf("%s is not in the list", id)
		}
	}
	if list[placeChoose].LastClick != "agent" || list[placeFolder].LastClick != "person" {
		t.Error("the last click is another's")
	}
}

// places is a store with a home of real folders, and the cli on them.
type places struct {
	t    *testing.T
	c    *cli
	s    *project.Store
	home string
}

func newPlaces(t *testing.T) *places {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	s, err := project.Open(filepath.Join(root, "store"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeQuietly(s) })
	at := func(dir string) func() (string, error) { return func() (string, error) { return dir, nil } }
	docs := filepath.Join(home, "Documenti")
	chats := filepath.Join(docs, "Ringil")
	mustMkdir(t, chats)
	c := &cli{home: at(home), documents: at(docs), cwd: at(chats), chatsDir: at(chats)}
	c.getenv = func(string) string { return "" }
	c.configDir, c.dataDir = at(filepath.Join(root, "config")), at(filepath.Join(root, "data"))
	return &places{t: t, c: c, s: s, home: home}
}

// dir makes a folder of the home; one ending in .git makes a repository.
func (p *places) dir(path string) string {
	p.t.Helper()
	d := filepath.Join(p.home, filepath.FromSlash(path))
	mustMkdir(p.t, d)
	return d
}

func (p *places) known(name, path string, workspace bool) project.Project {
	p.t.Helper()
	made, err := p.s.Create(project.Project{Name: name, Folder: p.dir(path), Workspace: workspace})
	if err != nil {
		p.t.Fatal(err)
	}
	return made
}

// open is the place said is, made if new.
func (p *places) open(said string) (project.Project, placeAt) {
	p.t.Helper()
	at, err := p.c.findPlace(p.s, said)
	if err != nil {
		p.t.Fatalf("%s: %v", said, err)
	}
	if len(at.holds) > 0 {
		return project.Project{}, at
	}
	got, _, err := p.c.openPlace(p.s, at, "")
	if err != nil {
		p.t.Fatalf("%s: %v", said, err)
	}
	return got, at
}

// A new folder is named after what it belongs to: the nearest workspace
// or repository above, else the folder right above; never the home, the
// Desktop, the Documents (23/12, Antonio).
func TestPlaceNames(t *testing.T) {
	p := newPlaces(t)
	p.dir("Desktop/GitHub/argus/.git")
	p.known("Tutto GitHub", "Desktop/GitHub", true)
	p.known("Vetrina", "siti/rossi", true)
	for _, d := range []string{"Desktop/GitHub/argus/docs/guide", "Documenti/Clienti/Rossi/foto", "Desktop/ricette", "Documenti/tasse", "Scaricati/x", "siti/rossi/blog/bozze"} {
		p.dir(d)
	}
	for said, want := range map[string]string{
		"Desktop/GitHub/argus":         "argus",
		"~/Desktop/GitHub/argus/docs":  "argus / docs",
		"Documenti/Clienti/Rossi/foto": "Rossi / foto",
		"Desktop/ricette":              "ricette",
		"Documenti/tasse":              "tasse",
		"Scaricati/x":                  "x",
		"siti/rossi/blog":              "Vetrina / blog",
		"siti/rossi/blog/bozze":        "blog / bozze",
	} {
		if said == "siti/rossi/blog/bozze" {
			p.open("siti/rossi/blog") // the nearest sign is it, once known
		}
		if got, _ := p.open(said); got.Name != want || !got.Workspace {
			t.Errorf("%s is %q, want %q", said, got.Name, want)
		}
	}
	if got, _ := p.open("Desktop/GitHub/argus/docs/guide"); got.Name != "docs / guide" {
		t.Errorf("under a workspace of its own: %q", got.Name)
	}
}

// What is known is found again, however it is said: never two places of
// one folder. A project keeps the work in its folder, a repository
// between or not; one around projects is none of them.
func TestPlacesKnown(t *testing.T) {
	p := newPlaces(t)
	argus, rossi := p.known("argus", "Desktop/argus", true), p.known("Rossi", "clienti/rossi", false)
	p.dir("clienti/rossi/sito/.git")
	link := filepath.Join(p.home, "scorciatoia")
	saids := []string{"argus", "ARGUS", argus.ID, argus.Folder, "Desktop/argus", "~/Desktop/argus/"}
	if err := os.Symlink(argus.Folder, link); err == nil { // Windows may not let
		saids = append(saids, link)
	}
	for _, said := range saids {
		if got, _ := p.open(said); got.ID != argus.ID {
			t.Errorf("%s is %+v", said, got)
		}
	}
	if got, at := p.open("clienti/rossi/sito"); got.ID != rossi.ID || at.start != "sito" {
		t.Errorf("a folder of a project: %+v from %q", got, at.start)
	}
	if _, at := p.open("clienti"); len(at.holds) != 1 || at.holds[0].ID != rossi.ID {
		t.Errorf("a folder around a project: %+v", at)
	}
	if list, _ := p.s.List(); len(list) != 2 {
		t.Errorf("places were made: %+v", list)
	}
}

// A name alone is the folder's worked in first, then a place's; of
// several, the person is asked.
func TestPlaceSaidByName(t *testing.T) {
	p := newPlaces(t)
	a, b := p.known("argus / docs", "argus/docs", true), p.known("ringil / docs", "ringil/docs", true)
	_, err := p.c.findPlace(p.s, "docs")
	if err == nil || !strings.Contains(err.Error(), a.ID) || !strings.Contains(err.Error(), b.Name) {
		t.Errorf("two docs: %v", err)
	}
	p.c.project = "x"
	p.c.cwd = func() (string, error) { return filepath.Join(p.home, "ringil"), nil }
	if got, _ := p.open("docs"); got.ID != b.ID {
		t.Errorf("in ringil, docs is %+v", got)
	}
	for _, none := range []string{"", "nowhere", "/nowhere/at/all", filepath.Join(p.home, "Documenti", "Ringil")} {
		if at, err := p.c.findPlace(p.s, none); err == nil {
			t.Errorf("%q is %+v", none, at)
		}
	}
}

// going runs one message of a chat, on the steps, in the app.
func going(t *testing.T, project string, steps []fake.Step, prepare func(h *harness, call appCall), after func(h *harness, srv *serve.Server, call appCall)) {
	t.Helper()
	appAPI(t, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		prepare(h, call)
		runOn(t, srv, serve.Request{Profile: "default", Conversation: "chat-1", Project: project, Input: agent.UserText("Andiamo in Desktop/argus e scrivi le note")})
		after(h, srv, call)
	})
}

// "Let's go to Desktop/argus and write the notes": the folder, never
// opened before, becomes the chat's place, and the file is written there.
func TestUseAppGoesToAFolder(t *testing.T) {
	var folder string
	steps := []fake.Step{
		fake.Call(useAppTool, `{"action":"place.choose","place":"Desktop/argus","then":"scrivi le note"}`),
		fake.Call("write_file", `{"path":"note.md","content":"ciao"}`),
		fake.Reply("fatto"),
	}
	going(t, "", steps, func(h *harness, _ appCall) {
		home := t.TempDir()
		h.c.home = func() (string, error) { return home, nil }
		folder = filepath.Join(home, "Desktop", "argus")
		mustMkdir(t, folder)
	}, func(h *harness, _ *serve.Server, call appCall) {
		if _, err := os.Stat(filepath.Join(folder, "note.md")); err != nil {
			t.Errorf("not written there: %v", err)
		}
		var list []project.Project
		if err := json.Unmarshal([]byte(must(t, call, "GET", "/v1/projects?workspace=true", "", http.StatusOK)), &list); err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || list[0].Name != "argus" {
			t.Fatalf("%+v", list)
		}
		if out := must(t, call, "GET", "/v1/conversations?project="+list[0].ID, "", http.StatusOK); !strings.Contains(out, "chat-1") {
			t.Errorf("the chat is elsewhere: %s", out)
		}
		first, second := contextOf(h.script.Requests()[0]), contextOf(h.script.Requests()[1])
		if !strings.Contains(first, "none now, no project") || !strings.Contains(second, `works in: "argus"`) {
			t.Errorf("not told where it is:\n%s\n---\n%s", first, second)
		}
	})
}

// A worker never has the tool; an automation's or a chat app's run
// neither.
func TestUseAppIsTheChatsOwn(t *testing.T) {
	if !personal[useAppTool] || !slices.Contains(coreTools, useAppTool) {
		t.Error("a worker is given it, or it is searched for")
	}
	c := &cli{server: &serve.Server{}, runConversation: "c1"}
	if !c.inApp() {
		t.Error("not in the chat")
	}
	for name, not := range map[string]*cli{
		"terminal":   {runConversation: "c1"},
		"automation": {server: c.server, runConversation: "c1", inTrigger: true},
		"agent":      {server: c.server, runConversation: "c1", inA2A: true},
	} {
		if not.inApp() || len(not.useAppTools()) > 0 || not.appBlock() != "" {
			t.Errorf("%s: given", name)
		}
	}
}

// What stops the move leaves nothing made.
func TestMayOpen(t *testing.T) {
	p := newPlaces(t)
	p.c.noApprovals = true
	old := p.known("Vecchio", "vecchio", false)
	if _, err := p.s.Update(old.ID, func(x *project.Project) error { x.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	_, at := placeOnly(p, "vecchio")
	if err := p.c.mayOpen(t.Context(), at, useAppIn{Action: placeChoose}); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Errorf("an archived project: %v", err)
	}
	if err := p.c.mayOpen(t.Context(), at, useAppIn{Action: placeChoose, Back: true}); err != nil {
		t.Error(err)
	}
	if got, _, err := p.c.openPlace(p.s, at, ""); err != nil || got.Archived {
		t.Errorf("not back: %+v %v", got, err)
	}
	p.dir("vecchio/x")
	if err := p.c.mayOpen(t.Context(), placeAt{holds: []project.Project{old}}, useAppIn{}); err == nil || !strings.Contains(err.Error(), strconv.Quote("Vecchio")) {
		t.Errorf("a folder around projects: %v", err)
	}
}

func placeOnly(p *places, said string) (string, placeAt) {
	p.t.Helper()
	at, err := p.c.findPlace(p.s, said)
	if err != nil {
		p.t.Fatal(err)
	}
	return at.dir, at
}

// toolSaid is what the tool answered in the script's request n.
func toolSaid(h *harness, n int) string {
	var b strings.Builder
	for _, m := range h.script.Requests()[n].Messages {
		if m.Result != nil {
			b.WriteString(m.Result.Content)
		}
	}
	return b.String()
}

// A folder of a project is the project's: the chat goes there, told to
// work in the folder asked.
func TestUseAppInAProject(t *testing.T) {
	steps := []fake.Step{fake.Call(useAppTool, `{"action":"place.choose","place":"rossi/sito"}`), fake.Reply("eccoci")}
	going(t, "", steps, func(h *harness, call appCall) {
		home := t.TempDir()
		h.c.home = func() (string, error) { return home, nil }
		mustMkdir(t, filepath.Join(home, "rossi", "sito"))
		newProject(t, call, `{"name":"Rossi","folder":`+strconv.Quote(filepath.Join(home, "rossi"))+`}`)
	}, func(h *harness, _ *serve.Server, _ appCall) {
		msgs := h.script.Requests()[1].Messages
		var told strings.Builder
		for _, m := range msgs {
			told.WriteString(m.Text())
		}
		if said := told.String(); !strings.Contains(said, `to="Rossi / sito"`) || !strings.Contains(said, `its folder "sito"`) {
			t.Errorf("told: %s", said)
		}
	})
}

// A folder out of the home is worked in only by the person's yes; a no
// leaves no place made.
func TestUseAppOutOfTheHome(t *testing.T) {
	steps := []fake.Step{fake.Call(useAppTool, `{"action":"place.choose","place":`+strconv.Quote(t.TempDir())+`}`), fake.Reply("va bene")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		home := t.TempDir()
		h.c.home = func() (string, error) { return home, nil }
		sn := settled(t, call, startIn(t, call, "chat-1"))
		if sn.State != serve.Waiting || sn.Pending[0].Tool != useAppTool {
			t.Fatalf("not asked: %+v", sn)
		}
		if err := srv.Decide(sn.ID, sn.Pending[0].ID, agent.Answer{}); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Wait(t.Context(), sn.ID); err != nil {
			t.Fatal(err)
		}
		if out := must(t, call, "GET", "/v1/projects?workspace=true", "", http.StatusOK); out != "[]\n" {
			t.Errorf("a place was made: %s", out)
		}
	})
}

// With no folder said the person chooses it in the system's dialog;
// closed, nothing changes.
func TestUseAppAsksForAFolder(t *testing.T) {
	folder := t.TempDir()
	for _, chosen := range []string{folder, ""} {
		steps := []fake.Step{fake.Call(useAppTool, `{"action":"place.folder"}`), fake.Reply("ok")}
		going(t, "", steps, func(h *harness, _ appCall) {
			h.c.canPick = func() bool { return true }
			h.c.pickFolder = func(context.Context, string, string) (string, error) { return chosen, nil }
		}, func(h *harness, _ *serve.Server, call appCall) {
			out := must(t, call, "GET", "/v1/projects?workspace=true", "", http.StatusOK)
			if (chosen != "") != strings.Contains(out, filepath.Base(folder)) {
				t.Errorf("chose %q: %s", chosen, out)
			}
			if chosen == "" && !strings.Contains(toolSaid(h, 1), "closed the dialog") {
				t.Errorf("told: %s", toolSaid(h, 1))
			}
		})
	}
}

// A folder is found by its name or the end of its path, whatever the
// case; of several the person is asked, of none told.
func TestPlaceLookedFor(t *testing.T) {
	p := newPlaces(t)
	argus := p.dir("Desktop/GitHub/argus")
	for _, d := range []string{"Desktop/GitHub/argus/.git", "Desktop/GitHub/argus/foto", ".cache/argus", "a/foto", "b/foto"} {
		p.dir(d)
	}
	for _, said := range []string{"Argus", "desktop/github/argus", "github/ARGUS"} {
		if _, at := placeOnly(p, said); !strings.EqualFold(at.dir, argus) {
			t.Errorf("%s: %+v", said, at)
		}
	}
	if _, at := placeOnly(p, "github/argus/Foto"); filepath.Base(at.dir) != "foto" { // in a repository, by its path
		t.Errorf("%+v", at)
	}
	for said, want := range map[string]string{"foto": "b/foto", "pescheria": "Documenti/pescheria"} {
		if _, err := p.c.findPlace(p.s, said); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "argus") {
			t.Errorf("%s: %v", said, err)
		}
	}
}

// What stops a move is said to the model in words, to ask the person or
// tell them: never a code alone (audit 23/12).
func TestUseAppSaysWhyNot(t *testing.T) {
	for place, want := range map[string]string{
		"foto":     "Ask the user which",
		"nowhere":  "offer to make the folder",
		"clienti":  "holds projects",
		"Vecchio":  "is archived",
		"staccato": "not there now",
		"/usr":     "of the system's",
	} {
		if runtime.GOOS == "windows" && place == "/usr" {
			continue
		}
		steps := []fake.Step{fake.Call(useAppTool, `{"action":"place.choose","place":"`+place+`"}`), fake.Reply("ok")}
		going(t, "", steps, func(h *harness, call appCall) { hardPlaces(t, h, call) }, func(h *harness, _ *serve.Server, call appCall) {
			if said := toolSaid(h, 1); !strings.Contains(said, want) {
				t.Errorf("%s: %s", place, said)
			}
			if out := must(t, call, "GET", "/v1/conversations", "", http.StatusOK); strings.Contains(out, `"project"`) {
				t.Errorf("%s: moved: %s", place, out)
			}
		})
	}
}

// hardPlaces makes the places a move is refused to.
func hardPlaces(t *testing.T, h *harness, call appCall) {
	t.Helper()
	home := t.TempDir()
	h.c.home = func() (string, error) { return home, nil }
	in := func(dir string) string {
		mustMkdir(t, filepath.Join(home, dir))
		return strconv.Quote(filepath.Join(home, dir))
	}
	in("a/foto")
	in("b/foto")
	newProject(t, call, `{"name":"Rossi","folder":`+in("clienti/rossi")+`}`)
	old := newProject(t, call, `{"name":"Vecchio","folder":`+in("vecchio")+`}`)
	must(t, call, "PATCH", "/v1/projects/"+old.ID, `{"archived":true}`, http.StatusOK)
	newProject(t, call, `{"workspace":true,"name":"staccato","folder":`+in("disco/x")+`}`)
	if err := os.RemoveAll(filepath.Join(home, "disco")); err != nil {
		t.Fatal(err)
	}
}

// A folder opened many times at once is one place.
func TestPlaceOpenedAtOnce(t *testing.T) {
	appAPI(t, "models: [openai:m]\n", nil, func(_ *harness, _ *serve.Server, call appCall) {
		body := `{"workspace":true,"folder":` + strconv.Quote(t.TempDir()) + `}`
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { call("POST", "/v1/projects", body) })
		}
		wg.Wait()
		if out := must(t, call, "GET", "/v1/projects?workspace=true", "", http.StatusOK); strings.Count(out, `"folder"`) != 1 {
			t.Errorf("%s", out)
		}
	})
}

// A move refused leaves the places as they were.
func TestPutBack(t *testing.T) {
	p := newPlaces(t)
	w := p.known("vecchio", "vecchio", true)
	if _, err := p.s.Update(w.ID, func(x *project.Project) error { x.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	p.dir("nuovo")
	for _, said := range []string{"vecchio", "nuovo"} {
		_, at := placeOnly(p, said)
		got, made, err := p.c.openPlace(p.s, at, "")
		if err != nil {
			t.Fatal(err)
		}
		putBack(p.s, at, got, made)
	}
	if list, _ := p.s.List(); len(list) != 1 || !list[0].Archived {
		t.Errorf("%+v", list)
	}
}

// A repository's records and the system's folders are no places; a disk
// of the person's is; a long name is cut.
func TestSystemFolders(t *testing.T) {
	p := newPlaces(t)
	if !noPlace(p.dir("argus/.git/hooks")) || noPlace(p.dir("argus/docs")) || noPlace("/mnt/disco/foto") {
		t.Error("not told apart")
	}
	if name := shortName(strings.Repeat("è", 100)); len(name) != maxPlaceName {
		t.Errorf("%d", len(name))
	}
}

// .git inside a project is still rejected (noPlace runs before inProject),
// and /private/var/{log,lib} are refused even on platforms without symlinks.
func TestNoPlaceInProjectGitAndPrivateVar(t *testing.T) {
	p := newPlaces(t)
	p.known("Rossi", "clienti/rossi", false)
	gitDir := p.dir("clienti/rossi/.git")
	objDir := p.dir("clienti/rossi/.git/objects")
	for _, d := range []string{gitDir, objDir} {
		if _, err := p.c.placeAt(p.s, d); err == nil {
			t.Errorf("placeAt allowed %s inside project", d)
		}
	}
	if runtime.GOOS != "windows" {
		for _, d := range []string{"/private/var/log", "/private/var/lib"} {
			if !noPlace(d) {
				t.Errorf("noPlace allowed %s", d)
			}
		}
	}
}

// folderIn rejects relative traversal paths like ../sibling.
func TestFolderInRejectsTraversal(t *testing.T) {
	p := newPlaces(t)
	base := p.dir("base")
	p.dir("sibling")
	if got := folderIn(func() (string, error) { return base, nil }, "../sibling"); got != "" {
		t.Errorf("folderIn allowed traversal: %q", got)
	}
	if got := folderIn(func() (string, error) { return base, nil }, "sub/../../sibling"); got != "" {
		t.Errorf("folderIn allowed nested traversal: %q", got)
	}
}

// unarchive:true on an Internal tool still requires real user confirmation.
func TestUseAppUnarchiveRequiresConfirm(t *testing.T) {
	steps := []fake.Step{fake.Call(useAppTool, `{"action":"place.choose","place":"Vecchio","unarchive":true}`), fake.Reply("va bene")}
	appAPIFlags(t, nil, "models: [openai:m]\n", steps, func(h *harness, srv *serve.Server, call appCall) {
		home := t.TempDir()
		h.c.home = func() (string, error) { return home, nil }
		folder := filepath.Join(home, "vecchio")
		mustMkdir(t, folder)
		made := newProject(t, call, `{"name":"Vecchio","folder":`+strconv.Quote(folder)+`}`)
		must(t, call, "PATCH", "/v1/projects/"+made.ID, `{"archived":true}`, http.StatusOK)

		sn := settled(t, call, startIn(t, call, "chat-1"))
		if sn.State != serve.Waiting || sn.Pending[0].Tool != useAppTool {
			t.Fatalf("unarchive did not wait for confirmation: %+v", sn)
		}
		if err := srv.Decide(sn.ID, sn.Pending[0].ID, agent.Answer{}); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Wait(t.Context(), sn.ID); err != nil {
			t.Fatal(err)
		}
		if out := must(t, call, "GET", "/v1/projects/"+made.ID, "", http.StatusOK); !strings.Contains(out, `"archived":true`) {
			t.Errorf("denied unarchive changed project: %s", out)
		}
	})
}

// leaveFor rechecks holds and Archived after re-reading placeAt under lock.
func TestLeaveForRechecksAfterRefresh(t *testing.T) {
	p := newPlaces(t)
	// a project was created inside dir while waiting for confirmation
	outer := p.dir("outer")
	inner := p.dir("outer/inner")
	if _, err := p.s.Create(project.Project{Name: "Inner", Folder: inner, Workspace: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.leaveFor(t.Context(), p.s, placeAt{dir: outer}, useAppIn{Action: placeChoose}); err == nil || !strings.Contains(err.Error(), "holds projects") {
		t.Errorf("expected holds error after refresh, got: %v", err)
	}
	if all, err := p.s.List(); err != nil || len(all) != 1 {
		t.Fatalf("leaveFor created a workspace over project: %+v %v", all, err)
	}

}

// The same for an archived project that appeared at dir meanwhile.
func TestLeaveForNotIntoTheArchive(t *testing.T) {
	p := newPlaces(t)
	archDir := p.dir("arch")
	arch, err := p.s.Create(project.Project{Name: "Old", Folder: archDir, Workspace: false})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.s.Update(arch.ID, func(x *project.Project) error { x.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.leaveFor(t.Context(), p.s, placeAt{dir: archDir}, useAppIn{Action: placeChoose}); err == nil || !strings.Contains(err.Error(), "archived") {
		t.Errorf("expected archived error after refresh, got: %v", err)
	}
	if got, err := p.s.Get(arch.ID); err != nil || !got.Archived {
		t.Errorf("leaveFor silently unarchived project: %+v %v", got, err)
	}
}

// A folder of a place is found by the place's name, as shown or as a
// path, whatever the case: argus's docs, never argus (23/12, Antonio).
func TestPlaceInAPlaceByName(t *testing.T) {
	p := newPlaces(t)
	p.known("argus", "Desktop/GitHub/argus", true)
	docs := p.dir("Desktop/GitHub/argus/Docs")
	p.dir("altro/argus/docs")
	all := []string{"argus / docs", "argus/docs", "Argus/Docs/"}
	if runtime.GOOS == "windows" {
		all = append(all, `argus\docs`, `Desktop\GitHub\argus\docs`, docs)
	}
	for _, said := range all {
		if got, _ := p.open(said); !strings.EqualFold(got.Folder, docs) || !strings.EqualFold(got.Name, "argus / docs") {
			t.Errorf("%s: %+v", said, got)
		}
	}
}

// A folder not there is made when the person said to: in the Documents
// when only named, in the home by its path; nowhere else.
func TestMakeFolder(t *testing.T) {
	p := newPlaces(t)
	p.dir("clienti")
	for said, want := range map[string]string{"pescheria": "Documenti/pescheria", "clienti / verdi": "clienti/verdi", "~/orto": "orto"} {
		if dir, err := p.c.makeFolder(said); err != nil || dir != filepath.Join(p.home, filepath.FromSlash(want)) || !isDir(dir) {
			t.Errorf("%s: %q %v", said, dir, err)
		}
	}
	for _, said := range []string{"../fuori", ".nascosta", filepath.Join(filepath.Dir(p.home), "fuori"), "a/b/c"} {
		if dir, err := p.c.makeFolder(said); err == nil {
			t.Errorf("%s: made %s", said, dir)
		}
	}
}
