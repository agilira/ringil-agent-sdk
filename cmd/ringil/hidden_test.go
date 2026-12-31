// hidden_test.go: no key of the person's reaches a model, a saved chat
// or a command
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"go/ast"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// Two keys no service gave, put together here so that none is in the source.
var (
	fakeKey   = "gh" + "p_" + "Ab3dE6fG9hJ2kL5mN8pQ1rS4tU7vW0xY3zA6"
	fakeOther = "Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0Ds"
)

var hiddenMark = regexp.MustCompile(`\[hidden-key:[a-z-]+:[a-z2-7]{6}\]`)

func hidingHarness(t *testing.T, steps ...fake.Step) *harness {
	t.Helper()
	h := newHarness(t, "", steps...)
	writeConfig(t, h.dir, "models: [openai:m]\n")
	env(h, map[string]string{"RINGIL_PROVIDER": "openai", "RINGIL_MODEL": "m", "OPENAI_API_KEY": "sk-secret-key", "PATH": os.Getenv("PATH")})
	return h
}

// neverSent fails when a request holds secret.
func neverSent(t *testing.T, reqs []*agent.Request, secret string) {
	t.Helper()
	for i, r := range reqs {
		if data, _ := json.Marshal(r); strings.Contains(string(data), secret) {
			t.Errorf("request %d holds the key", i)
		}
	}
}

// nowhereIn fails when a file under dir, but those of except, holds secret.
func nowhereIn(t *testing.T, dir, secret string, except ...string) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		for _, e := range except {
			if p == e {
				return nil
			}
		}
		if data, _ := os.ReadFile(p); strings.Contains(string(data), secret) { // #nosec G304 G122 -- the test's own
			t.Errorf("%s holds the key", p)
		}
		return nil
	})
}

// A file with a key is read with a mark, edited around it and at it, and
// keeps its key; the name of a file is hidden as well.
func TestKeyStaysInItsFile(t *testing.T) {
	work := t.TempDir()
	env1 := filepath.Join(work, "settings.env")
	if err := os.WriteFile(env1, []byte("NAME=shop\nGITHUB_TOKEN="+fakeKey+"\nACME_KEY="+fakeOther+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, fakeKey+".txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t, fake.Call("list_directory", `{"path":"."}`), fake.Call("read_file", `{"path":"settings.env"}`), fake.Reply("read"))
	if code := h.run("--no-approvals", "run", "-w", work, "read it"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	reqs := h.script.Requests()
	neverSent(t, reqs, fakeKey)
	neverSent(t, reqs, fakeOther)
	if got := lastResult(reqs[1]).Content; !hiddenMark.MatchString(got) || !strings.Contains(got, ".txt") {
		t.Errorf("the folder's list: %s", got)
	}
	if n := len(hiddenMark.FindAllString(lastResult(reqs[2]).Content, -1)); n != 2 {
		t.Errorf("%d marks in the file: %s", n, lastResult(reqs[2]).Content)
	}
	nowhereIn(t, h.dir, fakeKey)
}

// The mark a model writes back becomes the key in the file that has it,
// and in no other place.
func TestMarkGoesBackOnlyWhereItWas(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "a.env")
	if err := os.WriteFile(path, []byte("A=1\nGITHUB_TOKEN="+fakeKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t)
	mark, _ := h.c.filter().Text(fakeKey)
	h.script = fake.New(
		fake.Call("read_file", `{"path":"a.env"}`),
		fake.Call("edit_file", `{"path":"a.env","old_string":"GITHUB_TOKEN=`+mark+`","new_string":"GH_TOKEN=`+mark+`\nB=2"}`),
		fake.Call("write_file", `{"path":"b.env","content":"T=`+mark+`"}`),
		fake.Call("bash", `{"command":"echo '`+mark+`' > c.env"}`),
		fake.Reply("done"))
	if code := h.run("--no-approvals", "run", "-w", work, "rename it using bash"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if got := fileIn(t, path); got != "A=1\nGH_TOKEN="+fakeKey+"\nB=2\n" {
		t.Errorf("a.env: %q", got)
	}
	reqs := h.script.Requests()
	if res := lastResult(reqs[3]); !res.IsError || !strings.Contains(res.Content, "hidden from you") {
		t.Errorf("another file took the mark: %+v", res)
	}
	nowhereIn(t, work, fakeKey, path)
	neverSent(t, reqs, fakeKey)
	nowhereIn(t, h.dir, fakeKey)
}

// A key typed in the chat is hidden from the model and from the saved
// chat, and still goes in the file the person asked for.
func TestTypedKeyIsHidden(t *testing.T) {
	work := t.TempDir()
	h := hidingHarness(t)
	mark, _ := h.c.filter().Text(fakeKey)
	h.script = fake.New(fake.Call("write_file", `{"path":"x.env","content":"T=`+mark+`"}`), fake.Reply("done"))
	if code := h.run("--no-approvals", "run", "-w", work, "put "+fakeKey+" in x.env"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if got := fileIn(t, filepath.Join(work, "x.env")); got != "T="+fakeKey {
		t.Errorf("x.env: %q", got)
	}
	neverSent(t, h.script.Requests(), fakeKey)
	nowhereIn(t, h.dir, fakeKey)
}

// What one chat was given, another does not get; and only so much is kept.
func TestTypedKeysByChat(t *testing.T) {
	c := &cli{runConversation: "c-1"}
	mark, _ := c.filter().Text(fakeKey)
	c.keepTyped("it is " + fakeKey)
	if out, ok := c.reveal(mark, ""); !ok || out != fakeKey {
		t.Errorf("%q %v", out, ok)
	}
	other := &cli{hidden: c.hidden, runConversation: "c-2"}
	if _, ok := other.reveal(mark, ""); ok {
		t.Error("another chat got it")
	}
	for i := range maxTypedChats {
		c.hidden.keep(strings.Repeat("x", i+1), fakeOther)
	}
	if _, ok := c.reveal(mark, ""); ok || len(c.hidden.typed) > maxTypedChats {
		t.Errorf("kept %d chats", len(c.hidden.typed))
	}
}

// Every model's client is behind the filter: as with the guards, the code
// that makes one is known (clientSites) and says so.
func TestEveryModelIsBehindTheFilter(t *testing.T) {
	want := map[string]bool{"cli.newModel": true, "cli.embedder": true, "cli.endpointEmbedder": true}
	for _, src := range sources(t) {
		for _, d := range src.Decls {
			for name, body := range declared(d) {
				if want[name] && callsMethod(body, "filter") {
					delete(want, name)
				}
			}
		}
	}
	for name := range want {
		t.Errorf("%s makes a model outside the filter", name)
	}
}

func callsMethod(body ast.Node, name string) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
			found = true
		}
		return true
	})
	return found
}

// Through the server, as the app does: neither the chat, its title, the
// run's snapshot and events, nor any file of ringil's keeps the key.
func TestServedChatKeepsNoKey(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Call("list_directory", `{"path":"."}`), fake.Reply("done")}, nil, func(h *harness, srv *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		if err := os.WriteFile(filepath.Join(work, fakeKey+".txt"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"use `+fakeKey+` please","conversation":"c-hidden"}`, 201)
		id := strings.Split(strings.Split(snap, `"id":"`)[1], `"`)[0]
		said := snap + must(t, call, "GET", "/v1/runs/"+id+"/events", "", 200)
		for _, p := range []string{"/v1/runs/" + id, "/v1/conversations", "/v1/conversations/c-hidden/messages"} {
			said += must(t, call, "GET", p, "", 200)
		}
		if strings.Contains(said, fakeKey) {
			t.Errorf("the server says the key: %s", said)
		}
		if !strings.Contains(said, "use •••••• please") {
			t.Errorf("no title with dots: %s", said)
		}
		neverSent(t, h.script.Requests(), fakeKey)
		nowhereIn(t, h.dir, fakeKey)
	})
}

func lastResult(req *agent.Request) *agent.ToolResult {
	return req.Messages[len(req.Messages)-1].Result
}

func fileIn(t *testing.T, path string, want ...string) string {
	t.Helper()
	data, _ := os.ReadFile(path) // #nosec G304 -- the test's own file
	for _, w := range want {
		if !strings.Contains(string(data), w) {
			t.Fatalf("%s lacks %q: %s", filepath.Base(path), w, data)
		}
	}
	return string(data)
}

// A secret carried by a Notice (worker report, system note) must never be
// added to typed allowlist for reveal into arbitrary files.
func TestHideTypedIgnoresNotices(t *testing.T) {
	c := &cli{}
	msg := agent.NoticeText("task", "api_key = "+fakeKey)
	hid, err := c.hideTyped(nil)(t.Context(), msg)
	if err != nil {
		t.Fatal(err)
	}
	mark := hiddenMark.FindString(hid.Text())
	if mark == "" {
		t.Fatalf("notice secret was not masked: %q", hid.Text())
	}
	if _, ok := c.reveal("KEY="+mark, ""); ok {
		t.Fatalf("notice secret was promoted to typed and revealed into a new file")
	}
}
