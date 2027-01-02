// pdfbrake_test.go: no command looks for a PDF the terminal has not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestPDFsOpened(t *testing.T) {
	for line, want := range map[string][]string{
		"import fitz\nd=fitz.open(\"Volantino prova.pdf\")":                          {"Volantino prova.pdf"},
		"import zipfile\nz=zipfile.ZipFile(\"Volantino prova.pdf\")":                 {"Volantino prova.pdf"},
		"src=\"/u/v.pdf\"\nshutil.copy(src,\"tmp/v.pdf\")":                           {"/u/v.pdf"},
		"from pypdf import PdfReader\nfor p in ['a.pdf']: PdfReader(p)":              {"a.pdf"},
		"open(r'dati/A.PDF','rb').read()":                                            {"dati/A.PDF"},
		"wc -c contratto.pdf":                                                        {"contratto.pdf"},
		`ls && pdftotext 'un contratto.pdf' - | head`:                                {"un contratto.pdf"},
		`cat un\ contratto.pdf`:                                                      {"un contratto.pdf"},
		"ls *.csv; echo contratto.pdf >> elenco.txt":                                 nil,
		"names=['a.pdf','b.pdf']\nopen('elenco.csv','w').write('\\n'.join(names))":   nil,
		"c.save('fattura.pdf'); open('copia.pdf','wb').write(b)":                     nil,
		"grep contratto.pdf elenco.txt":                                              nil,
		"print(Path('a.pdf').stem, open('v.csv').read())":                            nil,
		"open('a.pdf', mode='wb')":                                                   nil,
		"out='a.pdf'\nwith open(out,'wb') as f: f.write(b)":                          nil,
		"import fitz\nd=fitz.open()\nd.save('a.pdf')":                                nil,
		"cat v.csv > a.pdf; cat v.csv >'b c.pdf'":                                    nil,
		"cp v.csv w.csv # come a.pdf":                                                nil,
		"cat > n.txt <<EOF\nfile a.pdf\nEOF\nwc -l n.txt":                            nil,
		"cat <<'X'\na\nX\ncat a.pdf":                                                 {"a.pdf"},
		"timeout 20 strings a.pdf | head":                                            {"a.pdf"},
		"LC_ALL=C /usr/bin/pdftotext a.pdf - 2>/dev/null":                            {"a.pdf"},
		"if pdftotext a.pdf; then echo si; fi; echo $(cat b.pdf) `wc -c c.pdf`":      {"a.pdf", "b.pdf", "c.pdf"},
		"import os\nprint(os.listdir('.'))":                                          nil,
		"soffice --headless --convert-to pdf relazione.docx && ls -l relazione.pdf":  nil,
		"import csv\nrows=list(csv.reader(open('v.csv')))\nprint('vedi report.pdf')": nil,
	} {
		if got := pdfsOpened(line); !slices.Equal(got, want) {
			t.Errorf("%q: %q, not %q", line, got, want)
		}
	}
}

// The chat of 1/1/2027 is stopped at its first command, and told what to do.
func TestAPDFIsNotLookedForInTheTerminal(t *testing.T) {
	const name = "Volantino prova.pdf"
	texts := map[string]string{name: string(blankPDF()), "v.csv": "a,1\nb,2\n"}
	_, _, said := runsOn(t, texts, "Sistema le note che ho segnato sul PDF.", openStep("data"),
		bashStep("pdftotext '"+name+"' -"), bashStep("cat '"+name+"' | head -c 800"), bashStep("cp '"+name+"' tmp/v.pdf; ls tmp"))
	for _, s := range said[1:] {
		wantIn(t, s, "Not run: "+name+" is not worked on in the terminal", "do not look for it there", "edit_pdf", "offer to make the document again")
	}
	// what only says the name, the user's own request and the job itself go on
	_, _, said = runsOn(t, texts, "quanto fa?", openStep("data"), bashStep("ls; echo '"+name+"' > tmp/elenco.txt; wc -l v.csv"))
	wantIn(t, said[1], "2 v.csv")
	_, _, said = runsOn(t, texts, "usa python sul volantino", bashStep("wc -c '"+name+"'"))
	if strings.Contains(said[0], "Not run") {
		t.Error(said[0])
	}
}

// A long job goes on, with the PDF that its own commands made.
func TestAJobWithItsOwnPDFGoesOn(t *testing.T) {
	steps := []fake.Step{openStep("office"), bashStep("printf '%%PDF-1.4\\nx' > relazione.pdf")}
	for i := range 5 {
		steps = append(steps, bashStep("wc -c relazione.pdf; cat v.csv; echo "+strconv.Itoa(i)))
	}
	_, _, said := runsOn(t, map[string]string{"v.csv": "a,1\n"}, "fai la relazione", steps...)
	for _, s := range said[2:] {
		wantIn(t, s, "relazione.pdf", "a,1")
	}
}

// The same in Python, with the code of that chat in its order, and the
// terminal asked for with words of the user that do not ask for it.
func TestAPDFIsNotLookedForInPython(t *testing.T) {
	const name = "Volantino prova direttore.pdf"
	var dir string
	_, _, said := jobOn(t, withPython, map[string]string{name: string(blankPDF()), "v.csv": "a,1\n"}, func(d string) []fake.Step {
		dir = d
		whole := filepath.ToSlash(filepath.Join(dir, name))
		return []fake.Step{openStep("data"),
			pythonStep("import fitz\nd=fitz.open(\"" + name + "\")\nprint(d.page_count, d[0].rect)\np=d[0]"),
			pythonStep("import zipfile\nz=zipfile.ZipFile(\"" + name + "\")\nprint(z.namelist())"),
			pythonStep("import shutil, os\nsrc=\"" + whole + "\"\nos.makedirs(\"tmp\",exist_ok=True)\nshutil.copy(src,\"tmp/v.pdf\")\nz=open(\"tmp/v.pdf\",\"rb\").read()"),
			pythonStep("import pypdf\nr=pypdf.PdfReader(\"" + name + "\")\np=r.pages[0]"),
			fake.Call(openTerminalTool, saidJSON(map[string]any{"job": "asked", "files": []string{name}, "said": "Sistema le note che ho segnato sul PDF."})),
			pythonStep("import os\ntry:\n    d=open(\"" + whole + "\",\"rb\").read()\nexcept Exception as e: print(e)")}
	})
	for _, i := range []int{1, 2, 3, 4, 6} {
		wantIn(t, said[i], "Not run: "+name+" is not worked on in the terminal", "offer to make the document again")
	}
}

// Ten sound commands, in a folder that has a PDF of the user's: all are run.
func TestSoundCommandsAreRunBesideAPDF(t *testing.T) {
	sound := []string{
		"import os\nprint('FATTO', os.listdir('.'))",
		"from pathlib import Path\nprint('FATTO', Path('a.pdf').stem, open('v.csv').read())",
		"import csv\nprint('FATTO', sum(int(r[1]) for r in csv.reader(open('v.csv'))))",
		"open('elenco.txt','w').write('a.pdf\\n')\nprint('FATTO')",
		"out='nuovo.pdf'\nwith open(out,'wb') as f: f.write(b'%PDF-1.4')\nprint('FATTO')",
		"print('FATTO', open('nuovo.pdf','rb').read(4))",
		"import glob\nprint('FATTO', glob.glob('*.csv'))",
		"righe=[('a.pdf', 3)]\nprint('FATTO', righe)",
		"import json\njson.dump({'allegato':'a.pdf'}, open('d.json','w'))\nprint('FATTO')",
		"# i dati di a.pdf sono gia' in v.csv\nprint('FATTO', len(open('v.csv').read()))",
	}
	steps := []fake.Step{openStep("data")}
	for _, code := range sound {
		steps = append(steps, pythonStep(code))
	}
	_, _, said := pythonOn(t, map[string]string{"a.pdf": string(blankPDF()), "v.csv": "a,1\nb,2\n"}, steps...)
	for i, s := range said[1:] {
		if !strings.Contains(s, "FATTO") || strings.Contains(s, "Not run") {
			t.Errorf("%s\n%s", sound[i], s)
		}
	}
}

// The same by commands.
func TestSoundShellCommandsAreRunBesideAPDF(t *testing.T) {
	sound := []string{"ls -l a.pdf; echo FATTO", "ls; echo FATTO", "echo a.pdf > elenco.txt && cat elenco.txt && echo FATTO", "cat v.csv > copia.pdf && echo FATTO",
		"wc -l v.csv # non a.pdf\necho FATTO", "grep -c a.pdf elenco.txt; echo FATTO", "cp v.csv w.csv && echo FATTO", "find . -name '*.pdf'; echo FATTO",
		"cat > n.txt <<EOF\nfile a.pdf\nEOF\ncat n.txt; echo FATTO", "sort v.csv | head -n 1; echo FATTO"}
	steps := []fake.Step{openStep("office")}
	for _, line := range sound {
		steps = append(steps, bashStep(line))
	}
	_, _, said := runsOn(t, map[string]string{"a.pdf": string(blankPDF()), "v.csv": "a,1\nb,2\n"}, "fai la relazione", steps...)
	for i, s := range said[1:] {
		if !strings.Contains(s, "FATTO") || strings.Contains(s, "Not run") {
			t.Errorf("%s\n%s", sound[i], s)
		}
	}
}

// One in another folder is not in the terminal either, and is told of as well.
func TestAPDFOfAnotherFolderIsNotLookedForInTheTerminal(t *testing.T) {
	name := filepath.Join(t.TempDir(), "Scaricato.pdf")
	if err := os.WriteFile(name, blankPDF(), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, said := runsOn(t, map[string]string{"v.csv": "a,1\n"}, "Correggi il PDF scaricato", openStep("data"), bashStep("wc -c '"+filepath.ToSlash(name)+"'"))
	wantIn(t, said[1], "Not run: Scaricato.pdf is not worked on in the terminal")
}
