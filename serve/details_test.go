// details_test.go: a work's details, from the Canvas's «Edit details» (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// sent is a context's file as the app sends it.
type sent struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// putDetails sends the details of the artifact id.
func (s *tabServer) putDetails(id, description string, keep []string, add ...sent) (int, Details) {
	s.t.Helper()
	if keep == nil {
		keep = []string{}
	}
	in, err := json.Marshal(map[string]any{"description": description, "keep": keep, "add": add})
	if err != nil {
		s.t.Fatal(err)
	}
	code, body := s.do("PUT", "/v1/artifacts/"+id+"/details", string(in))
	var got Details
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			s.t.Fatal(err)
		}
	}
	return code, got
}

// getDetails reads the details of the artifact id.
func (s *tabServer) getDetails(id string) Details {
	s.t.Helper()
	var got Details
	s.json("GET", "/v1/artifacts/"+id+"/details", http.StatusOK, &got)
	return got
}

// said is d in a line: its description, then its files' names.
func said(d Details) string {
	out := d.Description
	for _, c := range d.Context {
		out += "|" + c.Name
	}
	return out
}

// textOf is the text kept of the context's file id, its failure the
// test's.
func (s *tabServer) textOf(id string) string {
	s.t.Helper()
	text, err := s.arts.ContextText(id)
	if err != nil {
		s.t.Fatal(err)
	}
	return text
}

// T3b #3, #10, #12, #15: a work's details, saved from one file, are
// read from any of its files; each file's text is kept for the agent.
func TestDetailsSavedAndRead(t *testing.T) {
	s := tabAPI(t, nil)
	if got := s.getDetails(s.book[0].ID); got.Context == nil || said(got) != "" {
		t.Fatalf("none: %+v", got)
	}
	code, d := s.putDetails(s.book[0].ID, "  Un libro di ricette  ", nil,
		sent{"appunti.md", []byte("# Uova\n")}, sent{"spesa.csv", []byte("uova,6\n")})
	if code != http.StatusOK || said(d) != "Un libro di ricette|appunti.md|spesa.csv" {
		t.Fatalf("%d %+v", code, d)
	}
	if got := s.getDetails(s.book[1].ID); said(got) != said(d) {
		t.Fatalf("%+v", got)
	}
	if text := s.textOf(d.Context[1].ID); text != "uova,6\n" {
		t.Fatal(text)
	}
	// kept one, the other gone
	if code, kept := s.putDetails(s.book[1].ID, "", []string{d.Context[1].ID}); code != http.StatusOK || said(kept) != "|spesa.csv" {
		t.Fatalf("%d %+v", code, kept)
	}
}

// T3b #7, #13: a file the context does not read, refused by its name:
// nothing saved, the others neither.
func TestDetailsRefusedWhole(t *testing.T) {
	s := tabAPI(t, nil)
	if code, _ := s.putDetails(s.book[0].ID, "prima", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	for name, f := range map[string]sent{
		"a kind not read":  {"foto.exe", []byte("MZ")},
		"not UTF-8":        {"note.txt", []byte{0xff, 0xfe}},
		"a PDF, no reader": {"rotto.pdf", []byte("not a pdf")},
		"too large":        {"grande.txt", bytes.Repeat([]byte("a"), maxContextFile+1)},
	} {
		code, body := s.do("PUT", "/v1/artifacts/"+s.book[0].ID+"/details", mustJSON(t, map[string]any{
			"description": "dopo", "keep": []string{}, "add": []sent{{"buono.txt", []byte("ok")}, f},
		}))
		if code != http.StatusBadRequest || !strings.Contains(body, f.Name) {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if got := s.getDetails(s.book[0].ID); got.Description != "prima" || len(got.Context) != 0 {
		t.Fatalf("%+v", got)
	}
	if code, _ := s.putDetails("nessuno", "", nil); code != http.StatusNotFound {
		t.Fatalf("unknown: %d", code)
	}
}

// mustJSON is v in JSON.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// T3b #10: a document of a work renamed alone keeps its work's details
// (a file of no work's follow it: artifact's TestDetailsFollowAMove).
func TestDetailsFollowARename(t *testing.T) {
	s := tabAPI(t, nil)
	if code, _ := s.putDetails(s.book[0].ID, "libro", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	code, got := s.renameTab(s.book[0].ID, "Inizio")
	if code != http.StatusOK {
		t.Fatal(code)
	}
	if d := s.getDetails(got.ID); d.Description != "libro" {
		t.Fatalf("%+v", d)
	}
}

// T3b #12: a document's text is the host's reader's (Config.ReadDocument),
// kept for the agent; one it fails on refused by its name, one of a
// kind it does not read refused as with none.
func TestDetailsReadADocumentByTheHost(t *testing.T) {
	s := tabAPI(t, func(cfg *Config) {
		cfg.ReadDocument = func(name string, data []byte) (string, bool, error) {
			switch name {
			case "bozza.docx":
				return "Bozza del capitolo", true, nil
			case "rotto.pdf":
				return "", true, errors.New("damaged")
			}
			return "", false, nil
		}
	})
	code, d := s.putDetails(s.book[0].ID, "", nil, sent{"/home/x/bozza.docx", []byte("PK")})
	if code != http.StatusOK || said(d) != "|bozza.docx" {
		t.Fatalf("%d %+v", code, d)
	}
	if text := s.textOf(d.Context[0].ID); text != "Bozza del capitolo" {
		t.Fatal(text)
	}
	for _, f := range []sent{{"rotto.pdf", []byte("x")}, {"foto.exe", []byte("MZ")}} {
		if code, body := s.do("PUT", "/v1/artifacts/"+s.book[0].ID+"/details", mustJSON(t, map[string]any{"description": "", "keep": []string{}, "add": []sent{f}})); code != http.StatusBadRequest || !strings.Contains(body, f.Name) {
			t.Errorf("%s: %d %s", f.Name, code, body)
		}
	}
}

// Regression: writeDetails checks description and file count limits
// before invoking ReadDocument on uploaded files.
func TestDetailsChecksLimitsBeforeReadingDocuments(t *testing.T) {
	reads := 0
	s := tabAPI(t, func(cfg *Config) {
		cfg.ReadDocument = func(name string, data []byte) (string, bool, error) {
			reads++
			return "ok", true, nil
		}
	})
	many := make([]sent, artifact.MaxContext+1)
	for i := range many {
		many[i] = sent{"bozza.docx", []byte("PK")}
	}
	code, _ := s.putDetails(s.book[0].ID, "", nil, many...)
	if code != http.StatusBadRequest || reads != 0 {
		t.Fatalf("too many files: code=%d reads=%d", code, reads)
	}
	tooLong := strings.Repeat("è", artifact.MaxDescription+1)
	code, _ = s.putDetails(s.book[0].ID, tooLong, nil, sent{"bozza.docx", []byte("PK")})
	if code != http.StatusBadRequest || reads != 0 {
		t.Fatalf("too long description: code=%d reads=%d", code, reads)
	}
}
