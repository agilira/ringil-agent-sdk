// artifacts_notes_test.go: notes sent to an agent beside an artifact
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// 13/12, Antonio: notes beside an artifact, sent to an agent and kept;
// the same file's from another chat; what is being written never kept.
func TestArtifactNotes(t *testing.T) {
	s := artifactAPI(t, false)
	both := s.sameFile("brief.md", "Brief", "chat1", "chat2")
	var n artifact.Notes
	s.json("GET", "/v1/artifacts/"+both[0].ID+"/notes", http.StatusOK, &n)
	if len(n.Sent) != 0 {
		t.Fatalf("none yet: %+v", n)
	}
	n = s.notes("POST", both[1].ID, "/notes/sent", `{"text":"Titolo più grande"}`)
	if len(n.Sent) != 1 || n.Sent[0].Text != "Titolo più grande" {
		t.Fatalf("sent: %+v", n)
	}
	s.json("GET", "/v1/artifacts/"+both[0].ID+"/notes", http.StatusOK, &n)
	if len(n.Sent) != 1 {
		t.Fatalf("the same file's: %+v", n)
	}
	s.notesRefused(both[0].ID)
	s.sentForgotten(both[0].ID, n.Sent[0].At)
}

// sentForgotten deletes the note of the artifact id's archive sent at
// at; again, it is not there; a time not a time is refused.
func (s *artifactServer) sentForgotten(id string, sent time.Time) {
	s.t.Helper()
	at := url.QueryEscape(sent.Format(time.RFC3339Nano))
	if n := s.notes("DELETE", id, "/notes/sent?at="+at, ""); len(n.Sent) != 0 {
		s.t.Fatalf("forgotten: %+v", n)
	}
	for q, want := range map[string]int{"?at=" + at: http.StatusNotFound, "?at=ieri": http.StatusBadRequest} {
		code, body := s.do("DELETE", "/v1/artifacts/"+id+"/notes/sent"+q, "")
		if code != want || strings.Contains(string(body), "The run failed") {
			s.t.Errorf("DELETE %s: %d %s, want %d and words of its own", q, code, body, want)
		}
	}
}

// notesRefused: a note too long, an empty one, an unknown artifact, a
// draft (never kept).
func (s *artifactServer) notesRefused(id string) {
	s.t.Helper()
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/v1/artifacts/" + id + "/notes/sent", `{"text":"` + strings.Repeat("x", 70<<10) + `"}`, http.StatusBadRequest},
		{"PUT", "/v1/artifacts/" + id + "/notes", `{"text":"bozza"}`, http.StatusMethodNotAllowed},
		{"POST", "/v1/artifacts/" + id + "/notes/sent", `{"text":" "}`, http.StatusBadRequest},
		{"GET", "/v1/artifacts/nope/notes", "", http.StatusNotFound},
	} {
		if code, _ := s.do(c.method, c.path, c.body); code != c.want {
			s.t.Errorf("%s %s: %d, want %d", c.method, c.path, code, c.want)
		}
	}
}

// notes sends body to the artifact id's notes at path, and answers them.
func (s *artifactServer) notes(method, id, path, body string) artifact.Notes {
	s.t.Helper()
	code, out := s.do(method, "/v1/artifacts/"+id+path, body)
	var n artifact.Notes
	if code != http.StatusOK || json.Unmarshal([]byte(out), &n) != nil {
		s.t.Fatalf("%s notes: %d %s", method, code, out)
	}
	return n
}
