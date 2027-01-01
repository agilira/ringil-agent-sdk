// pdfbrake_test.go: no command looks for a PDF the terminal has not
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func TestPDFsOpened(t *testing.T) {
	for line, want := range map[string][]string{
		"import fitz\nd=fitz.open(\"Volantino prova.pdf\")":                          {"Volantino prova.pdf", "Volantino prova.pdf"},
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

// The same in Python, with the code of that chat.
func TestAPDFIsNotLookedForInPython(t *testing.T) {
	const name = "Volantino prova.pdf"
	_, _, said := pythonOn(t, map[string]string{name: string(blankPDF()), "v.csv": "a,1\n"}, openStep("data"),
		pythonStep("import fitz\nd=fitz.open(\""+name+"\")\nprint(d.page_count)"),
		pythonStep("import zipfile\nz=zipfile.ZipFile(\""+name+"\")"),
		pythonStep("import shutil, os\nsrc=\""+name+"\"\nos.makedirs(\"tmp\",exist_ok=True)\nshutil.copy(src,\"tmp/v.pdf\")"),
		pythonStep("print('"+name+"', open('v.csv').read())"))
	for _, s := range said[1:4] {
		wantIn(t, s, "Not run: "+name+" is not worked on in the terminal")
	}
	wantIn(t, said[4], "a,1")
}
