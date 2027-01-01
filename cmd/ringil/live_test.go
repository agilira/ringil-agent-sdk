// live_test.go: a skill's script against the real internet
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build live

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/component"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/skills"
)

// TestLiveSkillOverHTTPS: ringil's own Python, downloaded as for a user,
// finds in the sandbox the system's certificate authorities.
func TestLiveSkillOverHTTPS(t *testing.T) {
	box, err := sandbox.New()
	if err != nil {
		t.Fatal(err)
	}
	c := newHarness(t, "").c
	c.newSandbox = func() (sandbox.Sandbox, error) { return box, nil }
	c.components = ownComponents(c.dataDir)
	if c.network, err = egress.New(egress.Config{Allow: []string{"example.com", "letsencrypt.org"}}); err != nil {
		t.Fatal(err)
	}
	cat := sitesSkill(t)
	opts := c.skillOptions()
	opts.NoOutput = true
	input, _ := json.Marshal(map[string]any{"skill": "sites", "script": "get.py", "args": []string{"https://example.com/", "https://letsencrypt.org/"}})
	for _, tool := range skills.Tools(cat, opts) {
		if tool.Spec().Name != "run_skill_script" {
			continue
		}
		out, err := tool.Call(t.Context(), input)
		if err != nil || strings.TrimSpace(strings.ReplaceAll(out.Content, "\r", "")) != "200\n200" {
			t.Fatalf("%q %s", out.Content, agent.ModelMessage(err))
		}
		return
	}
	t.Fatal("no run_skill_script")
}

// TestLivePythonOnTheBench: commands have Ringil's Python with its
// libraries, in the sandbox of this system and with no network: each of them
// does its work (components/python/check.py). RINGIL_PYTHON_ARCHIVE is one to
// try before it is published.
func TestLivePythonOnTheBench(t *testing.T) {
	c := newHarness(t, "").c
	withOwnPython(t, c)
	b, err := c.newBench(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.close() })
	writeTexts(t, b.dir, map[string]string{"check.py": textAt(t, filepath.Join("..", "..", "components", "python", "check.py"))})
	for range 2 { // what a command costs before it does anything
		start := time.Now()
		_, err := b.bash.Call(t.Context(), json.RawMessage(`{"command":"echo"}`))
		t.Log("an empty command:", time.Since(start), err)
	}
	for range 2 { // the second time as the first
		out, err := b.bash.Call(t.Context(), json.RawMessage(`{"command":"python3 check.py","timeout":300}`))
		t.Log(out.Content)
		if err != nil || strings.Count(out.Content, "ok ") != 4 || strings.Contains(out.Content, "Failed to find") {
			t.Fatalf("%q %v", out.Content, err)
		}
	}
}

// TestLivePythonDoesAJob: the job "data" from its opening to the file in the
// user's folder, whose paths are in the code as they are on this system.
func TestLivePythonDoesAJob(t *testing.T) {
	_, dir, said := jobOn(t, withOwnPython, map[string]string{"vendite.csv": "mese;euro\ngen;10\nfeb;20\n"}, func(dir string) []fake.Step {
		at, _ := json.Marshal(filepath.Join(dir, "vendite.csv")) // as Python writes it too
		return []fake.Step{
			fake.Call(openTerminalTool, `{"job":"data"}`),
			pythonStep("import pandas as pd\nv = pd.read_csv(" + string(at) + ", sep=';')\nint(v.euro.sum())"),
			pythonStep("import matplotlib.pyplot as plt\nplt.bar(v.mese, v.euro)\nplt.savefig(r'" + filepath.Join(dir, "vendite.png") + "')"),
			pythonStep("v.to_csv('tmp/righe.csv', index=False)\nv.to_excel('di-python.xlsx')\nimport os\nprint(os.getcwd())"),
			pythonStep("w = pd.ExcelWriter('aperto.xlsx', engine='xlsxwriter')\nv.to_excel(w, sheet_name='V')\ng = w.book.add_chart({'type': 'column'}); g.add_series({'values': '=V!$C$2:$C$3'})\nw.sheets['V'].insert_chart('E2', g)\nos.chdir('tmp')"),
			pythonStep("w.close()\nrepr(os.getcwd())"),
			fake.Call(writeSheetTool, `{"path":"vendite.xlsx","sheets":[{"name":"Vendite","columns":[{"name":"mese"},{"name":"euro","format":"euro"}],"rows_from":"tmp/righe.csv"}]}`),
		}
	})
	t.Log(strings.Join(said, "\n--\n"))
	wantIn(t, said[1], "30")
	wantIn(t, said[2], "Charts drawn: 1")
	wantIn(t, said[3], pathsec.Real(dir))
	wantIn(t, said[3], "rows_from")
	wantIn(t, said[4], "folder yet: aperto.xlsx")
	if strings.Contains(said[5], "bench") {
		t.Errorf("the bench is told: %q", said[5])
	}
	for _, name := range []string{"vendite.png", "vendite.xlsx", "aperto.xlsx"} {
		if stampAt(filepath.Join(dir, name)).size == 0 {
			t.Errorf("no %s in the user's folder", name)
		}
	}
}

// withOwnPython gives c Ringil's Python, in the sandbox of this system.
func withOwnPython(t *testing.T, c *cli) {
	t.Helper()
	box, err := sandbox.New()
	if err != nil {
		t.Fatal(err)
	}
	c.newSandbox = func() (sandbox.Sandbox, error) { return box, nil }
	c.components = ownComponents(c.dataDir)
	if at := os.Getenv("RINGIL_PYTHON_ARCHIVE"); at != "" {
		c.components = archived(t, c, at)
	}
}

// archived is Ringil's Python from the archive at path, fetched as from its
// release.
func archived(t *testing.T, c *cli, path string) *components {
	t.Helper()
	body, err := os.ReadFile(path) // #nosec G304 -- who runs the test says it
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(srv.Close)
	tree, err := component.TreeOf(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	exe := "python/bin/python3.14"
	if runtime.GOOS == "windows" {
		exe = "python/python.exe"
	}
	sum := sha256.Sum256(body)
	return newComponents(c.dataDir, &component.Store{Client: srv.Client()}, component.Component{Name: "python", Version: "try", Files: map[string]component.File{
		component.Platform(): {URL: srv.URL + "/python.tar.gz", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body)), Exe: exe, Tree: tree}}})
}

// sitesSkill is a catalog of one skill, whose script says each site's
// status.
func sitesSkill(t *testing.T) *skills.Catalog {
	t.Helper()
	src, dir := filepath.Join(t.TempDir(), "sites"), t.TempDir()
	for name, text := range map[string]string{
		"SKILL.md":       "---\nname: sites\ndescription: Visit sites. Use when asked to.\n---\n# Sites\n",
		"scripts/get.py": "import sys, urllib.request\nfor u in sys.argv[1:]: print(urllib.request.urlopen(u, timeout=20).status)\n",
	} {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := skills.Install(t.Context(), src, dir); err != nil {
		t.Fatal(err)
	}
	cat, err := skills.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}
