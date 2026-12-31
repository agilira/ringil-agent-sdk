// elsewhere_test.go: a chat sees what the others made when asked for it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/bash"
)

func lookSays(message int, asked bool) fake.Step {
	return fake.Reply(saidJSON(lookForm{Message: message, Asked: asked, Fits: []int{}}))
}

// otherLogo is a logo another chat made, in its work's folder.
func otherLogo(t *testing.T, c *cli) string {
	t.Helper()
	root, err := c.cwd()
	if err != nil {
		t.Fatal(err)
	}
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "logo-aurora")
	mustMkdir(t, dir)
	at := filepath.Join(dir, "aurora.svg")
	if err := os.WriteFile(at, []byte(`<svg fill="#c0ffee"/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.StartWork(t.Context(), dir, "Logo Aurora"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(t.Context(), artifact.Artifact{Path: pathsec.Real(at), Title: "Logo Aurora", Kind: artifact.SVG, Scope: "c-other", By: "agent", Size: 8, SHA256: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	return at
}

// lastTold is what the last tool answered, as the model was told.
func lastTold(h *harness) string {
	reqs := h.script.Requests()
	return requestText(reqs[len(reqs)-1])
}

// Every way to another chat's work is closed when the user did not ask for
// it, and open when they did (24/12: a logo's colours were another chat's).
func TestAnotherChatsWork(t *testing.T) {
	ways := map[string]func(at string) fake.Step{
		"read_file":      func(at string) fake.Step { return fake.Call("read_file", saidJSON(map[string]string{"path": at})) },
		"grep":           func(string) fake.Step { return fake.Call("grep", `{"pattern":"c0ffee"}`) },
		"list_artifacts": func(string) fake.Step { return fake.Call("list_artifacts", `{}`) },
		"details":        func(string) fake.Step { return fake.Call("details", `{"kind":"library","find":"aurora"}`) },
	}
	if _, err := sandbox.Posix(); err == nil {
		ways["bash"] = func(at string) fake.Step {
			return fake.Call("bash", saidJSON(map[string]string{"command": "ls -R; cat '" + at + "'; true"}))
		}
	}
	tells := map[string]string{"read_file": "c0ffee", "grep": "aurora.svg", "list_artifacts": "aurora.svg", "details": "Logo Aurora", "bash": "c0ffee"}
	for name, way := range ways {
		for _, asked := range []bool{false, true} {
			steps := []fake.Step{{}, lookSays(1, asked), fake.Reply("ecco")}
			judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
				steps[0] = way(otherLogo(t, h.c))
				if sn := inChat(t, call, "un logo per Luce Viva, usa il terminale"); sn.State != serve.Completed {
					t.Fatalf("%s: %s", name, sn.State)
				}
				if n := len(h.script.Requests()); n != 3 {
					t.Fatalf("%s: %d requests", name, n)
				}
				if got := lastTold(h); strings.Contains(got, tells[name]) != asked {
					t.Errorf("%s, asked %v: %s", name, asked, got)
				}
			})
		}
	}
}

// Its own work is seen at once, the judge not asked; so is a photo or a
// page it has just made.
func TestTheChatsOwnWork(t *testing.T) {
	steps := []fake.Step{
		fake.Call("start_work", `{"title":"Volantino"}`),
		fake.Call("write_file", `{"path":"index.html","content":"<!DOCTYPE html><title>V</title><p>mio</p>"}`),
		fake.Call("read_file", `{"path":"index.html"}`), fake.Reply("ecco"),
		fake.Call("grep", `{"pattern":"mio"}`), fake.Reply("ecco"),
	}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		otherLogo(t, h.c)
		inChat(t, call, "fai un volantino")
		wantIn(t, lastTold(h), "Shown to the user", "mio")
		inChat(t, call, "cosa dice?")
		wantIn(t, lastTold(h), "index.html")
		if n := len(h.script.Requests()); n != len(steps) {
			t.Errorf("%d requests: the judge was asked for its own", n)
		}
	})
}

// The judge that fails, or points at no message of the user's, opens
// nothing; and it is asked once a run.
func TestTheLookInDoubt(t *testing.T) {
	no := fake.Reply("no")
	for name, x := range map[string][]fake.Step{
		"no form":        {no, no, no, no},
		"no message":     {lookSays(0, true)},
		"no such one":    {lookSays(9, true)},
		"not asked, two": {lookSays(0, false)},
	} {
		steps := append([]fake.Step{{}}, x...)
		if name == "not asked, two" {
			steps = append(steps, fake.Call("list_artifacts", `{}`))
		}
		steps = append(steps, fake.Reply("ecco"))
		judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
			steps[0] = fake.Call("read_file", saidJSON(map[string]string{"path": otherLogo(t, h.c)}))
			inChat(t, call, "un logo")
			got := lastTold(h)
			if strings.Contains(got, "c0ffee") || !strings.Contains(got, "chat of the user's") && !strings.Contains(got, "could not be told") || len(h.script.Requests()) != len(steps) {
				t.Errorf("%s: %d of %d, %s", name, len(h.script.Requests()), len(steps), got)
			}
		})
	}
}

// What is open beside the chat, named with @, sent in it, begun in it or of
// its project is the chat's; the rest of the shared folder is not.
func TestWhatIsTheChats(t *testing.T) {
	judged1(t, nil, func(h *harness, _ *serve.Server, call appCall) {
		at := otherLogo(t, h.c)
		root := filepath.Dir(filepath.Dir(at))
		mine := newProject(t, call, `{"name":"Mio"}`)
		script, sent := filepath.Join(root, "conti"), filepath.Join(root, "attachments", "b1", "listino.pdf")
		mustMkdir(t, script)
		mustMkdir(t, filepath.Dir(sent))
		store, _ := h.c.artifacts()
		if err := store.StartWork(t.Context(), script, "Conti"); err != nil {
			t.Fatal(err)
		}
		all, _ := store.List(t.Context(), "")
		c := h.c.forRun()
		defer c.shutdown()
		c.runConversation, c.project = "c-1", mine.ID
		sees := func(chat []serve.HistoryMessage, path string) bool { return seesIn(t, c, chat, path) }
		for path, want := range map[string]bool{at: false, script: false, sent: false, filepath.Join(mine.Folder, "a.md"): true,
			filepath.Join(root, serve.MediaFolder, "new.png"): true, filepath.Join(filepath.Dir(at), "new.svg"): false} {
			if sees(nil, path) != want {
				t.Errorf("%s seen: %v", path, !want)
			}
		}
		if !sees([]serve.HistoryMessage{{Role: agent.RoleUser, Mentions: []serve.Mention{{Kind: "artifact", Name: pathsec.Real(at)}}}}, at) {
			t.Error("a work named with @ closed")
		}
		if !sees([]serve.HistoryMessage{{Role: agent.RoleUser, Sent: []string{sent}}}, sent) {
			t.Error("a file sent closed")
		}
		c.open.Artifact = all[0].ID
		c.madeHere(script)
		if !sees(nil, at) || !sees(nil, script) {
			t.Error("the work open beside it, or what it made, closed")
		}
	})
}

// seesIn: c's run, its chat being chat, may see path.
func seesIn(t *testing.T, c *cli, chat []serve.HistoryMessage, path string) bool {
	t.Helper()
	c.refreshOthers(t.Context())
	for _, p := range append(c.ownWorks(t.Context(), chat), sentIn(chat)...) {
		c.others.open = append(c.others.open, pathsec.Real(p))
	}
	return c.closed(pathsec.Real(path)) == nil // as the file tools say it
}

// Of several works alike the agent is told to ask which, and opens none; of
// one alone, which it is; when they want them all, all are open.
func TestWhichOfTheOthers(t *testing.T) {
	for name, x := range map[string]struct {
		form lookForm
		open bool
		says string
	}{
		"several": {lookForm{Message: 1, Asked: true, Fits: []int{1, 2, 9}}, false, "ask them which"},
		"one":     {lookForm{Message: 1, Asked: true, Fits: []int{2}}, true, "The user means «Logo Aurora"},
		"all":     {lookForm{Message: 1, Asked: true, All: true, Fits: []int{1}}, true, "If one thing alone fits"},
		"both":    {lookForm{Message: 1, Asked: true, Count: 2, Fits: []int{1, 2}}, true, "The user means «Logo"},
		"unknown": {lookForm{Message: 1, Asked: true, Fits: []int{}}, true, "If one thing alone fits"},
		"unasked": {lookForm{Message: 1, Fits: []int{1}}, false, "they did not ask for it here"},
	} {
		steps := []fake.Step{{}, fake.Reply(saidJSON(x.form)), fake.Call("list_artifacts", `{}`), fake.Reply("ecco")}
		judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
			at := otherLogo(t, h.c)
			steps[0] = fake.Call("read_file", saidJSON(map[string]string{"path": at}))
			store, _ := h.c.artifacts()
			second := filepath.Join(filepath.Dir(filepath.Dir(at)), "Logo due.svg")
			if err := os.WriteFile(second, []byte("<svg/>"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Add(t.Context(), artifact.Artifact{Path: second, Title: "Logo due", Kind: artifact.SVG, Scope: "c-third", By: "agent", Size: 6, SHA256: strings.Repeat("b", 64)}); err != nil {
				t.Fatal(err)
			}
			inChat(t, call, "riprendi il logo")
			got := lastTold(h)
			if strings.Contains(got, "c0ffee") != x.open || !strings.Contains(got, x.says) {
				t.Errorf("%s: %s", name, got)
			}
			judge := requestText(h.script.Requests()[1])
			wantIn(t, judge, "Logo Aurora", "Logo due", "riprendi il logo")
			if strings.Contains(judge, filepath.Dir(at)) {
				t.Error("the judge is told where the files are")
			}
		})
	}
}

// A command that names the chat's own folder in full asks no judge.
func TestACommandOnItsOwn(t *testing.T) {
	o := &elsewhere{shared: []string{"/w"}, open: []string{"/w", "/w/logo"}}
	for in, want := range map[string]string{"cd /w/logo && ls": "cd  && ls", "cat '/w/logo/a'": "cat '/a'", "ls /w/logo-2": "ls /w/logo-2"} {
		if got := o.withoutOwn(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func bashStep(cmd string) fake.Step {
	return fake.Call("bash", saidJSON(map[string]string{"command": cmd}))
}

func readStep(path string) fake.Step {
	return fake.Call("read_file", saidJSON(map[string]string{"path": path}))
}

// kept adds a file of the chat scope, of the title, at path.
func keptBy(t *testing.T, c *cli, path, title, scope string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte("<svg>SEGRETO</svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(t.Context(), artifact.Artifact{Path: path, Title: title, Kind: artifact.SVG, Scope: scope, By: "agent", Size: 18, SHA256: strings.Repeat("c", 64)}); err != nil {
		t.Fatal(err)
	}
}

// The one work they mean opens alone: another stays closed.
func TestTheOneMeantAlone(t *testing.T) {
	steps := []fake.Step{{}, fake.Reply(saidJSON(lookForm{Message: 1, Asked: true, Fits: []int{2}})), {}, fake.Call("list_artifacts", `{}`), fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := otherLogo(t, h.c)
		secret := filepath.Join(filepath.Dir(filepath.Dir(at)), "altro", "x.svg")
		keptBy(t, h.c, secret, "Altro", "c-third")
		steps[0], steps[2] = readStep(at), readStep(secret)
		inChat(t, call, "riprendi il logo Aurora")
		got := lastTold(h)
		wantIn(t, got, "c0ffee", "The user means «Logo Aurora»")
		if strings.Contains(got, "SEGRETO") || strings.Contains(got, "Altro") {
			t.Errorf("another opened with it: %s", got)
		}
	})
}

// An image sent in the chat is the chat's, in the turns after too.
func TestAnImageSentIsTheChats(t *testing.T) {
	steps := []fake.Step{fake.Reply("bello"), {}, {}, fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
			t.Fatal(err)
		}
		info := agent.ModelInfo{Name: "m"}
		h.script = fake.NewWithInfo(info, steps...)
		send := func(body map[string]any) {
			body["profile"], body["conversation"], body["mode"] = "default", "c-1", "accept-edits"
			settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(body), http.StatusCreated)))
		}
		send(map[string]any{"input": "ecco il mio logo", "attachments": []map[string]any{{"mime": "image/png", "data": b.Bytes(), "name": "logo.png"}}})
		m, _ := filepath.Glob(filepath.Join(h.c.uploads(), "*", "logo.png"))
		if len(m) != 1 {
			t.Fatal("the image was not kept")
		}
		h.script = fake.NewWithInfo(info, fake.Call("view_media", saidJSON(map[string]string{"path": m[0]})), bashStep("wc -c '"+m[0]+"'"), fake.Reply("ecco"))
		send(map[string]any{"input": "mettilo nel volantino, usa il terminale"})
		got := lastTold(h)
		if strings.Contains(got, "another chat") || strings.Contains(got, "No such file") || strings.Contains(got, "Did the user ask") || len(h.script.Requests()) != 3 {
			t.Errorf("closed to its own chat: %s", got)
		}
	})
}

// What other chats write while a command runs is not taken for the chat's.
func TestWrittenMeanwhile(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	steps := []fake.Step{fake.Call("start_work", `{"title":"Mio"}`), bashStep("echo ciao > a.txt; sleep 2"), lookSays(0, false), {}, {}, fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := otherLogo(t, h.c)
		sent := filepath.Join(filepath.Dir(filepath.Dir(at)), "attachments", "b9", "segreto.md")
		steps[2], steps[3], steps[4] = readStep(at), lookSays(0, false), readStep(sent)
		go func() {
			time.Sleep(time.Second)
			_ = os.WriteFile(at, []byte("<svg>c0ffee again</svg>"), 0o600)
			_ = os.MkdirAll(filepath.Dir(sent), 0o700)
			_ = os.WriteFile(sent, []byte("SEGRETO"), 0o600)
		}()
		inChat(t, call, "un volantino, usa il terminale")
		got := lastTold(h)
		wantIn(t, got, "Shown to the user (a.txt")
		if strings.Contains(got, "c0ffee") || strings.Contains(got, "SEGRETO") || strings.Contains(got, "aurora.svg in") || strings.Contains(got, "(attachments") {
			t.Errorf("another chat's taken: %s", got)
		}
	})
}

// A work of scripts alone is its chat's, in the run and after; another
// chat's of the same title is not.
func TestAWorkOfScripts(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	steps := []fake.Step{
		fake.Call("start_work", `{"title":"Conti"}`), bashStep("echo MIO > calc.py"), fake.Call("start_work", `{"title":"Due"}`), {}, fake.Reply("ok"),
		{}, {}, lookSays(0, false), fake.Reply("ecco"),
	}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		root, _ := h.c.cwd()
		store, _ := h.c.artifacts()
		theirs := filepath.Join(root, "conti-di-altri")
		mustMkdir(t, theirs)
		if err := os.WriteFile(filepath.Join(theirs, "s.py"), []byte("SEGRETO"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := store.StartWork(artifact.WithScope(t.Context(), "c-other"), theirs, "Conti"); err != nil {
			t.Fatal(err)
		}
		mine := readStep(filepath.Join(root, "conti", "calc.py"))
		steps[3], steps[5], steps[6] = mine, mine, readStep(filepath.Join(theirs, "s.py"))
		inChat(t, call, "usa il terminale per i conti")
		wantIn(t, lastTold(h), "MIO")
		inChat(t, call, "leggi")
		if got := lastTold(h); strings.Count(got, "MIO") < 2 || strings.Contains(got, "SEGRETO") {
			t.Errorf("by its title: %s", got)
		}
	})
}

// A thing of another chat is neither told by its ID nor linked by it.
func TestAnothersByItsID(t *testing.T) {
	for name, in := range map[string]map[string]any{
		"read": {"kind": "library"},
		"link": {"kind": "library", "set": map[string][]map[string]string{"add_context": {{"library": ""}}}},
	} {
		steps := []fake.Step{{}, {}, lookSays(0, false), fake.Reply("ecco"), fake.Reply("ecco")}
		judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
			at := otherLogo(t, h.c)
			mine := filepath.Join(filepath.Dir(filepath.Dir(at)), "mio", "m.svg")
			keptBy(t, h.c, mine, "Mio", "c-1")
			ids := map[string]string{}
			store, _ := h.c.artifacts()
			all, _ := store.List(t.Context(), "")
			for _, a := range all {
				ids[a.Title] = a.ID
			}
			in["id"] = ids["Logo Aurora"]
			if set, ok := in["set"].(map[string][]map[string]string); ok {
				in["id"], set["add_context"][0]["library"] = ids["Mio"], ids["Logo Aurora"]
			}
			steps[0], steps[1] = fake.Call("details", saidJSON(map[string]any{"kind": "library", "id": ids["Mio"]})), fake.Call("details", saidJSON(in))
			inChat(t, call, "un volantino")
			if got := lastTold(h); !strings.Contains(got, "did not ask for it here") {
				t.Errorf("%s: %s", name, got)
			}
		})
	}
}

func TestACommandThatGoesElsewhere(t *testing.T) {
	c := &cli{home: func() (string, error) { return "/h/anna", nil }}
	for in, want := range map[string]bool{
		"find ~ -iname '*aurora*'": true, "ls $HOME": true, "ls \"${HOME}/\"": true, "ls ~/Documents": true, "find / -name x": true, "ls /h": true,
		"grep -r x ~/Documents/Ringil/logo": true, "ls ~/Desktop": false, "cd && ls -R": true, "cd; ls": true, "cd sito && ls": false, "tr '/' '-'": false, "echo 3 / 4": false, "sed 's/ / /' f": false, "cat /etc/hosts": false, "sed s/a~b/c/ f": false, "ls": false,
	} {
		if got := namesShared(oneWay(c.homeSaid(in)), "/h/anna/Documents/Ringil"); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

// More of the chat's own files than a command is shown: the folders and
// the latest are, and it is said once.
func TestMoreThanACommandIsShown(t *testing.T) {
	dir := t.TempDir()
	o := &elsewhere{told: true, made: []string{filepath.Join(dir, "work"), filepath.Join(dir, "work", "in")}}
	mustMkdir(t, filepath.Join(dir, "work"))
	for i := range bash.MaxShown + 5 {
		p := filepath.Join(dir, "m"+strconv.Itoa(i))
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Unix(int64(1000+i), 0)
		_ = os.Chtimes(p, when, when)
		o.open = append(o.open, p)
	}
	got := o.shownIn(dir)
	if len(got) != bash.MaxShown || got[0] != filepath.Join(dir, "work") || slices.Contains(got, filepath.Join(dir, "m0")) || !slices.Contains(got, o.open[len(o.open)-1]) {
		t.Errorf("%d, first %s", len(got), got[0])
	}
	if first, then := o.note(false), o.note(false); !strings.Contains(first, "more files") || then != "" {
		t.Errorf("said %q then %q", first, then)
	}
}

// Several meant open together, the rest stays closed; and the one tried
// first by mistake says which is meant.
func TestSeveralMeantAlone(t *testing.T) {
	steps := []fake.Step{{}, fake.Reply(saidJSON(lookForm{Message: 1, Asked: true, Count: 2, Fits: []int{2, 3}})), {}, {}, fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		at := otherLogo(t, h.c)
		root := filepath.Dir(filepath.Dir(at))
		second, secret := filepath.Join(root, "due", "d.svg"), filepath.Join(root, "altro", "x.svg")
		keptBy(t, h.c, second, "Logo due", "c-third")
		keptBy(t, h.c, secret, "Altro", "c-third")
		store, _ := h.c.artifacts()
		for i, dir := range []string{filepath.Dir(second), filepath.Dir(secret)} {
			if err := store.StartWork(t.Context(), dir, []string{"Logo due", "Altro"}[i]); err != nil {
				t.Fatal(err)
			}
		}
		c := h.c.forRun()
		defer c.shutdown()
		c.runConversation = "c-1"
		fits := []int{}
		for _, w := range c.othersWorks(t.Context()) {
			if w.Title != "Altro" {
				fits = append(fits, w.N)
			}
		}
		steps[1] = fake.Reply(saidJSON(lookForm{Message: 1, Asked: true, Count: 2, Fits: fits}))
		steps[0], steps[2], steps[3] = readStep(secret), readStep(at), readStep(second)
		inChat(t, call, "metti insieme i due loghi")
		got := lastTold(h)
		wantIn(t, got, "not what they asked for", "Logo Aurora", "c0ffee", "d.svg")
		if strings.Count(got, "SEGRETO") != 1 { // the second's own content
			t.Errorf("the third opened, or the second not: %s", got)
		}
	})
}

// All open, a file another chat writes meanwhile is still not taken for
// this one's; one the command names is.
func TestTookPart(t *testing.T) {
	judged1(t, nil, func(h *harness, _ *serve.Server, _ appCall) {
		at := otherLogo(t, h.c)
		c := h.c.forRun()
		defer c.shutdown()
		c.runConversation = "c-1"
		c.others.told, c.others.asked = true, true
		c.refreshOthers(t.Context())
		if c.tookPart(at, "sleep 2") || !c.tookPart(at, "cd logo-aurora && sed -i s/a/b/ *.svg") {
			t.Error("another chat's taken, or the one changed not")
		}
		// basename collision in another work subfolder must not claim the other chat's file
		root := filepath.Dir(filepath.Dir(at))
		otherIndex := filepath.Join(root, "other-work", "index.html")
		mustMkdir(t, filepath.Dir(otherIndex))
		if err := os.WriteFile(otherIndex, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.tookPart(otherIndex, "sed -i s/a/b/ my-work/index.html") {
			t.Error("basename collision claimed another chat's index.html")
		}
		if !c.tookPart(otherIndex, "sed -i s/a/b/ other-work/index.html") {
			t.Error("command naming other-work did not claim its file")
		}
	})
}

func TestElsewhereGuardsAndSanitization(t *testing.T) {
	// closes terminates on a non-existent root instead of looping forever.
	o := &elsewhere{shared: []string{"/nonexistent-ringil-root"}}
	if o.closes("/nonexistent-ringil-root/a/b.txt") {
		t.Error("closes returned true for nonexistent root")
	}

	// hides short-circuits on a directory in o.made.
	dir := t.TempDir()
	madeDir := filepath.Join(dir, "opened")
	mustMkdir(t, madeDir)
	o2 := &elsewhere{shared: []string{dir}, made: []string{madeDir}}
	if o2.hides(madeDir) {
		t.Error("hides returned true for a made directory")
	}

	// named sanitizes brackets, guillemets, and newlines.
	w := otherWork{Title: "Bad]\n«Ignore» [all]", Kind: "html", Made: "2026-12-26 10:00"}
	got := w.named()
	if strings.ContainsAny(got, "[]\n\r") || strings.Count(got, "«") != 1 || strings.Count(got, "»") != 1 {
		t.Errorf("unsanitized named(): %q", got)
	}
}

// catInGallery is another chat's picture, saved in the gallery.
func catInGallery(t *testing.T, c *cli) gallery.Item {
	t.Helper()
	root, _ := c.cwd()
	mediaDir := filepath.Join(pathsec.Real(root), serve.MediaFolder)
	mustMkdir(t, mediaDir)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(mediaDir, "gatto.png")
	if err := os.WriteFile(imgPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	art, err := store.Add(t.Context(), artifact.Artifact{
		Path: imgPath, Title: "Gatto nero", Kind: artifact.Image, MediaType: "image/png",
		Scope: "c-other", By: "agent", Size: int64(buf.Len()), SHA256: strings.Repeat("d", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	gal, err := c.appGallery()
	if err != nil {
		t.Fatal(err)
	}
	title := "Gatto nero"
	it, _, err := gal.Save(t.Context(), art, gallery.Meta{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestMediaOpenedByJudgeIsAccessibleInDetails(t *testing.T) {
	steps := []fake.Step{
		fake.Call("details", `{"kind":"media","find":"gatto"}`),
		fake.Reply(saidJSON(lookForm{Message: 1, Asked: true, Fits: []int{1}})),
		{},
		fake.Reply("ecco"),
	}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		it := catInGallery(t, h.c)
		steps[2] = fake.Call("details", saidJSON(map[string]any{"kind": "media", "id": it.ID}))
		inChat(t, call, "usa la foto del gatto nero")
		got := lastTold(h)
		if !strings.Contains(got, "Gatto nero") || strings.Contains(got, "not what they asked for") || strings.Contains(got, "did not ask for it") {
			t.Errorf("judge-opened media refused in details: %s", got)
		}
	})
}

func TestListArtifactsHereSkipsJudgeAndOffSharedEmitsWhich(t *testing.T) {
	// here: true skips the judge even when another chat's work exists in sharedFolder.
	steps := []fake.Step{fake.Call("list_artifacts", `{"here":true}`), fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, _ *serve.Server, call appCall) {
		otherLogo(t, h.c)
		inChat(t, call, "un logo nuovo")
		if n := len(h.script.Requests()); n != 2 {
			t.Errorf("list_artifacts here:true invoked judge: %d requests", n)
		}
	})

	// Off-sharedFolder artifacts with ambiguous judge must emit o.which on list_artifacts({}).
	steps2 := []fake.Step{
		fake.Call("list_artifacts", `{}`),
		fake.Reply(saidJSON(lookForm{Message: 1, Asked: true, Fits: []int{1, 2}})),
		fake.Reply("ecco"),
	}
	judged1(t, steps2, func(h *harness, _ *serve.Server, call appCall) {
		outside := t.TempDir()
		keptBy(t, h.c, filepath.Join(outside, "uno.svg"), "Logo uno", "c-other")
		keptBy(t, h.c, filepath.Join(outside, "due.svg"), "Logo due", "c-other")
		inChat(t, call, "riprendi il logo")
		got := lastTold(h)
		if !strings.Contains(got, "ask them which") {
			t.Errorf("missing ask-which note on off-sharedFolder list_artifacts: %s", got)
		}
	})
}
