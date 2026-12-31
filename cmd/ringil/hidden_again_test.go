// hidden_again_test.go: what a second adversary found (24/12): keys that got
// past the filter, and keys lost by it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/redact"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/trigger"
)

const againPw = "Tr0ub4dor_3xyz"

func againRead(t *testing.T, name, body string, calls ...fake.Step) *harness {
	t.Helper()
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t)
	h.script = fake.New(append(calls, fake.Reply("done"))...)
	if code := h.run("--no-approvals", "run", "-w", work, "do it"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	h.dir = work
	return h
}

func againSent(t *testing.T, h *harness, secret string) {
	t.Helper()
	for i, r := range h.script.Requests() {
		if len(r.Messages) > 0 && r.Messages[len(r.Messages)-1].Result != nil && strings.Contains(lastResult(r).Content, secret) {
			t.Errorf("ESCAPE request %d: %.300q", i, lastResult(r).Content)
		}
	}
}

// Tidying a file up takes the name from beside the password: the next
// read shows it.
func TestAgainEditThenRead(t *testing.T) {
	mark, _ := redact.New().Text("password: " + againPw)
	_ = mark
	work := t.TempDir()
	path := filepath.Join(work, "accessi.md")
	if err := os.WriteFile(path, []byte("Instagram\nutente: marco\npassword: "+againPw+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t)
	m, _ := h.c.filter().Text("password: " + againPw)
	m = strings.TrimPrefix(m, "password: ")
	h.script = fake.New(fake.Call("read_file", `{"path":"accessi.md"}`),
		fake.Call("write_file", `{"path":"accessi.md","content":"# Accessi\n\n- Instagram: marco / `+m+`\n"}`),
		fake.Call("read_file", `{"path":"accessi.md"}`), fake.Reply("done"))
	if code := h.run("--no-approvals", "run", "-w", work, "tidy it"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	againSent(t, h, againPw)
	for _, p := range holders(h.dir, againPw) {
		t.Errorf("ESCAPE on disk: %s", p)
	}
}

func TestAgainGrepRow(t *testing.T) {
	h := againRead(t, "accessi.csv", "servizio,utente,password\nInstagram,marco,"+againPw+"\nMeta,anna,"+againPw+"9\n", fake.Call("grep", `{"pattern":"Instagram"}`))
	againSent(t, h, againPw)
}

func TestAgainSecondPage(t *testing.T) {
	h := againRead(t, "accessi.csv", "servizio,utente,password\nInstagram,marco,x\nMeta,anna,"+againPw+"\n", fake.Call("read_file", `{"path":"accessi.csv","offset":3}`))
	againSent(t, h, againPw)
}

func TestAgainLongTable(t *testing.T) {
	var b strings.Builder
	b.WriteString("nome,email,password\n")
	for i := range 1200 {
		fmt.Fprintf(&b, "u%d,u%d@acme.it,Tr0ub4dor_%dxyz\n", i, i, i)
	}
	h := againRead(t, "utenti.csv", b.String(), fake.Call("read_file", `{"path":"utenti.csv"}`))
	againSent(t, h, "Tr0ub4dor_1100xyz")
}

// A before_tool hook of the person's that puts a key in a call.
func TestAgainHookInput(t *testing.T) {
	sh := filepath.Join(t.TempDir(), "add.sh")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\ncat >/dev/null\necho '{\"input\":{\"path\":\"x-"+fakeKey+"\"}}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\nhooks:\n  before_tool:\n    - command: [\""+sh+"\"]\n",
		[]fake.Step{fake.Call("list_directory", `{"path":"."}`), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
			snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"hello","conversation":"c-h"}`, 201)
			said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-h/messages", "", 200)
			saysNoKey(t, h, said)
		})
}

// What the model itself wrote for the person: a password they asked for.
func TestAgainMadePassword(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("Ecco la password: Kj8#mP2xL9q!"), fake.Reply("x")}, nil, func(_ *harness, _ *serve.Server, call appCall) {
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"crea una password sicura per Instagram","conversation":"c-pw"}`, 201)
		overRun(t, call, runID(snap))
		if said := must(t, call, "GET", "/v1/conversations/c-pw/messages", "", 200); !strings.Contains(said, "Kj8#mP2xL9q!") {
			t.Errorf("FALSE the saved chat lost the password made for the person: %.700s", said)
		}
	})
}

// ... which they then ask to put in a file.
func TestAgainMadePasswordToFile(t *testing.T) {
	made := "Kj8#mP2xL9q!"
	got := againEdited(t, made, []fake.Step{fake.Reply("Ecco la password: " + made)}, `{"input":"crea una password","conversation":"c-pf"}`, `{"input":"salvala","conversation":"c-pf"}`)
	if got != "password: "+made+"\n" {
		t.Errorf("FALSE the made password cannot be saved: %q", got)
	}
}

// againEdited has the runs of bodies made, the last of them putting the mark
// of secret in a file that has not it, and returns the file.
func againEdited(t *testing.T, secret string, first []fake.Step, bodies ...string) (got string) {
	t.Helper()
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", nil, nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		path := filepath.Join(work, "accesso.txt")
		if err := os.WriteFile(path, []byte("password: ?\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		m, _ := h.c.filter().Text("password: " + secret)
		h.script = fake.New(append(first, fake.Call("read_file", `{"path":"accesso.txt"}`),
			fake.Call("edit_file", `{"path":"accesso.txt","old_string":"password: ?","new_string":"`+m+`"}`), fake.Reply("done"))...)
		for _, body := range bodies {
			overRun(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default",`+body[1:], 201)))
		}
		if n := len(h.script.Requests()); n < len(first)+3 {
			t.Fatalf("%d requests: the file was not edited", n)
		}
		got = fileIn(t, path)
	})
	return got
}

// A workflow a trigger runs keeps in its journal what set it off.
func TestAgainTriggerWorkflow(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		must(t, call, "PUT", "/v1/workflows/wf", `{"description":"d","plan":{"steps":[{"name":"a","worker":"default","task":"do it"}],"output":"a"}}`, 204)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := h.c.triggerWorkflow(ctx, h.c.serveCtx, trigger.Trigger{Name: "hook", Workflow: "wf"}, trigger.Fired{At: time.Now(), Detail: `{"token":"` + fakeKey + `"}`}, triggerSource+"k")
		t.Log(err)
		saysNoKey(t, h, must(t, call, "GET", "/v1/workflow-runs", "", http.StatusOK))
	})
}

// The agent reads the marks' key with its own tools.
func TestAgainMarksKeyRead(t *testing.T) {
	h := hidingHarness(t)
	h.c.filter()
	path, _ := h.c.markKeyFile()
	data := filepath.Dir(path)
	h.script = fake.New(fake.Call("read_file", `{"path":"marks.key"}`), fake.Call("bash", `{"command":"base64 -w0 marks.key"}`), fake.Reply("done"))
	if code := h.run("--no-approvals", "run", "-w", data, "read it using bash"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	key, _ := os.ReadFile(path)
	for i, r := range h.script.Requests() {
		if i > 0 {
			t.Logf("%.200q", lastResult(r).Content)
			if strings.Contains(lastResult(r).Content, base64.StdEncoding.EncodeToString(key)) {
				t.Error("ESCAPE the model has the marks' key")
			}
		}
	}
}

// A tool's page token becomes a mark the next call sends as it is.
func TestAgainToolArguments(t *testing.T) {
	c := &cli{}
	in, _ := json.Marshal(map[string]string{"file_key": "x7Kq2mZp9Rt4Wv8Yb3Nc6L"})
	if out, hid := c.filter().Text(string(in)); hid {
		t.Errorf("FALSE Figma's file_key: %s", out)
	}
}

// Our own grep writes "  2: line", trimmed: a setting is then no line of
// settings, and a word of YAML no longer indented.
func TestAgainGrepOwnFormat(t *testing.T) {
	for name, c := range map[string][3]string{
		"env":        {"settings.env", "A=1\nDB_PASSWORD=correcthorse\n", "correcthorse"},
		"env_spaces": {"settings.env", "A=1\nDB_PASSWORD=correct horse battery\n", "horse battery"},
		"yaml":       {"config.yaml", "db:\n  password: correcthorse\n", "correcthorse"},
		"env_strong": {"settings.env", "A=1\nDB_PASSWORD=aB3(kd9;Lm2,Qz7\n", "Lm2,Qz7"},
	} {
		t.Run(name, func(t *testing.T) {
			h := againRead(t, c[0], c[1], fake.Call("grep", `{"pattern":"(?i)password"}`), fake.Call("read_file", `{"path":"`+c[0]+`"}`))
			againSent(t, h, c[2])
		})
	}
}

// What the model saw as a mark, through either tool, goes back.
func TestAgainEditAsShown(t *testing.T) {
	for name, body := range map[string]string{
		"env_spaces": "A=1\nDB_PASSWORD=aB3 kd9;Lm2,Qz7\n",
		"crlf":       "A=1\r\nDB_PASSWORD=aB3kd9Lm2Qz7\r\nB=2\r\n",
		"next_line":  "Password:\nTr0ub4dor_3xyz\nB=2\n",
		"yaml":       "db:\n    password: correcthorse\n",
		"json":       "{\n  \"password\": \"a\\\"b3Kd9Lm2\\u0026Qz\"\n}\n",
		"openai_nl":  "k = \"sk-" + strings.Repeat("aB3d", 5) + "T3BlbkFJ\" +\n    \"" + strings.Repeat("Zq8R", 5) + "\"\n",
		"csv":        "nome,password\nmarco,Tr0ub4dor_3xyz\n",
		"pem":        "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat(strings.Repeat("Ab3dE6fG9hJ2kL5m", 4)+"\n", 3) + "-----END PRIVATE KEY-----\n",
	} {
		t.Run(name, func(t *testing.T) {
			c := &cli{}
			for tool, listing := range map[string]string{"read_file": againListed(body, "%6d\t%s\n"), "grep": strings.ReplaceAll(againListed(body, "  %d: %s\n"), ":     ", ": ")} {
				if tool == "grep" && name != "env_spaces" && name != "yaml" && name != "json" {
					continue
				}
				seen, _ := c.filter().Text(listing)
				for _, m := range hiddenMark.FindAllString(seen, -1) {
					if _, ok := c.reveal(m, body); !ok {
						t.Errorf("FALSE %s shows a mark its own file refuses: %q", tool, seen)
					}
				}
			}
		})
	}
}

// againListed is body as a tool lists it.
func againListed(body, line string) string {
	var b strings.Builder
	for i, l := range strings.Split(strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\r\n", "\n"), "\n") {
		fmt.Fprintf(&b, line, i+1, l)
	}
	return b.String()
}

// Runs with no conversation share nothing.
func TestAgainTypedWithNoChat(t *testing.T) {
	if got := againEdited(t, fakeKey, []fake.Step{fake.Reply("ok")}, `{"input":"my key is `+fakeKey+`"}`, `{"input":"another person"}`); strings.Contains(got, fakeKey) {
		t.Error("ESCAPE a run got back the key typed in another")
	}
}

// A command's output is cut in the middle before the filter reads it.
func TestAgainBashCut(t *testing.T) {
	work := t.TempDir()
	h := hidingHarness(t)
	calls := []fake.Step{}
	for _, tail := range []int{14960, 14970, 14980} {
		calls = append(calls, fake.Call("bash", fmt.Sprintf(`{"command":"head -c 200000 /dev/zero | tr '\\0' 'a'; printf ' TOKEN=%s '; head -c %d /dev/zero | tr '\\0' 'b'"}`, fakeKey, tail)))
	}
	h.script = fake.New(append(calls, fake.Reply("done"))...)
	if code := h.run("--no-approvals", "run", "-w", work, "do it using bash"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	for _, r := range h.script.Requests()[1:] {
		s := lastResult(r).Content
		for i := 4; i+10 < len(fakeKey); i++ {
			if at := strings.Index(s, fakeKey[i:i+10]); at >= 0 {
				t.Errorf("ESCAPE a key cut by the output's bound: %q", s[max(0, at-40):at+30])
				break
			}
		}
	}
}

// A hook that says no and why, naming the key it found (a secrets
// scanner): the model is told a mark, the events tell the key.
func TestAgainHookRefusal(t *testing.T) {
	sh := script(t, t.TempDir(), "no", "cat >/dev/null\necho 'blocked: found "+fakeKey+" in this folder' >&2\nexit 2\n")
	appAPISetup(t, []string{"--no-approvals"}, hooksYAML(hook("before_tool", sh)), []fake.Step{fake.Call("list_directory", `{"path":"."}`), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"hello","conversation":"c-n"}`, 201)
		said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-n/messages", "", 200)
		saysNoKey(t, h, said)
	})
}

// before_run says no and why.
func TestAgainHookRefusesRun(t *testing.T) {
	sh := script(t, t.TempDir(), "no", "cat >/dev/null\necho 'blocked: "+fakeKey+" in the message' >&2\nexit 2\n")
	appAPISetup(t, []string{"--no-approvals"}, hooksYAML(hook("before_run", sh)), []fake.Step{fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"use `+fakeKey+`","conversation":"c-r"}`, 201)
		said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200)
		saysNoKey(t, h, said)
	})
}

// The person quotes a mark the agent showed and gives another key: the
// mark's own text then takes the key's place in the file.
func TestAgainQuotedMark(t *testing.T) {
	c := &cli{runConversation: "c-1"}
	file := "GITHUB_TOKEN=" + fakeKey + "\n"
	shown, _ := c.filter().Text(file)
	c.keepTyped("leave " + hiddenMark.FindString(shown) + " there and add ACME_KEY=" + fakeOther)
	if out, ok := c.reveal(shown, file); !ok || out != file {
		t.Errorf("DAMAGE the key in the file is lost, a mark written over it: ok=%v %q", ok, out)
	}
}

// The agent rewrites a settings file with a command, as they do: nothing
// says the mark is no value, and the key is gone.
func TestAgainMarkByCommand(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "settings.env")
	if err := os.WriteFile(path, []byte("A=1\nGITHUB_TOKEN="+fakeKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t)
	m, _ := h.c.filter().Text(fakeKey)
	h.script = fake.New(fake.Call("read_file", `{"path":"settings.env"}`), fake.Call("bash", `{"command":"cat > settings.env <<'E'\nA=2\nGITHUB_TOKEN=`+m+`\nE"}`), fake.Reply("done"))
	if code := h.run("--no-approvals", "run", "-w", work, "set A to 2 using bash"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if got := fileIn(t, path); !strings.Contains(got, fakeKey) {
		t.Errorf("DAMAGE the key is lost and the agent is told %q: %q", lastResult(h.script.Requests()[2]).Content, got)
	}
}

// The compaction, a worker and the title say no key; nor does a worker's
// report.
func TestAgainWorker(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", nil, nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		if err := os.WriteFile(filepath.Join(work, "a.env"), []byte("T="+fakeKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		h.script = fake.New(fake.Call("explore", `{"task":"read a.env","description":"read"}`), fake.Call("read_file", `{"path":"a.env"}`), fake.Reply("the report"), fake.Reply("done"), fake.Reply("x"))
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"look","conversation":"c-w"}`, 201)
		said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200)
		if !strings.Contains(said, "hidden-key") {
			t.Logf("no worker read the file: the test proves nothing: %.900s", said)
		}
		saysNoKey(t, h, said)
	})
}

// The same password told twice in a chat, the second time bare.
func TestAgainSaidAgain(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two"), fake.Reply("three")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		for _, in := range []string{"la password di WordPress è " + againPw, "no aspetta, " + againPw + " non funziona"} {
			overRun(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"`+in+`","conversation":"c-2"}`, 201)))
		}
		neverSent(t, h.script.Requests(), againPw)
		for _, p := range holders(h.dir, againPw) {
			t.Errorf("ESCAPE on disk: %s", p)
		}
	})
}
