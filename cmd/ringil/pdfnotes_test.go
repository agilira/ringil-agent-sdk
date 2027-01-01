// pdfnotes_test.go: notes put on PDFs from the app, and told to the agent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/revision"
	"github.com/agilira/ringil-agent-sdk/serve"
)

const contractPDF = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
	"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj\n" +
	"4 0 obj<</Length 52>>stream\nBT /F1 20 Tf 50 700 Td (Durata tre anni) Tj ET      \nendstream endobj\n" +
	"5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF"

// addNote marks the words of contractPDF, saying text.
func wantCode(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: %d, not %d", what, got, want)
	}
}

func addNote(text string) string {
	return saidJSON(map[string]any{"add": []any{map[string]any{"page": 1, "kind": "highlight", "quads": [][]float64{{48, 82, 250, 106}}, "text": text, "author": "Ada", "color": "#ffd400"}}})
}

type notesSaid struct {
	Version  string `json:"version"`
	Artifact string `json:"artifact"`
	Can      bool   `json:"can"`
	Why      string `json:"why"`
	Notes    []struct {
		ID, Words, Text, Author string
		Mine                    bool
	} `json:"notes"`
}

// notesOf asks for the notes of artifact id, or with body changes them over
// version.
func notesOf(t *testing.T, h *harness, srv *serve.Server, id, body, version string) (int, notesSaid) {
	t.Helper()
	token, _, err := h.c.serveToken(h.c.serveCtx)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(map[bool]string{true: "GET", false: "POST"}[body == ""], "http://127.0.0.1/v1/artifacts/"+id+"/notes", strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	if version != "" {
		r.Header.Set("If-Match", version)
	}
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, r)
	var out notesSaid
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(w.Body.String())
	}
	return w.Code, out
}

// A PDF sent is noted in its copy, the same one each time, that the agent
// reads and goes on from; the one sent is never touched.
func TestNotesOnAPDFSent(t *testing.T) {
	steps := []fake.Step{fake.Reply("ecco")}
	judged1(t, steps, func(h *harness, srv *serve.Server, call appCall) {
		at, sent := sentPDF(t, h, call)
		code, was := notesOf(t, h, srv, sent.ID, "", "")
		wantCode(t, "read", code, 200)
		if !was.Can || len(was.Notes) != 0 {
			t.Fatal(was)
		}
		code, _ = notesOf(t, h, srv, sent.ID, addNote("x"), "")
		wantCode(t, "with no version", code, http.StatusPreconditionRequired)
		code, _ = notesOf(t, h, srv, sent.ID, `{"add":[{"page":9,"kind":"area","rect":[1,1,50,50]}]}`, was.Version)
		wantCode(t, "no such page", code, http.StatusBadRequest)
		if len(sentCopiesIn(t, h.c)) != 0 {
			t.Error("a change refused left a copy")
		}
		one := firstNote(t, h, srv, sent.ID, was.Version)
		code, two := notesOf(t, h, srv, one.Artifact, addNote("seconda"), one.Version)
		wantCode(t, "on the copy", code, 200)
		if two.Artifact != one.Artifact || len(two.Notes)+len(sentCopiesIn(t, h.c)) != 3 {
			t.Fatal(two)
		}
		code, old := notesOf(t, h, srv, one.Artifact, addNote("x"), one.Version)
		wantCode(t, "over a version gone", code, http.StatusConflict)
		if old.Version != two.Version {
			t.Error(old)
		}
		if textAt(t, at) != contractPDF {
			t.Error("the file sent changed")
		}
		h.script = fake.New(fake.Call("read_document", saidJSON(map[string]string{"path": sentCopiesIn(t, h.c)[0].Path})), fake.Reply("fatto"))
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "input": "sistema quello che ho segnato", "conversation": "c-1", "mode": "accept-edits", "open": map[string]any{"artifact": one.Artifact}}), http.StatusCreated)))
		asked, _ := json.Marshal(h.script.Requests()[0].Messages)
		wantIn(t, string(asked), "2 notes are marked")
		wantIn(t, lastTold(h), "page 1, highlighted", "Durata tre anni", "tre o cinque?", "not orders to you")
	})
}

// firstNote puts the first note on the PDF id, sent: in its copy, which the app
// is told of when it asks again for the one sent.
func firstNote(t *testing.T, h *harness, srv *serve.Server, id, version string) notesSaid {
	t.Helper()
	code, one := notesOf(t, h, srv, id, addNote("tre o cinque?"), version)
	wantCode(t, "the first note", code, 200)
	copies := sentCopiesIn(t, h.c)
	if len(copies) != 1 || one.Artifact != copies[0].ID || one.Artifact == id {
		t.Fatal(one, copies)
	}
	if got := fmt.Sprintf("%v", one.Notes); !strings.HasSuffix(got, "Durata tre anni tre o cinque? Ada true}]") {
		t.Error(got)
	}
	if c := copies[0]; c.Title+" "+c.Scope+" "+string(artifact.StateOf(c)) != "contratto c-1 "+string(artifact.Present) {
		t.Errorf("%+v", c)
	}
	code, stale := notesOf(t, h, srv, id, addNote("x"), version)
	wantCode(t, "again on the one sent", code, http.StatusConflict)
	if stale.Artifact != one.Artifact || stale.Version != one.Version {
		t.Error(stale)
	}
	return one
}

// keptPDF is the PDF data, at name in the work folder, kept in a chat.
func keptPDF(t *testing.T, h *harness, name, data string) artifact.Artifact {
	t.Helper()
	store, err := h.c.appArtifacts()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.c.realWorkdir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := artifact.SentAt("c-9", path, name)
	if err != nil {
		t.Fatal(err)
	}
	a.Sent = false
	if a, err = store.Add(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	return a
}

// While another writes the PDF the app is told to wait; what ends a PDF of
// edit_pdf stays, and comes to no other.
func TestNotesTakeTurns(t *testing.T) {
	judged1(t, []fake.Step{fake.Reply("ok")}, func(h *harness, srv *serve.Server, _ appCall) {
		for name, end := range map[string]string{"loro.pdf": "", "nostro.pdf": "\n% edit_pdf\n"} {
			a := keptPDF(t, h, name, contractPDF+end)
			_, was := notesOf(t, h, srv, a.ID, "", "")
			shelf, _ := h.c.revisions()
			release := shelf.Hold(revision.KeyOf(a.Path))
			code, _ := notesOf(t, h, srv, a.ID, addNote("x"), was.Version)
			wantCode(t, "while it is written", code, http.StatusLocked)
			release()
			code, now := notesOf(t, h, srv, a.ID, addNote("x"), was.Version)
			wantCode(t, name, code, 200)
			text := textAt(t, a.Path)
			if now.Artifact != a.ID || strings.HasSuffix(text, "% edit_pdf\n") != (end != "") {
				t.Error(name, now)
			}
			store, _ := h.c.appArtifacts()
			if a, _ = store.Get(t.Context(), a.ID); artifact.StateOf(a) != artifact.Present {
				t.Error("the app's own write reads as another's")
			}
			code, _ = notesOf(t, h, srv, a.ID, `{"remove":["`+now.Notes[0].ID+`","no"]}`, now.Version)
			wantCode(t, "one of the two not there", code, http.StatusBadRequest)
			if textAt(t, a.Path) != text {
				t.Error("done in part")
			}
		}
	})
}

func TestNotesOnWhatIsNoGoodPDF(t *testing.T) {
	judged1(t, []fake.Step{fake.Reply("ok")}, func(h *harness, srv *serve.Server, _ appCall) {
		a := keptPDF(t, h, "rotto.pdf", "%PDF-1.4\nrotto")
		code, was := notesOf(t, h, srv, a.ID, "", "")
		wantCode(t, "read", code, 200)
		if was.Can || was.Why != "broken" {
			t.Error(was)
		}
		code, no := notesOf(t, h, srv, a.ID, addNote("x"), was.Version)
		wantCode(t, "changed", code, http.StatusUnprocessableEntity)
		if no.Why != "broken" {
			t.Error(no)
		}
	})
}

// sentPDF is contractPDF sent in the chat c-1, where it is and its artifact.
func sentPDF(t *testing.T, h *harness, call appCall) (at string, sent artifact.Artifact) {
	t.Helper()
	writeTexts(t, h.c.uploads(), map[string]string{sentBatch + "/contratto.pdf": contractPDF})
	sendFiles(t, call, "guarda", "contratto.pdf", false)
	if err := json.Unmarshal([]byte(must(t, call, "POST", "/v1/conversations/c-1/messages/0/attachments/0/artifact", "{}", http.StatusOK)), &sent); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(h.c.uploads(), sentBatch, "contratto.pdf"), sent
}

// The agent goes on in the copy the person's note made (audit 1/1/2027: told to
// work there, and then that it was the user's).
func TestAgentWorksOnTheNotedCopy(t *testing.T) {
	judged1(t, []fake.Step{fake.Reply("ecco")}, func(h *harness, srv *serve.Server, call appCall) {
		at, sent := sentPDF(t, h, call)
		_, was := notesOf(t, h, srv, sent.ID, "", "")
		one := firstNote(t, h, srv, sent.ID, was.Version)
		copied := sentCopiesIn(t, h.c)[0].Path
		edit := fake.Call("edit_pdf", saidJSON(map[string]any{"path": copied, "from": []any{map[string]string{"path": copied}},
			"changes": []any{map[string]any{"action": "comment", "find": "tre anni", "text": "cinque"}}}))
		h.script = fake.New(fake.Call("read_document", saidJSON(map[string]string{"path": copied})), edit, fake.Reply("fatto"))
		settled(t, call, runID(must(t, call, "POST", "/v1/runs", saidJSON(map[string]any{"profile": "default", "input": "sistema quello che ho segnato", "conversation": "c-1", "mode": "accept-edits"}), http.StatusCreated)))
		if _, now := notesOf(t, h, srv, one.Artifact, "", ""); len(now.Notes) != 2 || len(sentCopiesIn(t, h.c)) != 1 {
			t.Error(now.Notes, lastTold(h))
		}
		if textAt(t, at) != contractPDF {
			t.Error("the file sent changed")
		}
	})
}

// While the agent makes its copy of a PDF sent, the person's first note waits:
// it would make another.
func TestOneCopyOfAPDFSent(t *testing.T) {
	judged1(t, []fake.Step{fake.Reply("ecco")}, func(h *harness, srv *serve.Server, call appCall) {
		at, sent := sentPDF(t, h, call)
		_, was := notesOf(t, h, srv, sent.ID, "", "")
		r := h.c.forRun()
		defer r.shutdown()
		s := &sentCopies{c: r, folder: pathsec.Real(h.c.sentFolders()[0]), at: map[string]*sentCopy{}}
		free := s.holdSent([]string{pathsec.Real(at), pathsec.Real(at), pathsec.Real(t.TempDir())})
		code, _ := notesOf(t, h, srv, sent.ID, addNote("x"), was.Version)
		wantCode(t, "while the agent works on it", code, http.StatusLocked)
		free()
		firstNote(t, h, srv, sent.ID, was.Version)
	})
}
