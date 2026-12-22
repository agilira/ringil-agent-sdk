// tools_test.go: the skill tools, scripts in the real sandbox
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

func call(t *testing.T, tools []agent.Tool, name string, in any) (string, error) {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Spec().Name == name {
			out, err := tool.Call(bg, raw)
			return out.Content, err
		}
	}
	t.Fatalf("no tool %s", name)
	return "", nil
}

func TestLoadAndReadTools(t *testing.T) {
	c, _ := installed(t)
	if got := len(Tools(c, Options{NoScripts: true})); got != 2 {
		t.Fatalf("with NoScripts there is no run_skill_script: %d tools", got)
	}
	tools := Tools(c, Options{})
	if _, err := sandbox.Posix(); err == nil && len(tools) != 3 {
		t.Fatalf("this system's sandbox runs the scripts by default: %d tools", len(tools))
	}
	out, err := call(t, tools, "load_skill", map[string]string{"name": "review"})
	if err != nil || !strings.Contains(out, "# Review") || !strings.Contains(out, "scripts/stats.py") {
		t.Fatalf("load %q %v", out, err)
	}
	if _, err := call(t, tools, "load_skill", map[string]string{"name": "nope"}); !strings.Contains(agent.ModelMessage(err), "No skill named nope") {
		t.Fatalf("unknown: %v", err)
	}
}

func testSandbox(t *testing.T) sandbox.Sandbox {
	t.Helper()
	sb, err := sandbox.Posix()
	if err != nil {
		if os.Getenv("RINGIL_REQUIRE_SANDBOX") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	return sb
}

func TestRunScript(t *testing.T) {
	c, _ := installed(t)
	tools := Tools(c, Options{Sandbox: testSandbox(t)})
	out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/stats.py", Args: []string{"-v"}, Stdin: "uno due tre"})
	if err != nil || strings.TrimSpace(out) != "3 words ['-v']" {
		t.Fatalf("run %q %v: %s", out, err, agent.ModelMessage(err))
	}
	// 18/11: by its name alone, as Qwen 3B asked for it.
	if out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "stats.py", Stdin: "a b"}); err != nil || strings.TrimSpace(out) != "2 words []" {
		t.Fatalf("by name %q %v", out, err)
	}
	for _, bad := range []string{"SKILL.md", "reference/style.md", "style.md", "scripts/../SKILL.md", "missing.py"} {
		if _, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: bad}); err == nil {
			t.Errorf("%s ran", bad)
		}
	}
}

func TestScriptTimeoutAndOutputCap(t *testing.T) {
	src := newSkill(t, map[string]string{
		"SKILL.md":         reviewSkill,
		"scripts/loop.sh":  "while :; do :; done\n",
		"scripts/noise.sh": "head -c 100000 /dev/zero | tr '\\0' x\n",
	})
	cat := t.TempDir()
	if _, err := Install(bg, src, cat); err != nil {
		t.Fatal(err)
	}
	c, err := Open(cat)
	if err != nil {
		t.Fatal(err)
	}
	tools := Tools(c, Options{Sandbox: testSandbox(t), Timeout: time.Second, MaxOutput: 1000})
	start := time.Now()
	if _, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/loop.sh"}); !errors.HasCode(err, ErrScript) || time.Since(start) > 10*time.Second {
		t.Fatalf("loop: %v after %v", err, time.Since(start))
	}
	out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/noise.sh"})
	if err != nil || !strings.HasSuffix(out, "[99000 more bytes of output not shown]") {
		t.Fatalf("noise %d %v", len(out), err)
	}
}

// fakePython is a Python that says how it was run, and whether its own
// folder can be written.
func fakePython(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "bin", "python3.14")
	if err := os.Mkdir(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho ours $1 $2; touch \"$(dirname \"$0\")/x\" 2>/dev/null && echo written; true\n"), 0o700); err != nil { // #nosec G306 -- run by the test
		t.Fatal(err)
	}
	if err := os.Symlink("python3.14", filepath.Join(filepath.Dir(exe), "python3")); err != nil {
		t.Fatal(err)
	}
	return exe
}

// The host's own Python runs the scripts, a shell script's python3 too; one
// not there yet stops the scripts that need it, never the others, and never
// leaves them the system's.
func TestTheHostsOwnPython(t *testing.T) {
	c := skillOf(t, map[string]string{
		"SKILL.md":         reviewSkill,
		"scripts/a.py":     "print('of the system')\n",
		"scripts/call.sh":  "python3 inner.py\n",
		"scripts/plain.sh": "echo plain\n",
	})
	exe, box := fakePython(t), testSandbox(t)
	for _, tc := range []struct {
		script     string
		there      bool
		need       bool
		want, fail string
	}{
		{"scripts/a.py", true, true, "ours -B -s", ""},
		{"scripts/call.sh", true, true, "ours inner.py", ""},
		{"scripts/plain.sh", true, false, "plain", ""},
		{"scripts/a.py", false, true, "", "no network"},
		{"scripts/call.sh", false, true, "", "no network"},
		{"scripts/plain.sh", false, false, "plain", ""},
	} {
		tools := Tools(c, Options{Sandbox: box, NoOutput: true, Python: func(_ context.Context, need bool) (string, error) {
			if need != tc.need {
				t.Errorf("%s: need %v", tc.script, need)
			}
			if tc.there {
				return exe, nil
			}
			return "", errors.New(ErrIO, "no network")
		}})
		out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: tc.script})
		if strings.TrimSpace(out) != tc.want || (err != nil) != (tc.fail != "") || !strings.Contains(agent.ModelMessage(err), tc.fail) {
			t.Errorf("%s, there %v: %q %v", tc.script, tc.there, out, err)
		}
	}
}

// Regression: Python bytecode/user-site env defaults apply to shell scripts,
// Options.Python overrides Runtimes["python3"], and duplicate Python mount
// targets do not fail sandbox validation.
func TestPythonEnvPrecedenceAndUniqueMounts(t *testing.T) {
	c := skillOf(t, map[string]string{
		"SKILL.md":       reviewSkill,
		"scripts/a.py":   "print('ok')\n",
		"scripts/env.sh": "echo $PYTHONDONTWRITEBYTECODE:$PYTHONNOUSERSITE\n",
	})
	exe, box := fakePython(t), testSandbox(t)
	pyRoot := filepath.Dir(filepath.Dir(exe))
	tools := Tools(c, Options{
		Sandbox:  box,
		NoOutput: true,
		Mounts:   []sandbox.Mount{{Source: pyRoot}},
		Runtimes: map[string]string{"python3": "/nonexistent/python3"},
		Python:   func(context.Context, bool) (string, error) { return exe, nil },
	})
	if out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/env.sh"}); err != nil || strings.TrimSpace(out) != "1:1" {
		t.Fatalf("env.sh: %q %v", out, err)
	}
	if out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/a.py"}); err != nil || !strings.HasPrefix(strings.TrimSpace(out), "ours -B -s") {
		t.Fatalf("a.py: %q %v", out, err)
	}
}

// Regression: merging a lowercase pythonpath key into PYTHONPATH leaves a
// single entry so Windows validateEnv never rejects it as a duplicate.
func TestPrependEnvPathCaseInsensitive(t *testing.T) {
	env := map[string]string{"pythonpath": "/old"}
	prependEnvPath(env, "PYTHONPATH", "/pydir")
	if len(env) != 1 || env["PYTHONPATH"] != "/pydir"+string(os.PathListSeparator)+"/old" {
		t.Fatalf("unexpected env: %#v", env)
	}
}

// skillOf is a catalog of the one skill of files.
func skillOf(t *testing.T, files map[string]string) *Catalog {
	t.Helper()
	dir := t.TempDir()
	if _, err := Install(bg, newSkill(t, files), dir); err != nil {
		t.Fatal(err)
	}
	c, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInterpreterChoice(t *testing.T) {
	cases := []struct{ script, data, want string }{
		{"a.py", "", "python3 -B -s"},
		{"tool", "#!/usr/bin/env python3\n", "python3 -B -s"},
		{"tool", "#!/usr/local/bin/python3\n", "python3 -B -s"},
		{"tool", "#!/usr/bin/python\n", "python3 -B -s"},
		{"tool", "#!/usr/bin/env python3.12\n", "python3 -B -s"},
		{"tool", "#!/usr/bin/env -S node --no-warnings\n", "node"},
		{"tool", "#!/bin/zsh -f\n", "zsh -f"},
		{"x.js", "", "node"},
		{"README", "plain text", ""},
		{"tool", "#!/usr/bin/env\n", ""},
	}
	for _, c := range cases {
		argv, ok := interpreter(c.script, []byte(c.data))
		if got := strings.Join(argv, " "); got != c.want || ok != (c.want != "") {
			t.Errorf("%s %q: %q %v", c.script, c.data, got, ok)
		}
	}
}

// Scripts anywhere in the skill, found by #!, with libraries from Env.
func TestShebangScriptAnywhereWithEnv(t *testing.T) {
	lib := t.TempDir()
	if err := os.WriteFile(lib+"/helper.py", []byte("GREETING = 'ciao'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := newSkill(t, map[string]string{
		"SKILL.md":  reviewSkill,
		"bin/greet": "#!/usr/bin/env python3\nimport helper\nprint(helper.GREETING)\n",
	})
	cat := t.TempDir()
	if _, err := Install(bg, src, cat); err != nil {
		t.Fatal(err)
	}
	c, err := Open(cat)
	if err != nil {
		t.Fatal(err)
	}
	tools := Tools(c, Options{Sandbox: testSandbox(t), Mounts: []sandbox.Mount{{Source: lib}}, Env: map[string]string{"PYTHONPATH": lib}})
	out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "bin/greet"})
	if err != nil || strings.TrimSpace(out) != "ciao" {
		t.Fatalf("greet %q %v: %s", out, err, agent.ModelMessage(err))
	}
}

func TestScriptFilesAreDelivered(t *testing.T) {
	src := newSkill(t, map[string]string{
		"SKILL.md": reviewSkill,
		"scripts/out.sh": "echo nuovo > out.txt; mkdir -p sub .git/x; echo b > sub/b.txt; echo pwn > .git/x/config; echo k > .env; " +
			"touch \"$(printf 'a\\nb')\"; ln -s /etc/passwd link; mkdir locked; echo l > locked/f; chmod 000 locked; echo fatto; exit ${1:-0}\n",
	})
	cat := t.TempDir()
	if _, err := Install(bg, src, cat); err != nil {
		t.Fatal(err)
	}
	c, err := Open(cat)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	tools := Tools(c, Options{Sandbox: testSandbox(t), Output: dest, Runtimes: map[string]string{"bash": "/bin/bash"}})
	out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/out.sh"})
	if err != nil || !strings.Contains(out, `"out.txt" "sub/b.txt"`) || !strings.Contains(out, "entries not saved") {
		t.Fatalf("run %q %v: %s", out, err, agent.ModelMessage(err))
	}
	checkDelivered(t, dest)
	// A failing script still hands over what it made, in a new folder.
	_, err = call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/out.sh", Args: []string{"3"}})
	if msg := agent.ModelMessage(err); !strings.Contains(msg, "Files saved in") {
		t.Fatalf("failed run: %q", msg)
	}
}

// Audit 18/11: files went straight into the start directory, .git included.
func checkDelivered(t *testing.T, dest string) {
	t.Helper()
	runs, err := os.ReadDir(dest)
	if err != nil || len(runs) != 1 || !strings.HasPrefix(runs[0].Name(), "review-") {
		t.Fatalf("output folder %v %v", runs, err)
	}
	var got []string
	walkErr := filepath.WalkDir(filepath.Join(dest, runs[0].Name()), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			got = append(got, d.Name())
		}
		return err
	})
	if walkErr != nil || strings.Join(got, ",") != "f,out.txt,b.txt" {
		t.Fatalf("delivered %v %v", got, walkErr)
	}
}

// Audit 18/11: a locked working directory, empty folders, a full output folder.
func TestDeliveryEdgeCases(t *testing.T) {
	src := newSkill(t, map[string]string{
		"SKILL.md":        reviewSkill,
		"scripts/lock.sh": "echo 1 > f; chmod 000 f; chmod 000 \"$OUTPUT_DIR\"\n",
		"scripts/dots.sh": "echo k > .env\n",
		"scripts/big.sh":  "head -c 3000 /dev/zero > big\n",
	})
	cat := t.TempDir()
	if _, err := Install(bg, src, cat); err != nil {
		t.Fatal(err)
	}
	c, err := Open(cat)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	tools := Tools(c, Options{Sandbox: testSandbox(t), Output: dest, OutputQuota: 4000})
	if out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/lock.sh"}); err != nil || !strings.Contains(out, `"f"`) {
		t.Fatalf("locked work dir: %q %v", out, err)
	}
	if out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/dots.sh"}); err != nil || strings.Contains(out, "Files saved") {
		t.Fatalf("hidden only: %q %v", out, err)
	}
	if runs, _ := os.ReadDir(dest); len(runs) != 1 {
		t.Fatalf("empty folder left: %v", runs)
	}
	checkQuota(t, tools)
}

// The quota leaves room for one 3000-byte file, not two.
func checkQuota(t *testing.T, tools []agent.Tool) {
	t.Helper()
	if _, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/big.sh"}); err != nil {
		t.Fatalf("first big: %v", err)
	}
	out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "scripts/big.sh"})
	if err != nil || strings.Contains(out, "Files saved") || !strings.Contains(out, "entries not saved") {
		t.Fatalf("quota not enforced: %q %v", out, err)
	}
}

type oneName struct{}

func (oneName) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
}

// A script reaches a domain the user allows, asked about once, and no
// other: the model is told which. With no Proxy it reaches nothing.
func TestScriptsReachTheAllowedNetwork(t *testing.T) {
	box := testSandbox(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "through") }))
	defer srv.Close()
	port := netip.MustParseAddrPort(srv.Listener.Addr().String()).Port()
	c := skillOf(t, map[string]string{"SKILL.md": reviewSkill, "scripts/get.py": `import sys, urllib.request
try:
    print(urllib.request.urlopen(sys.argv[1], timeout=10).read().decode())
except Exception as e:
    print("failed")
`})
	var asked []string
	proxy, err := egress.New(egress.Config{Ports: []int{int(port)}, Private: true, Resolver: oneName{}, Ask: func(_ context.Context, host string) (bool, error) {
		asked = append(asked, host)
		return host == "yes.test", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		proxy      *egress.Proxy
		host, want string
	}{
		{proxy, "yes.test", "through"},
		{proxy, "yes.test", "through"},
		{proxy, "no.test", "failed\n\n[Sandbox: the network refused: the user did not allow the domain no.test.]"},
		{nil, "yes.test", "failed"},
	} {
		tools := Tools(c, Options{Sandbox: box, NoOutput: true, Proxy: tc.proxy})
		out, err := call(t, tools, "run_skill_script", runIn{Skill: "review", Script: "get.py", Args: []string{fmt.Sprintf("http://%s:%d/", tc.host, port)}})
		if err != nil || strings.TrimSpace(out) != tc.want {
			t.Errorf("%s: %q %v", tc.host, out, err)
		}
	}
	if !slices.Equal(asked, []string{"yes.test", "no.test"}) {
		t.Errorf("asked %q", asked)
	}
}
