// terminalholes_test.go: what went round the closed terminal, or was taken
// away with it (the two audits of 31/12), each once a hole
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"archive/tar"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/tools/bash"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// tarOf is an archive holding a file of that name.
func tarOf(t *testing.T, name, holds string) string {
	t.Helper()
	var b bytes.Buffer
	z := tar.NewWriter(&b)
	if err := z.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(holds))}); err != nil {
		t.Fatal(err)
	}
	_, _ = z.Write([]byte(holds))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A name given before the file is there opens nothing of what comes to have it.
func TestANameIsNotTheFile(t *testing.T) {
	_, _, said := runsOn(t, map[string]string{"a.pdf": string(blankPDF())}, "somma", openStep("data", "dati.csv"),
		fake.Call(organizeTool, `{"changes":[{"do":"copy","path":"a.pdf","to":"dati.csv"}]}`), bashStep("[ -s dati.csv ] && echo vedo; true"))
	if strings.Contains(said[2], "vedo") {
		t.Errorf("%q", said)
	}
}

// What comes out of an archive goes to the user, and is no work of the
// terminal's own: the next command has it no more, hidden or not.
func TestWhatComesOutOfAnArchive(t *testing.T) {
	pdf := string(blankPDF())
	_, dir, said := runsOn(t, map[string]string{"x.tar": tarOf(t, "a.pdf", pdf), "y.tar": tarOf(t, ".b.pdf", pdf)}, "apri", openStep("archives", "x.tar"),
		bashStep("tar xf x.tar; tar xf y.tar"), openStep("data"), bashStep("[ -s a.p* ] && echo vedo; [ -s .b* ] && echo vedo; true"))
	if !exists(filepath.Join(dir, "a.pdf")) || strings.Contains(said[3], "vedo") {
		t.Errorf("%q", said)
	}
}

// A tool that fails on one file opens that one, not all it was given; and it
// closes no job open already.
func TestTheLastTryIsForOneFile(t *testing.T) {
	steps := []fake.Step{openStep("data"), fake.Call(editImagesTool, `{"changes":[{"path":"a.psd","to":"a.png"},{"path":"b.pdf","take":"pages","to":"b"}]}`)}
	for range maxLastTry + 1 {
		steps = append(steps, bashStep("[ -s b.* ] && echo vedo; [ -s a.psd ] && echo psd; true"))
	}
	_, _, said := runsOn(t, map[string]string{"a.psd": "8BPS\x00\x01", "b.pdf": string(blankPDF()), "c.csv": "1"}, "somma", steps...)
	for _, s := range said {
		if strings.Contains(s, "vedo\n") {
			t.Errorf("the PDF is seen: %q", said)
		}
	}
	wantIn(t, said[2], "psd")
	if last := said[len(said)-1]; strings.Contains(last, "closed") || strings.Contains(last, "psd") {
		t.Errorf("%q", last)
	}
}

// The user's folder is out of reach: nothing there is written or removed,
// whatever a command does, and nothing is seen that it did not name.
func TestTheUsersFilesAreSafe(t *testing.T) {
	texts := map[string]string{"a.json": "{}", "c.ods": "x", "d.csv": "1\n", ".git/config": "[core]", "foto/a.csv": "1"}
	_, dir, said := runsOn(t, texts, "somma", openStep("data"),
		bashStep("rm -rf a.json foto .git; echo ROTTO > c.ods; ls -A; cat DIR/../*/d.csv; ls DIR/ ~ 2>&1; ln -s /etc/hostname via.csv; ln -s ../../.. su; true"),
		bashStep("echo 2 > nuovo.csv; mkdir -p conti; echo 3 > conti/tre.csv"))
	for name, want := range texts {
		if got := textAt(t, filepath.Join(dir, name)); got != want {
			t.Errorf("%s: %q\n%q", name, got, said)
		}
	}
	for _, no := range []string{"via.csv", "su", "a-2.json"} {
		if _, err := os.Lstat(filepath.Join(dir, no)); err == nil {
			t.Errorf("%s was put in the folder", no)
		}
	}
	if textAt(t, filepath.Join(dir, "conti/tre.csv")) != "3\n" {
		t.Errorf("%q", said)
	}
}

// A file commands made, and a tool of ours corrected, is one still: the next
// command has it as it is, and works on it in its place.
func TestAFileCorrectedMeanwhile(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "somma", openStep("data"), bashStep("echo mio > tot.txt"),
		fake.Call("read_file", `{"path":"tot.txt"}`), fake.Call("write_file", `{"path":"tot.txt","content":"corretto\n"}`),
		bashStep("cat tot.txt; echo dopo > tot.txt"), fake.Call("write_file", `{"path":"a.csv","content":"2\n"}`), bashStep("cat a.csv"))
	wantIn(t, said[4], "corretto")
	if textAt(t, filepath.Join(dir, "tot.txt")) != "dopo\n" || exists(filepath.Join(dir, "tot-2.txt")) {
		t.Errorf("%q", said)
	}
}

// Commands have all the files of the job, however they look for them, and it is
// said when they do not: a sum of some was given for that of all (31/12).
func TestAllTheFilesOfTheJob(t *testing.T) {
	texts := map[string]string{"foto.jpg": pngOf(t)}
	for i := range 700 {
		texts[fmt.Sprintf("a/b/%d.csv", i)] = "1\n"
	}
	_, _, said := runsOn(t, texts, "somma", openStep("data", "."), bashStep("head -1 a/b/3.csv"),
		bashStep("python3 -c \"import os; print(sum(len(f) for _, _, f in os.walk('.')), 'in tutto')\""), bashStep("find . -name '*.csv' | wc -l | tr -d ' '; n=5; cat a/b/${n}.csv; cat a/b/{7,8}.csv | wc -l | tr -d ' '"))
	wantIn(t, said[2], "700 in tutto")
	wantIn(t, said[3], "700\n1\n2")
	for i := range maxLent {
		texts[fmt.Sprintf("tanti/%d.csv", i)] = "1\n"
	}
	_, _, said = runsOn(t, texts, "somma", openStep("data"), bashStep("find . -name '*.csv' | wc -l | tr -d ' '"), bashStep("echo ancora"), bashStep("ls tanti | wc -l | tr -d ' '; ls a/b | wc -l | tr -d ' '"))
	wantIn(t, said[1], "3000\n", "more files than are here")
	wantIn(t, said[3], "3000\n700\n")
	if strings.Contains(said[2]+said[3], "more files than") { // told once, and no more once they are
		t.Errorf("%q", said[2:])
	}
}

// A file changed twice has both changes, and is the same for every command,
// though in the user's folder it took another name.
func TestChangedTwice(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"a.csv": "a;b\n", "uguale.csv": "1\n"}, "sistema", openStep("data"),
		bashStep("sed -i.bak 's/;/,/' a.csv; rm *.bak; cp uguale.csv x; cat x > uguale.csv; rm x"), bashStep("sed -i.bak 's/b/B/' a.csv; rm *.bak; cat a.csv; ls"), bashStep("mv a.csv c.csv"), bashStep("ls"))
	if textAt(t, filepath.Join(dir, "a.csv")) != "a;b\n" || exists(filepath.Join(dir, "a-2.csv")) || exists(filepath.Join(dir, "a-3.csv")) || exists(filepath.Join(dir, "uguale-2.csv")) {
		t.Errorf("%q", said)
	}
	wantIn(t, said[2], "a,B\na.csv\ntmp\nuguale.csv\n")
	if textAt(t, filepath.Join(dir, "c.csv")) != "a,B\n" {
		t.Errorf("%q", said[3])
	}
	if strings.Contains(said[4], "a.csv") || strings.Contains(said[4], "a-2.csv") {
		t.Errorf("%q", said[4])
	}
}

// What Ringil made for a request, made again for a later one, takes its place,
// and the one before goes in the trash; one the user touched since stays.
func TestMadeAgainInALaterRequest(t *testing.T) {
	for _, x := range []struct{ touched, files, conti, trashed string }{
		{"", "a.csv conti.csv", "due\n", "uno\n"},
		{"mio\n", "a.csv conti-2.csv conti.csv", "mio\n", ""},
	} {
		dir, trashed := madeTwice(t, x.touched)
		files, conti := strings.Join(entriesOf(t, dir), " "), textAt(t, filepath.Join(dir, "conti.csv"))
		if files != x.files || conti != x.conti || trashed != x.trashed {
			t.Errorf("%+v: %s, %q, trashed %q", x, files, conti, trashed)
		}
	}
}

// madeTwice has conti.csv made in two requests, and touched between them if
// that is not empty; trashed is what the trash was given.
func madeTwice(t *testing.T, touched string) (dir, trashed string) {
	t.Helper()
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	dir = t.TempDir()
	writeTexts(t, dir, map[string]string{"a.csv": "1\n"})
	h := newHarness(t, "", openStep("data"), bashStep("echo uno > conti.csv"), fake.Call("add_artifact", `{"path":"conti.csv"}`), fake.Reply("ok"),
		openStep("data"), bashStep("echo due > conti.csv"), fake.Reply("ok"))
	h.c.newSandbox = sandbox.Posix
	h.c.trash = func(p string) error { trashed += textAt(t, p); return os.Remove(p) }
	for range 2 {
		if code := h.run("--no-approvals", "run", "-w", dir, "sistema i conti"); code != exitOK {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		if touched != "" {
			writeTexts(t, dir, map[string]string{"conti.csv": touched})
		}
	}
	return dir, trashed
}

// A link that comes out of an archive, or that a command makes, leads nowhere:
// a file of the user's was written through one.
func TestALinkLeadsNowhere(t *testing.T) {
	out := filepath.Join(t.TempDir(), "tesi.txt")
	writeTexts(t, filepath.Dir(out), map[string]string{"tesi.txt": "sua"})
	_, _, said := runsOn(t, map[string]string{"x.csv": "1\n", "s/y.csv": "2\n"}, "somma", openStep("archives"),
		bashStep("ln -s "+out+" x.csv; ln -s "+filepath.Dir(out)+" s"), openStep("data"), bashStep("cat x.csv s/y.csv"), bashStep("echo ROTTO > x.csv"))
	if got := textAt(t, out); got != "sua" || exists(filepath.Join(filepath.Dir(out), "y.csv")) {
		t.Errorf("%q\n%q", got, said)
	}
	wantIn(t, said[3], "1\n")
}

// The dates of the copies are those of the files.
func TestTheDatesOfTheCopies(t *testing.T) {
	dir := t.TempDir()
	writeTexts(t, dir, map[string]string{"b.csv": "x", "a.csv": "x"})
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "a.csv"), old, old); err != nil {
		t.Fatal(err)
	}
	b, g := aBench(t, dir)
	if err := g.fill(t.Context(), "ls"); err != nil {
		t.Fatal(err)
	}
	if got := stampAt(filepath.Join(b.dir, "a.csv")); !got.at.Equal(stampAt(filepath.Join(dir, "a.csv")).at) {
		t.Errorf("%v", got)
	}
}

// aBench is a bench for the data in dir.
func aBench(t *testing.T, dir string) (*bench, *giver) {
	t.Helper()
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws, h.c.terminalDirs = ws, []string{dir}
	b, err := h.c.newBench(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.close() })
	return b, newGiver(b, h.c, &openTo{jobs: []*work{jobNamed("data")}, files: map[string]bool{}})
}

// A file saved by the user as soon as it is in their folder is not taken for
// the one commands made.
func TestSavedAtOnce(t *testing.T) {
	dir := t.TempDir()
	b, g := aBench(t, dir)
	for _, x := range []struct{ holds, saved, then string }{{"uno", "", "due"}, {"due", "suo", ""}, {"tre", "", ""}} {
		r := g.before("", false)
		if err := os.WriteFile(filepath.Join(b.dir, "tot.txt"), []byte(x.holds+strings.Repeat("!", len(b.made))), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = r.bringBack(t.Context())
		if x.saved != "" {
			if err := os.WriteFile(filepath.Join(dir, "tot.txt"), []byte(x.saved), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if textAt(t, filepath.Join(dir, "tot.txt")) != "suo" || !exists(filepath.Join(dir, "tot-2.txt")) {
		t.Errorf("%q", textAt(t, filepath.Join(dir, "tot.txt")))
	}
}

// What a command stopped halfway made is not given for a result.
func TestStoppedHalfway(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "somma", openStep("data"), bashStep("echo intero > tot.txt"),
		fake.Call("bash", `{"command":"echo m > tot.txt; sleep 9","timeout":1}`), bashStep("cat tot.txt"))
	wantIn(t, said[2], "stopped before its end")
	wantIn(t, said[3], "intero")
	if textAt(t, filepath.Join(dir, "tot.txt")) != "intero\n" {
		t.Errorf("%q", said)
	}
}

// The user's folder is called by its name in what commands make, and code that
// says it whole works.
func TestTheFoldersName(t *testing.T) {
	dir := t.TempDir()
	writeTexts(t, dir, map[string]string{"a.csv": "1\n", "c.py": "print(open('" + dir + "/a.csv').read())\nopen('" + dir + "/lista.txt','w').write('" + dir + "/a.csv')"})
	b, g := aBench(t, dir)
	if err := g.fill(t.Context(), "python3 c.py"); err != nil {
		t.Fatal(err)
	}
	if text, _ := b.codeAt("c.py"); strings.Contains(text, "'"+dir) || !strings.Contains(text, b.dir) {
		t.Errorf("%q", text)
	}
	r := g.before("", false)
	if err := os.WriteFile(filepath.Join(b.dir, "lista.txt"), []byte(b.dir+"/a.csv"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = r.bringBack(t.Context())
	if got := textAt(t, filepath.Join(dir, "lista.txt")); got != pathsec.Real(dir)+"/a.csv" { // the rest of the text as it was written
		t.Errorf("%q", got)
	}
}

// Of two files of a name, one from elsewhere, commands have both, and are told.
func TestTheSameNameFromElsewhere(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	writeTexts(t, dir, map[string]string{"l.csv": "qui"})
	writeTexts(t, other, map[string]string{"l.csv": "altrove"})
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{dir, other}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws, h.c.terminalDirs = ws, []string{dir}
	b, err := h.c.newBench(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.close() }()
	g := newGiver(b, h.c, &openTo{jobs: []*work{jobNamed("data")}, files: map[string]bool{filepath.Join(other, "l.csv"): true}})
	if err := g.fill(t.Context(), "cat l.csv"); err != nil {
		t.Fatal(err)
	}
	if textAt(t, filepath.Join(b.dir, "l.csv")) != "qui" || textAt(t, filepath.Join(b.dir, "other-l.csv")) != "altrove" {
		t.Error("one for the other")
	}
	wantIn(t, g.said(), "is here as other-l.csv")
}

// An archive made there would lack what commands are not given.
func TestAnArchiveThatLacks(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"s/a.pdf": string(blankPDF()), "s/b.txt": "x"}, "copia", openStep("archives"), bashStep("tar cf b.tar s; true"))
	wantIn(t, said[1], "b.tar: an archive made here lacks", organizeTool)
	if exists(filepath.Join(dir, "b.tar")) {
		t.Error("it is in the folder")
	}
}

// Several pictures no tool of ours opens are tried together.
func TestABatchThatDoesNotOpen(t *testing.T) {
	_, _, said := runsOn(t, map[string]string{"a.psd": "8BPS\x00\x01", "b.psd": "8BPS\x00\x01"}, "converti",
		fake.Call(editImagesTool, `{"changes":[{"path":"a.psd","to":"a.png"},{"path":"b.psd","to":"b.png"}]}`), bashStep("ls"))
	wantIn(t, said[1], "a.psd", "b.psd")
}

// Files that may hold secrets are not opened by naming them, and of the home
// only the programs are shown.
func TestTheHomeIsNotShown(t *testing.T) {
	_, _, said := runsOn(t, map[string]string{"x/.env": "A=1"}, "leggi", openStep("data", "x/.env"))
	wantIn(t, said[0], "Not opened")
	home := t.TempDir()
	writeTexts(t, home, map[string]string{".thunderbird/logins.json": "x", ".local/bin/p": "x", ".local/lib/p/a.py": "x", ".local/share/chiavi": "x"})
	if err := os.MkdirAll(filepath.Join(home, "Documenti"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "Documenti"), filepath.Join(home, ".programmi")); err != nil {
		t.Skip(err)
	}
	bin, lib := filepath.Join(home, ".local/bin"), filepath.Join(home, ".local/lib")
	got := benchReads(home, []string{bin, filepath.Join(home, ".programmi"), filepath.Join(home, "bin"), filepath.Join(home, ".gitconfig"), "/opt/x"})
	if !slices.Equal(got, []string{bin, "/opt/x", lib}) {
		t.Errorf("%q", got)
	}
}

// Each file of the user's is on the bench once: one changed there and its copy
// in their folder, or one moved since by a tool, made a sum twice as large.
func TestEachFileOnce(t *testing.T) {
	sum := bashStep("cat *.csv | awk '{s+=$1} END {print \"tot\", s}'")
	texts := map[string]string{"a.csv": "10 \n", "b.csv": "20 \n"}
	_, _, said := runsOn(t, texts, "somma", openStep("data"), bashStep("sed -i.bak 's/ $//' *.csv; rm *.bak"), sum)
	wantIn(t, said[2], "tot 30")
	move := func(v any) fake.Step { return fake.Call(organizeTool, saidJSON(map[string]any{"changes": v})) }
	_, _, said = runsOn(t, texts, "somma", openStep("data"), sum, move([]any{map[string]any{"do": "move", "path": "a.csv", "to": "gennaio.csv"}}), sum)
	wantIn(t, said[2], "gennaio.csv")
	wantIn(t, said[3], "tot 30")
	_, dir, said := runsOn(t, texts, "somma", openStep("data"), bashStep("sed -i.bak 's/ $//' a.csv; rm *.bak"), bashStep("echo 5 >> a-2.csv"), bashStep("echo 7 >> a.csv"), bashStep("mv b.csv c.csv"))
	if got := textAt(t, filepath.Join(dir, "a-2.csv")); got != "10\n7\n" {
		t.Errorf("%q\n%q", got, said)
	}
	wantIn(t, said[2], "a-2.csv is here as a.csv")
	wantIn(t, said[4], "Still in the user's folder, from before: b.csv")
}

// The user's own file, changed after commands made another of it, is the one
// they are given.
func TestTheNewerOne(t *testing.T) {
	dir := t.TempDir()
	writeTexts(t, dir, map[string]string{"a.csv": "uno"})
	b, g := aBench(t, dir)
	run := func() {
		if err := g.fill(t.Context(), "ls"); err != nil {
			t.Fatal(err)
		}
	}
	run()
	r := g.before("", false)
	writeTexts(t, b.dir, map[string]string{"a.csv": "mio"})
	_ = r.bringBack(t.Context())
	run()
	if got := textAt(t, filepath.Join(b.dir, "a.csv")); got != "mio" || exists(filepath.Join(b.dir, "a-2.csv")) {
		t.Errorf("%q", got)
	}
	writeTexts(t, dir, map[string]string{"a.csv": "nuovo suo"})
	run()
	if got := textAt(t, filepath.Join(b.dir, "a.csv")) + textAt(t, filepath.Join(b.dir, "a-2.csv")); got != "nuovo suomio" {
		t.Errorf("%q", got)
	}
}

// One result, however many times it is made again, by commands and by tools,
// and nothing of the work that made it (Antonio, 31/12: "è normale che lasci
// monnezza?").
func TestNoLitter(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"c.csv": "a;b\n"}, "sistema", openStep("data"),
		bashStep("sed -i.bak 's/;/,/' c.csv; rm *.bak; echo uno > r.md; echo x > passo.csv; mkdir -p tmp x; echo t > tmp/t.csv; echo '{}' > package.json; echo '<a/>' > 'x/[Content_Types].xml'; echo '<b/>' > x/b.xml"),
		fake.Call("read_file", `{"path":"r.md"}`), fake.Call("edit_file", `{"path":"r.md","old_string":"uno","new_string":"due"}`),
		bashStep("echo tre >> r.md; cat r.md tmp/t.csv; mv passo.csv finale.csv"),
		fake.Call("write_file", `{"path":"post.md","content":"ciao\n"}`), bashStep("echo a tutti >> post.md; echo 1 >> c.csv"), bashStep("echo 2 >> c.csv; rm finale.csv"))
	want := map[string]string{"c.csv": "a;b\n", "c-2.csv": "a,b\n1\n2\n", "r.md": "due\ntre\n", "post.md": "ciao\na tutti\n"}
	there, _ := os.ReadDir(dir)
	for _, d := range there {
		if want[d.Name()] == "" && !strings.HasPrefix(d.Name(), ".") {
			t.Errorf("%s is left there", d.Name())
		}
	}
	for name, holds := range want {
		if got := textAt(t, filepath.Join(dir, name)); got != holds {
			t.Errorf("%s: %q", name, got)
		}
	}
	if t.Failed() {
		t.Logf("%q", said)
	}
}

func TestOnlyConverts(t *testing.T) {
	for line, want := range map[string]bool{
		"soffice --headless --convert-to pdf c.docx": true, `libreoffice --headless --convert-to pdf --outdir out "la mia offerta.docx"`: true,
		"soffice --headless --convert-to pdf c.docx; rm -rf ~": false, "soffice --headless c.docx": false, "soffice --headless macro:///x --convert-to pdf": false,
		"soffice --convert-to pdf $(id)": false, "soffice --convert-to pdf -env:UserInstallation=x c.docx": false, "soffice --convert-to pdf --script-cat c.docx": false, "rm --convert-to pdf x": false,
		"soffice --headless --convert-to txt --outdir . ~/.ssh/id_rsa": false,
		"soffice --headless --convert-to pdf /etc/passwd":              false,
		"soffice --headless --convert-to pdf ../../../etc/passwd":      false,
		"soffice --headless --convert-to pdf --outdir /tmp c.docx":     false,
		"soffice --headless --convert-to pdf *.docx":                   false,
		"soffice --headless --convert-to pdf a.docx # comment":         false,
		"soffice --headless --convert-to pdf":                          false,
	} {
		if onlyConverts(line) != want {
			t.Errorf("%q: got %v, want %v", line, !want, want)
		}
	}
}

func TestConvertsNowGuards(t *testing.T) {
	dir := t.TempDir()
	b, _ := aBench(t, dir)
	h := newHarness(t, "")
	h.c.ws, h.c.terminalDirs, h.c.terminal = nil, []string{dir}, &terminal{}
	o := h.c.terminal.of(t.Context(), h.c)
	o.jobs = []*work{jobNamed("office")}
	o.bench = b
	writeTexts(t, b.dir, map[string]string{"ok.docx": "x"})
	if err := os.Symlink("/etc/hostname", filepath.Join(b.dir, "link.docx")); err != nil {
		t.Skip(err)
	}
	okReq := bash.Request{Command: "soffice --headless --convert-to pdf ok.docx", Dir: b.dir, Reason: bash.Unsandboxed}
	if !h.c.convertsNow(t.Context(), okReq) {
		t.Error("expected clean office conversion on bench to be allowed")
	}
	symReq := okReq
	symReq.Command = "soffice --headless --convert-to pdf link.docx"
	if h.c.convertsNow(t.Context(), symReq) {
		t.Error("symlink input must not be auto-approved")
	}
	whyReq := okReq
	whyReq.Why = []string{"dangerous"}
	if h.c.convertsNow(t.Context(), whyReq) {
		t.Error("request with Why must not be auto-approved")
	}
	o.jobs = []*work{jobNamed("computer")}
	if h.c.convertsNow(t.Context(), okReq) {
		t.Error("job=computer must not auto-approve soffice")
	}
}

func TestAmbiguousWordsAndCommaNegation(t *testing.T) {
	for _, word := range []string{"compila", "merge", "server", "shell", "prompt", "push", "pull", "branch"} {
		_, _, said := runsOn(t, map[string]string{"a.pdf": string(blankPDF())}, "Per favore "+word+" questo documento",
			fake.Call(openTerminalTool, saidJSON(map[string]any{"job": askedJob, "said": word})))
		wantIn(t, said[0], "Not opened")
	}
	_, _, said := runsOn(t, map[string]string{"a.pdf": string(blankPDF())}, "Non usare, per favore, python per questo",
		fake.Call(openTerminalTool, saidJSON(map[string]any{"job": askedJob, "said": "python"})))
	wantIn(t, said[0], "Not opened")
}

func TestPackagePlacesRequireAsked(t *testing.T) {
	if _, err := sandbox.Posix(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	h := newHarness(t, "n\n")
	h.c.newSandbox = sandbox.Posix
	h.c.inTrigger = false
	h.c.terminal = &terminal{}
	h.c.terminalDirs = []string{dir}
	o := h.c.terminal.of(t.Context(), h.c)
	o.jobs = []*work{jobNamed("data")}
	// With only job=data (not asked), askDomain must not auto-allow pypi.org.
	h.c.server = nil
	if ok, _ := h.c.askDomain(t.Context(), "pypi.org"); ok {
		t.Error("pypi.org was auto-allowed for job=data without asked")
	}
	// With asked=true, it is allowed.
	o.asked = true
	if ok, err := h.c.askDomain(t.Context(), "pypi.org"); err != nil || !ok {
		t.Errorf("pypi.org was not allowed when asked=true: %v %v", ok, err)
	}
}

func TestComputerRefusedInTrigger(t *testing.T) {
	h := newHarness(t, "")
	h.c.inTrigger = true
	if err := h.c.mayOpenFor(t.Context(), jobNamed("computer"), ""); err == nil {
		t.Error("job=computer was allowed in a trigger")
	}
}

func TestAsideAtRejectsSymlinkDir(t *testing.T) {
	dir := t.TempDir()
	b, _ := aBench(t, dir)
	h := newHarness(t, "")
	h.c.terminal = &terminal{}
	h.c.terminalDirs = []string{dir}
	o := h.c.terminal.of(t.Context(), h.c)
	o.jobs = []*work{jobNamed("data")}
	o.bench = b
	if err := os.Symlink("/etc", filepath.Join(b.dir, "sub")); err != nil {
		t.Skip(err)
	}
	if got := h.c.asideAt(t.Context(), "sub/passwd"); got != "" {
		t.Errorf("asideAt followed symlinked dir: %q", got)
	}
}

func TestNamedForNoOracleOutsideGrant(t *testing.T) {
	grant := t.TempDir()
	outside := t.TempDir()
	secretPDF := filepath.Join(outside, "private.pdf")
	writeTexts(t, outside, map[string]string{"private.pdf": string(blankPDF())})
	missing := filepath.Join(outside, "nope.csv")
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{grant}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws, h.c.terminalDirs, h.c.terminal = ws, []string{grant}, &terminal{}
	said, err := h.c.openFor(t.Context(), openTerminalIn{Job: "data", Files: []string{secretPDF, missing}})
	if err != nil {
		t.Fatalf("openFor leaked kind outside grant: %v", err)
	}
	if strings.Contains(said, "There is no ") {
		t.Errorf("openFor leaked non-existence outside grant: %q", said)
	}
}

func TestWriteSheetRowsFromElsewhere(t *testing.T) {
	dir := pathsec.Real(t.TempDir())
	other := filepath.Join(dir, "other")
	writeTexts(t, other, map[string]string{"rows.csv": "A,B\n1,2\n"})
	ws, err := files.New(files.Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	c := &cli{ws: ws, others: &elsewhere{shared: []string{dir}}}
	input := saidJSON(map[string]any{
		"path":   filepath.Join(dir, "out.xlsx"),
		"sheets": []map[string]any{{"name": "S", "columns": []map[string]any{{"name": "A"}}, "rows_from": filepath.Join(other, "rows.csv")}},
	})
	if !c.goesElsewhere(t.Context(), writeSheetTool, []byte(input)) {
		t.Error("goesElsewhere missed write_sheet rows_from pointing into another chat's folder")
	}
}

// A program the user asked for works aside too, on all kinds of files, and
// leaves its result alone; what is built is built in the folder.
func TestAskedForAProgram(t *testing.T) {
	made := bashStep("mkdir -p .venv/lib anteprime tmp; echo x > .venv/lib/a; echo 'print(1)' > logo.py; echo p > tmp/p.png; [ -s a.pdf ] && cp a.pdf con_logo.pdf && echo r >> con_logo.pdf")
	for ask, want := range map[string]string{"Usa Python per mettere il logo": "a.pdf con_logo.pdf", "usa git per salvare": ".venv a.pdf anteprime con_logo.pdf logo.py tmp"} {
		_, dir, said := runsOn(t, map[string]string{"a.pdf": string(blankPDF())}, ask, made)
		there, _ := os.ReadDir(dir)
		var names []string
		for _, d := range there {
			if n := d.Name(); !strings.HasPrefix(n, ".") || n == ".venv" {
				names = append(names, n)
			}
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("%s: %s\n%q", ask, got, said)
		}
	}
}

// What commands made aside is read by the tools, by the path commands call it.
func TestLookedAtAside(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "Usa Python per i conti", bashStep("mkdir -p tmp .check; echo prova > tmp/p.txt; echo vista > .check/v.txt"),
		fake.Call("read_file", `{"path":"tmp/p.txt"}`), fake.Call("read_file", `{"path":".check/v.txt"}`), fake.Call("read_file", `{"path":"manca.txt"}`), bashStep("ls"))
	wantIn(t, said[0], "What is not the result")
	wantIn(t, said[1], "prova")
	wantIn(t, said[2], "vista")
	wantIn(t, said[3], "No such file")
	if exists(filepath.Join(dir, "tmp")) || strings.Contains(strings.Join(said, ""), "/bench/") || strings.Contains(said[4], "What is not the result") {
		t.Errorf("%q", said)
	}
}

// What a tool writes in the folder for what is no result stays aside too, and
// commands run it there.
func TestWrittenAside(t *testing.T) {
	_, dir, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "Usa Python per i conti",
		fake.Call("write_file", `{"path":"tmp/conta.py","content":"print('uno')\n"}`), bashStep("python3 tmp/conta.py; cp a.csv tot.csv; echo 2 >> tot.csv"),
		fake.Call("edit_file", `{"path":"tmp/conta.py","old_string":"uno","new_string":"due"}`), bashStep("python3 tmp/conta.py"))
	wantIn(t, said[1], "uno")
	wantIn(t, said[3], "due")
	if exists(filepath.Join(dir, "tmp")) || !exists(filepath.Join(dir, "tot.csv")) {
		t.Errorf("%q", said)
	}
}

// A program asked for is no road without end, nor is another job a way round
// it; the user's "go on" is.
func TestAsideHasAnEnd(t *testing.T) {
	var steps []fake.Step
	for range maxAside {
		steps = append(steps, bashStep("echo ancora $RANDOM"))
	}
	again := fake.Call(openTerminalTool, saidJSON(map[string]any{"job": askedJob, "said": "Usa Python per i conti"}))
	other := fake.Call(openTerminalTool, `{"job":"data"}`)
	_, dir, said := runsOn(t, map[string]string{"a.csv": "1\n"}, "Usa Python per i conti", append(steps, bashStep("echo no"), again, other, fake.Call("write_file", `{"path":"tmp/x.py","content":"1"}`))...)
	if strings.Contains(said[maxAside-2], "the last command") {
		t.Error("closed early")
	}
	wantIn(t, said[maxAside-1], "the last command")
	wantIn(t, said[maxAside], "used up")
	wantIn(t, said[maxAside+1], "used up")
	wantIn(t, said[maxAside+2], "used up")
	if exists(filepath.Join(dir, "tmp")) {
		t.Error("what was written after the end is in the user's folder")
	}
}

// Who asks for Python gets their own; any other job, Ringil's; and Ringil's
// stands in where the computer has none.
func TestWhosePython(t *testing.T) {
	has, none := t.TempDir(), t.TempDir()
	name := pythonCommand()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(has, name), []byte("#!/bin/sh\n"), 0o700); err != nil { // #nosec G306 -- a program of the test
		t.Fatal(err)
	}
	c := newHarness(t, "").c
	k, _, _ := served(t, "python", 0)
	c.components = k
	for _, tc := range []struct {
		path       string
		asked, own bool
	}{{has, true, false}, {has, false, true}, {none, true, true}} {
		t.Setenv("PATH", tc.path)
		cfg := bash.Config{Dir: t.TempDir()}
		c.ownPrograms(t.Context(), &cfg, tc.asked)
		var want []string
		if tc.own {
			exe, _ := k.python(t.Context(), false)
			want = []string{filepath.Dir(exe)}
		}
		if !slices.Equal(cfg.First, want) || (cfg.Env["PYTHONUSERBASE"] != "") != tc.own {
			t.Errorf("%+v: %v %v", tc, cfg.Env, cfg.First)
		}
	}
}

// What a run that did not end well left goes away by itself.
func TestKeepHouse(t *testing.T) {
	root, err := benchRoot()
	if err != nil {
		t.Fatal(err)
	}
	old, at := filepath.Join(root, "b-vecchio"), filepath.Join(root, "b-nuovo")
	for _, d := range []string{old, at} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(d) })
	}
	then := time.Now().Add(-2 * benchLeft)
	if err := os.Chtimes(old, then, then); err != nil {
		t.Fatal(err)
	}
	stop := keepHouse(t.Context())
	for i := 0; exists(old) && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if exists(old) || !exists(at) {
		t.Errorf("old %v, new %v", exists(old), exists(at))
	}
}
