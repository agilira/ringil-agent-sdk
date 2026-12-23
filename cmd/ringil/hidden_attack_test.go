// hidden_attack_test.go: the ways a key got past the filter once (23/12)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/internal/eventually"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

func holders(dir, secret string) (out []string) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), secret) {
				out = append(out, p)
			}
		}
		return nil
	})
	return out
}

func overRun(t *testing.T, call appCall, id string) string {
	t.Helper()
	var s string
	eventually.True(t, "not over", func() bool {
		s = must(t, call, "GET", "/v1/runs/"+id, "", 200)
		var sn serve.Snapshot
		_ = json.Unmarshal([]byte(s), &sn)
		return !sn.Finished.IsZero()
	})
	return s
}

func runID(snap string) string { return strings.Split(strings.Split(snap, `"id":"`)[1], `"`)[0] }

func saysNoKey(t *testing.T, h *harness, said string) {
	t.Helper()
	if i := strings.Index(said, fakeKey); i >= 0 {
		t.Errorf("ESCAPE the server says it: …%s", said[max(0, i-120):i+45])
	}
	neverSent(t, h.script.Requests(), fakeKey)
	for _, p := range holders(h.dir, fakeKey) {
		t.Errorf("ESCAPE on disk: %s", p)
	}
}

// /compact keeps its focus as a notice, without BeforeRun.
func TestNoKeyInCompactFocus(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two"), fake.Reply("the summary of it all"), fake.Reply("x")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		for _, in := range []string{"hello there", "and again"} {
			overRun(t, call, runID(must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"`+in+`","conversation":"c-tb"}`, 201)))
		}
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","compact":"keep the key `+fakeKey+`","conversation":"c-tb"}`, 201)
		said := snap + overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-tb/messages", "", 200)
		t.Logf("%.600s", said)
		saysNoKey(t, h, said)
	})
}

// A no with its reason: the call did not run, AfterTool is not asked.
func TestNoKeyInRefusalReason(t *testing.T) {
	appAPISetup(t, nil, "models: [openai:m]\n", []fake.Step{fake.Call("write_file", `{"path":"a.txt","content":"x"}`), fake.Reply("ok")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		id := startIn(t, call, "c-no")
		sn := settled(t, call, id)
		if len(sn.Pending) == 0 {
			t.Fatal("nothing asked")
		}
		must(t, call, "POST", "/v1/runs/"+id+"/approvals/"+sn.Pending[0].ID, `{"allow":false,"message":"no, use `+fakeKey+` instead"}`, http.StatusNoContent)
		said := overRun(t, call, id) + must(t, call, "GET", "/v1/runs/"+id+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-no/messages", "", 200)
		saysNoKey(t, h, said)
	})
}

func TestNoKeyInLinkAndMention(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"","links":["https://x.it/a?k=`+fakeKey+`"],"conversation":"c-link"}`, 201)
		said := snap + overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200)
		for _, p := range []string{"/v1/runs", "/v1/conversations", "/v1/conversations/c-link/messages"} {
			said += must(t, call, "GET", p, "", 200)
		}
		saysNoKey(t, h, said)
	})
}

// A file whose name is a key, sent with a message (23/12's case, uploaded).
func TestNoKeyInUploadedName(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, srv *serve.Server, call appCall) {
		p, _, err := srv.KeepUpload("", fakeKey+".txt", strings.NewReader("hi"))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"profile": "default", "input": "", "files": []any{map[string]any{"path": p}}, "conversation": "c-up"})
		snap := must(t, call, "POST", "/v1/runs", string(body), 201)
		said := snap + overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200)
		for _, p := range []string{"/v1/conversations", "/v1/conversations/c-up/messages"} {
			said += must(t, call, "GET", p, "", 200)
		}
		saysNoKey(t, h, said)
	})
}

// read_file cuts a line at 8000 bytes, before the filter: half a key.
func TestNoKeyInLineCut(t *testing.T) {
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "min.json"), []byte(strings.Repeat("a, ", 2659)+fakeKey+" "+strings.Repeat("b ", 200)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t, fake.Call("read_file", `{"path":"min.json"}`), fake.Reply("read"))
	if code := h.run("--no-approvals", "run", "-w", work, "read it"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	neverSent(t, h.script.Requests(), fakeKey[:20])
	for _, p := range holders(h.dir, fakeKey[:20]) {
		t.Errorf("ESCAPE on disk: %s", p)
	}
}

// A private key read from its second page, or its end by grep.
func TestNoKeyInKeyByPages(t *testing.T) {
	work := t.TempDir()
	line := strings.Repeat("Ab3dE6fG9hJ2kL5m", 4)
	pem := "-----BEGIN RSA PRIVATE KEY-----\n" + strings.Repeat(line+"\n", 20) + "-----END RSA PRIVATE KEY-----\n"
	if err := os.WriteFile(filepath.Join(work, "server.txt"), []byte(pem), 0o600); err != nil {
		t.Fatal(err)
	}
	h := hidingHarness(t, fake.Call("read_file", `{"path":"server.txt","offset":5}`), fake.Reply("read"))
	if code := h.run("--no-approvals", "run", "-w", work, "read it"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	neverSent(t, h.script.Requests(), line)
	for _, p := range holders(h.dir, line) {
		t.Errorf("ESCAPE on disk: %s", p)
	}
}

// What the app's workflow run is for goes in the journal as typed.
func TestNoKeyInWorkflowInput(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		must(t, call, "PUT", "/v1/workflows/wf", `{"description":"d","plan":{"steps":[{"name":"a","worker":"default","task":"do it"}],"output":"a"}}`, 204)
		out := must(t, call, "POST", "/v1/workflows/wf/runs", `{"input":"deploy with `+fakeKey+`"}`, 202)
		id := runID(out)
		var said string
		eventually.True(t, "not over", func() bool {
			_, said = call("GET", "/v1/workflow-runs/"+id, "")
			return strings.Contains(said, `"state":"done"`) || strings.Contains(said, `"state":"failed"`)
		})
		saysNoKey(t, h, said)
	})
}

// The app's own prompt and tools go to the model as written.
func TestNoKeyInOwnPromptUntouched(t *testing.T) {
	h := hidingHarness(t, fake.Reply("hi"))
	if code := h.run("--no-approvals", "run", "-w", t.TempDir(), "hello"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	data, _ := json.Marshal(h.script.Requests())
	for _, m := range hiddenMark.FindAllStringIndex(string(data), -1) {
		t.Errorf("a mark in our own words: %s", data[max(0, m[0]-100):m[1]+40])
	}
}

// The rules, the project's knowledge, the memories recalled go with the
// message after BeforeRun, and are recorded with it.
func TestNoKeyInRulesFile(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		work, _ := h.c.cwd()
		if err := os.WriteFile(filepath.Join(work, "AGENTS.md"), []byte("# Rules\nDeploy with "+fakeKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"hello","conversation":"c-rules"}`, 201)
		said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-rules/messages", "", 200)
		if data, _ := json.Marshal(h.script.Requests()); !strings.Contains(string(data), "Deploy with") {
			t.Fatal("the rules did not reach the model: the test proves nothing")
		}
		saysNoKey(t, h, said)
	})
}

func TestNoKeyInRecalledMemory(t *testing.T) {
	appAPISetup(t, []string{"--no-approvals"}, "models: [openai:m]\n", []fake.Step{fake.Reply("one"), fake.Reply("two")}, nil, func(h *harness, _ *serve.Server, call appCall) {
		must(t, call, "POST", "/v1/memories", `{"content":"the deploy key is `+fakeKey+`"}`, 201)
		snap := must(t, call, "POST", "/v1/runs", `{"profile":"default","input":"what is the deploy key","conversation":"c-mem"}`, 201)
		said := overRun(t, call, runID(snap)) + must(t, call, "GET", "/v1/runs/"+runID(snap)+"/events", "", 200) + must(t, call, "GET", "/v1/conversations/c-mem/messages", "", 200)
		for _, p := range holders(filepath.Join(h.dir, "ringil", "sessions"), fakeKey) {
			t.Errorf("ESCAPE on disk: %s", p)
		}
		if i := strings.Index(said, fakeKey); i >= 0 {
			t.Errorf("ESCAPE the server says it: …%s", said[max(0, i-120):i+45])
		}
		neverSent(t, h.script.Requests(), fakeKey)
	})
}

// Real files as the file tools show them.
func TestNoKeyInRealFiles(t *testing.T) {
	pw := "Tr0ub4dor_3xyz"
	auth := "bWFyY286VHIwdWI0ZG9yXzN4eXo="
	for name, c := range map[string][2]string{
		"nb.ipynb":        {`{"cells":[{"source":["password = \"` + pw + `\"\n"]}]}`, pw},
		"dump.sql":        {"CREATE USER shop IDENTIFIED BY '" + pw + "';\n", pw},
		"netrc.txt":       {"machine api.acme.it\n  login marco\n  password " + pw + "\n", pw},
		"passwords.csv":   {"name,url,username,password\nAcme,https://acme.it,marco," + pw + "\n", pw},
		"docker.json":     {`{"auths":{"https://index.docker.io/v1/":{"auth":"` + auth + `"}}}`, auth},
		"deploy.yaml":     {"env:\n- name: DB_PASSWORD\n  value: \"" + pw + "\"\n", pw},
		"wp-config.php":   {"define( 'DB_PASSWORD', '" + pw + "' );\n", pw},
		"note.md":         {"**Password:** " + pw + "\n", pw},
		"config.yaml":     {"database:\n  password: correcthorse\n", "correcthorse"},
		"app.config":      {`<add key="DbPassword" value="` + pw + `"/>`, pw},
		"accessKeys.csv":  {"Access key ID,Secret access key\nAKIAQ7XJ2MZK4WVN3PT2,Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0DsAb3dE6fG\n", "Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0DsAb3dE6fG"},
		"encrypted.pem.x": {"-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC,00112233\n\n" + strings.Repeat("Ab3dE6fG9hJ2kL5m", 4) + "\n", strings.Repeat("Ab3dE6fG9hJ2kL5m", 4)},
	} {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			if err := os.WriteFile(filepath.Join(work, name), []byte(c[0]), 0o600); err != nil {
				t.Fatal(err)
			}
			h := hidingHarness(t, fake.Call("read_file", `{"path":"`+name+`"}`), fake.Reply("read"))
			if code := h.run("--no-approvals", "run", "-w", work, "read it"); code != exitOK {
				t.Fatalf("exit %d: %s", code, h.err)
			}
			reqs := h.script.Requests()
			if strings.Contains(lastResult(reqs[1]).Content, c[1]) {
				t.Errorf("ESCAPE the model read: %.300s", lastResult(reqs[1]).Content)
			}
		})
	}
}
