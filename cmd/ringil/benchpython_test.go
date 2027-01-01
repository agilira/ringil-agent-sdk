// benchpython_test.go: data and Office files are worked on in Ringil's Python
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/component"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/tools/files"
	"github.com/agilira/ringil-agent-sdk/tools/python"
)

// withPython has the system's own Python in the place of Ringil's, as a
// component that calls it: on Linux, where the sandbox sees it. Ringil's own is
// tried on every system by TestLivePythonOnTheBench.
func withPython(t *testing.T, c *cli) {
	t.Helper()
	pythonBy(t, c, "exec /usr/bin/python3 \"$@\"")
}

// pythonBy is withPython with a program that is that line of the shell.
func pythonBy(t *testing.T, c *cli, line string) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil || runtime.GOOS != "linux" {
		t.Skip("no python3 that the sandbox sees")
	}
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	body := []byte("#!/bin/sh\n" + line + "\n")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(srv.Close)
	sum, data := sha256.Sum256(body), t.TempDir()
	c.newSandbox = sandbox.Posix
	c.components = newComponents(func() (string, error) { return data, nil }, &component.Store{Client: srv.Client()},
		component.Component{Name: "python", Version: "1", Files: map[string]component.File{
			component.Platform(): {URL: srv.URL + "/python", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}}})
}

func pythonStep(code string) fake.Step {
	in, _ := json.Marshal(runPythonIn{Code: code})
	return fake.Call(runPythonTool, string(in))
}

// pythonOn runs the steps on a folder of those files, and answers what each
// was told.
func pythonOn(t *testing.T, texts map[string]string, steps ...fake.Step) (h *harness, dir string, said []string) {
	t.Helper()
	return jobOn(t, withPython, texts, func(string) []fake.Step { return steps })
}

// jobOn is pythonOn with the Python ready gives, and steps that know the
// folder.
func jobOn(t *testing.T, ready func(*testing.T, *cli), texts map[string]string, steps func(dir string) []fake.Step) (h *harness, dir string, said []string) {
	t.Helper()
	dir = t.TempDir()
	writeTexts(t, dir, texts)
	h = newHarness(t, "", append(steps(dir), fake.Reply("ok"))...)
	ready(t, h.c)
	if code := h.run("--no-approvals", "run", "-w", dir, "Fammi i conti delle vendite"); code != exitOK {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	for _, r := range h.script.Requests()[1:] {
		for _, m := range slices.Backward(r.Messages) {
			if m.Result != nil {
				said = append(said, m.Result.Content)
				break
			}
		}
	}
	return h, dir, said
}

// What one call reads is there at the next, a result goes in the user's folder,
// and the paths told are the user's.
func TestDataIsWorkedOnInPython(t *testing.T) {
	h, dir, said := pythonOn(t, map[string]string{"vendite.csv": "mese,euro\ngen,10\nfeb,20\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("import csv\nrighe = list(csv.DictReader(open('vendite.csv')))\nlen(righe)"),
		pythonStep("open('tmp/prova', 'w').close()\ntot = sum(int(r['euro']) for r in righe)\nopen('totale.txt', 'w').write(str(tot))\nimport os\nprint(os.getcwd(), tot)"),
		bashStep("echo no"),
		pythonStep("1/0"),
	)
	wantIn(t, said[0], "call "+runPythonTool)
	if strings.Contains(said[0], "call bash") {
		t.Errorf("%q", said[0])
	}
	wantIn(t, said[1], "2")
	wantIn(t, said[2], pathsec.Real(dir)+" 30")
	wantIn(t, said[2], "Put in the user's folder: totale.txt")
	wantIn(t, said[3], "call "+runPythonTool)
	wantIn(t, said[4], "ZeroDivisionError")
	if got := textAt(t, filepath.Join(dir, "totale.txt")); got != "30" {
		t.Errorf("%q", got)
	}
	reqs := h.script.Requests()
	if givenIn(reqs[0]) != "" || givenIn(reqs[1]) != runPythonTool {
		t.Errorf("before the job is open %q, and after %q", givenIn(reqs[0]), givenIn(reqs[1]))
	}
}

// givenIn are the tools of behind that a request gives.
func givenIn(r *agent.Request) string {
	var out []string
	for _, s := range r.Tools {
		if slices.Contains(behind, s.Name) {
			out = append(out, s.Name)
		}
	}
	return strings.Join(out, " ")
}

// What Python works out goes in a workbook by our own library: one it makes by
// itself is not the user's, and write_sheet takes its rows from the bench.
func TestPythonWorksOutAndOurLibraryWrites(t *testing.T) {
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("import zipfile\nwith zipfile.ZipFile('conti.xlsx', 'w') as z: z.writestr('xl/workbook.xml', 'x'); z.writestr('xl/charts/chart1.xml', 'x'); z.writestr('docProps/core.xml', '<c xmlns:d=\"d\"><d:created>2099-01-01T00:00:00Z</d:created></c>')\nwith open('tmp/righe.csv', 'w') as f: f.write('Nome,Euro\\n' + ''.join(f'Cliente {i},{i}.5\\n' for i in range(600)))"),
		fake.Call(writeSheetTool, `{"path":"clienti.xlsx","sheets":[{"name":"Clienti","columns":[{"name":"Nome"},{"name":"Euro","format":"euro"}],"rows_from":"tmp/righe.csv","totals":[["Totale","=SUM(B{first}:B{last})"]]}]}`),
	)
	wantIn(t, said[1], "conti.xlsx: a workbook is made with write_sheet")
	wantIn(t, said[2], "Created clienti.xlsx")
	if strings.Contains(said[2], "bench") || strings.Join(entriesOf(t, dir), " ") != "a.csv clienti.xlsx" {
		t.Errorf("%q\n%q", entriesOf(t, dir), said)
	}
	data, err := os.ReadFile(filepath.Join(dir, "clienti.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := document.Read(bytes.NewReader(data), int64(len(data)), "clienti.xlsx", document.Limits{})
	if err != nil || !strings.Contains(doc.Text, "Cliente 599") || !strings.Contains(doc.Text, "180000") {
		t.Errorf("%v %.200q", err, doc.Text[max(0, len(doc.Text)-200):])
	}
}

// write_sheet takes the rows Python wrote, under the name of a file of the user's
// or in a folder tmp of theirs, and with the accents of another encoding.
func TestRowsAreThoseJustWritten(t *testing.T) {
	_, dir, said := pythonOn(t, map[string]string{"vendite.csv": "Nome,Euro\nvecchio,1\n", "tmp/righe.csv": "Nome,Euro\nvecchio,1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("for p in ['vendite.csv', 'tmp/righe.csv']:\n  with open(p, 'w', encoding='cp1252') as f: f.write('Nome,Euro\\nNiccolò Rossi di Forlì,999\\n')"),
		fake.Call(writeSheetTool, `{"path":"a.xlsx","sheets":[{"name":"A","columns":[{"name":"Nome"},{"name":"Euro"}],"rows_from":"vendite.csv"}]}`),
		fake.Call(writeSheetTool, `{"path":"b.xlsx","sheets":[{"name":"B","columns":[{"name":"Nome"},{"name":"Euro"}],"rows_from":"tmp/righe.csv"}]}`),
	)
	for _, s := range said[2:4] {
		if !strings.Contains(s, "Niccolò") || strings.Contains(s, "vecchio") {
			t.Errorf("%q\n%q", s, said[1])
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "vendite.csv")); !strings.Contains(string(got), "vecchio") {
		t.Errorf("the user's: %q", got)
	}
}

// A workbook that comes from one there was is the user's, and one delivered
// does not go when its new name is not.
func TestBooksFromOthersAreDelivered(t *testing.T) {
	const book = `def libro(p, giorno):
  import zipfile
  with zipfile.ZipFile(p, 'w') as z: z.writestr('xl/workbook.xml', 'x'); z.writestr('docProps/core.xml', '<c xmlns:d="d"><d:created>' + giorno + 'T00:00:00Z</d:created></c>')
`
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep(book+"libro('gennaio.xlsx', '2020-01-01')"),
		pythonStep("import os; os.rename('gennaio.xlsx', 'febbraio.xlsx')"),
		pythonStep("os.rename('febbraio.xlsx', 'marzo.xlsx'); libro('nuovo.xlsx', '2099-01-01')"),
	)
	wantIn(t, said[1], "Put in the user's folder: gennaio.xlsx")
	wantIn(t, said[3], "Not put in the user's folder. nuovo.xlsx")
	if got := strings.Join(entriesOf(t, dir), " "); got != "a.csv febbraio.xlsx marzo.xlsx" {
		t.Errorf("%s\n%q", got, said)
	}
}

// The file tools read what is on the bench, on every system: on Windows its
// folder was one they never show (1/1).
func TestTheBenchIsRead(t *testing.T) {
	root, err := benchRoot()
	if err != nil {
		t.Fatal(err)
	}
	if files.Excluded(filepath.Join(root, "b-1", workDir, "rows.csv"), newHarness(t, "").c.excluded()) {
		t.Errorf("%s is never read", root)
	}
}

// Other jobs have their commands, and closed there is no Python either.
func TestPythonIsForItsJobs(t *testing.T) {
	h, _, said := pythonOn(t, map[string]string{"a.rar": "Rar!"},
		pythonStep("1"),
		fake.Call(openTerminalTool, `{"job":"archives"}`),
		pythonStep("1"),
		bashStep("echo ciao"),
		fake.Call(openTerminalTool, `{"job":"office"}`),
		pythonStep("6*7"),
		bashStep("echo ancora"),
	)
	wantIn(t, said[0], "the terminal is closed")
	wantIn(t, said[2], "call bash")
	wantIn(t, said[3], "ciao")
	wantIn(t, said[4], "LibreOffice alone")
	wantIn(t, said[5], "42")
	wantIn(t, said[6], "ancora") // the archive's job is open too
	reqs, sh := h.script.Requests(), "bash bash_kill bash_output"
	if givenIn(reqs[2]) != sh || givenIn(reqs[5]) != sh+" "+runPythonTool {
		t.Errorf("%q %q", givenIn(reqs[2]), givenIn(reqs[5]))
	}
}

// Where there is no Python of Ringil's the jobs are done with commands.
func TestDataWithoutPython(t *testing.T) {
	_, _, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "Fammi i conti",
		fake.Call(openTerminalTool, `{"job":"data"}`), pythonStep("1"), bashStep("cat a.csv"))
	wantIn(t, said[0], "call bash")
	wantIn(t, said[1], "call bash")
	wantIn(t, said[2], "1")
}

// Code stopped leaves nothing of its in the user's folder, and the next call is
// told that it starts anew.
func TestPythonStopped(t *testing.T) {
	long, _ := json.Marshal(runPythonIn{Code: "open('mezzo.txt', 'w').write('x')\nwhile True: pass", Timeout: 1})
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("x = 1"),
		fake.Call(runPythonTool, string(long)),
		pythonStep("x"),
		pythonStep("import os; os._exit(1)"),
		pythonStep("2"),
	)
	wantIn(t, said[2], "Stopped after 1s")
	wantIn(t, said[2], "Nothing was put in the user's folder")
	wantIn(t, said[3], "started again")
	wantIn(t, said[3], "NameError")
	wantIn(t, said[4], "Python ended before the code did")
	wantIn(t, said[5], "2")
	if exists(filepath.Join(dir, "mezzo.txt")) {
		t.Error("half a file is in the user's folder")
	}
}

// A chart not saved is no one's: it is said, and shown to a model that sees.
func TestChartsLeftOpen(t *testing.T) {
	r := python.Result{Text: "fatto\n", Pictures: [][]byte{[]byte("png")}}
	for _, sees := range []bool{true, false} {
		out := pythonSaid(r, false, sees)
		if !strings.Contains(out.Content, "savefig") || (len(out.Images) == 1) != sees || strings.Contains(out.Content, "below") != sees {
			t.Errorf("%v: %+v", sees, out)
		}
	}
}

// Python rests when nothing more is asked of it.
func TestPythonRests(t *testing.T) {
	c := newHarness(t, "").c
	withPython(t, c)
	b, err := c.newBench(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.close() })
	b.mu.Lock()
	if _, err := c.startPython(t.Context(), b, ""); err != nil {
		t.Fatal(err)
	}
	b.restLater()
	b.used.Store(time.Now().Add(-2 * benchLife).UnixNano())
	b.rest.Reset(time.Millisecond)
	b.mu.Unlock()
	for range 200 {
		b.mu.Lock()
		off := len(b.pythons) == 0
		b.mu.Unlock()
		if off {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("still on")
}

// Where the code goes is where the next starts, and a file left open is the
// user's once it is whole: a text at once, a workbook or an archive when closed.
func TestPythonLeavesThingsOpen(t *testing.T) {
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("import os; os.chdir('tmp')"),
		pythonStep("f = open('righe.csv', 'w'); f.write('uno\\n'); open('a.csv').read()"),
		pythonStep("import zipfile; z = zipfile.ZipFile('foto.zip', 'w'); z.writestr('a', 'b')"),
		pythonStep("1"),
		pythonStep("z.close()"),
		pythonStep("def g():\n    b = open('vuoto.xlsx', 'wb'); b.me = b if False else None\ntry: g()\nexcept AttributeError: open('vuoto.xlsx', 'wb').close()"),
	)
	wantIn(t, said[2], "Put in the user's folder: righe.csv")
	if got := textAt(t, filepath.Join(dir, "righe.csv")); got != "uno\n" {
		t.Errorf("%q", got)
	}
	wantIn(t, said[3], "folder yet: foto.zip")
	wantIn(t, said[5], "Put in the user's folder: foto.zip")
	if kindOfFile(filepath.Join(dir, "foto.zip")) != kindArchive || stampAt(filepath.Join(dir, "foto.zip")).size == 0 {
		t.Error("the archive is not whole")
	}
	wantIn(t, said[6], "vuoto.xlsx: it is empty")
	if exists(filepath.Join(dir, "vuoto.xlsx")) {
		t.Error("an empty workbook is in the user's folder")
	}
}

// A session that ends by itself, for a thread left running, takes with it the
// files it had not closed: half an archive is nobody's.
func TestPythonLosesWhatItHeldOpen(t *testing.T) {
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n"},
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("import zipfile, threading, time; z = zipfile.ZipFile('foto.zip', 'w'); z.writestr('a', 'b')\nthreading.Thread(target=time.sleep, args=(60,), daemon=True).start()"),
		pythonStep("open('b.txt', 'w').write('x')"),
	)
	wantIn(t, said[1], "folder yet: foto.zip")
	wantIn(t, said[2], "started again")
	if got := strings.Join(entriesOf(t, dir), " "); got != "a.csv b.txt" {
		t.Errorf("%s\n%q", got, said)
	}
}

// With an archive's job open too, what Python keeps for itself and the folder of
// trials stay where they are.
func TestPythonBesideArchives(t *testing.T) {
	_, dir, said := pythonOn(t, map[string]string{"a.csv": "1\n", "b.rar": "Rar!"},
		fake.Call(openTerminalTool, `{"job":"archives"}`),
		fake.Call(openTerminalTool, `{"job":"data"}`),
		pythonStep("import json, wave, os\nopen('conto.py', 'w').write('1')\nopen('tmp/prova.txt', 'w').write('x')\nopen('b.txt', 'w').write('x')\nos.makedirs('.python/cache', exist_ok=True); open('.python/cache/x.pyc', 'w').write('x')"),
		bashStep("python3 -c 'import wave'; cat tmp/prova.txt; echo x > tmp/altra.txt; ls a.csv"),
	)
	wantIn(t, said[3], "x")
	got := entriesOf(t, dir)
	if strings.Join(got, " ") != "a.csv b.rar b.txt" {
		t.Errorf("%q\n%q", got, said)
	}
}

func entriesOf(t *testing.T, dir string) (names []string) {
	t.Helper()
	all, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		names = append(names, e.Name())
	}
	return names
}

// A Python that does not start leaves the job to commands, for good.
func TestPythonThatDoesNotStart(t *testing.T) {
	_, _, said := jobOn(t, func(t *testing.T, c *cli) { pythonBy(t, c, "echo rotto >&2; exit 1") }, map[string]string{"a.csv": "uno\n"}, func(string) []fake.Step {
		return []fake.Step{
			fake.Call(openTerminalTool, `{"job":"data"}`), pythonStep("1"), bashStep("cat a.csv"),
			fake.Call(openTerminalTool, `{"job":"office"}`), bashStep("cat a.csv"),
		}
	})
	wantIn(t, said[1], "call bash")
	wantIn(t, said[2], "uno")
	wantIn(t, said[3], "call bash")
	wantIn(t, said[4], "uno")
}

// Each agent has its own variables, and the same one finds its own again.
func TestPythonOfEachAgent(t *testing.T) {
	c := newHarness(t, "").c
	withPython(t, c)
	b, err := c.newBench(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.close() })
	for _, x := range [][3]string{{"capo", "df = 10", ""}, {"aiuto", "df = 20", ""}, {"capo", "df", "10\n"}, {"aiuto", "df", "20\n"}} {
		p, err := c.startPython(t.Context(), b, x[0])
		if err != nil {
			t.Fatal(err)
		}
		if r, err := p.Run(t.Context(), x[1]); err != nil || r.Text != x[2] {
			t.Errorf("%q: %q %v", x, r.Text, err)
		}
	}
}

// What code the user stopped halfway wrote over a copy is read by nobody; and
// calls at the same time answer each its own.
func TestPythonStoppedByTheUser(t *testing.T) {
	c, dir := showingCli(t)
	withPython(t, c)
	writeTexts(t, dir, map[string]string{"a.csv": "sano"})
	c.terminal, c.terminalDirs = &terminal{}, []string{dir}
	t.Cleanup(func() { _ = c.terminal.close() })
	if _, err := c.openFor(t.Context(), openTerminalIn{Job: "data"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
	defer cancel()
	if _, err := c.callPython(ctx, runPythonIn{Code: "open('a.csv', 'w').write('ROTTO'); open('mezzo.csv', 'w').write('x')\nwhile True: pass"}, false); err == nil {
		t.Fatal("it was not stopped")
	}
	runs := func(code string) string {
		out, err := c.callPython(t.Context(), runPythonIn{Code: code}, false)
		if err != nil {
			t.Error(err)
		}
		return out.Content
	}
	wantIn(t, runs("import os; print(open('a.csv').read(), os.path.exists('mezzo.csv'))"), "sano False")
	var all sync.WaitGroup
	for i := range 6 {
		all.Go(func() { wantIn(t, runs(strconv.Itoa(i)+" * 11"), strconv.Itoa(i*11)) })
	}
	all.Wait()
}

func TestBenchRootHelpersRejectSymlinks(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.xlsx")
	writeTexts(t, outside, map[string]string{"secret.xlsx": zipOf(t, "xl/workbook.xml")})
	benchDir := t.TempDir()
	link := filepath.Join(benchDir, "link.xlsx")
	if err := os.Symlink(secret, link); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot(benchDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if sameBenchFile(root, "link.xlsx", secret) {
		t.Error("sameBenchFile followed symlink")
	}
	if plainTableRoot(root, "link.xlsx", time.Time{}) {
		t.Error("plainTableRoot followed symlink")
	}
}
