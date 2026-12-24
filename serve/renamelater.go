// renamelater.go: what a run renames takes its name when the run is over
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// laterName is a title a run gave to an artifact: a title is a file's or a
// folder's name, and the run, its workers and its images still write by the
// name it has. Renamed at once, the work was split in two folders (audit
// 24/12).
type laterName struct {
	id, query, title string
	to               string // its path then
}

// renamesNow: a, whose files of tells, can take the name title now, at the
// path to. Else it has answered: refused, when a chat works there or
// the run gives to to another; or taken in, by the run that asks (Inside), for when
// it is over (renameAtEnd).
func (s *Server) renamesNow(w http.ResponseWriter, r *http.Request, a artifact.Artifact, title, to string, of func(path string) bool) bool {
	j, _ := r.Context().Value(jobKey{}).(*job)
	own := ConversationOf(r.Context())
	if s.busy(context.WithoutCancel(r.Context()), own, of) {
		failure(w, http.StatusConflict, fail(ErrBusy, "a session is working on it: rename it when it is done"))
		return false
	}
	if own == "" || j.over() {
		return true
	}
	if j.namesTo(a.ID, to) {
		failure(w, http.StatusConflict, taken())
		return false
	}
	j.renameLater(laterName{id: a.ID, query: r.URL.RawQuery, title: title, to: to})
	respond(w, http.StatusAccepted, Artifact{Artifact: a, Later: true})
	return false
}

// over: j's agent and its workers are done, and what it named is renamed.
func (j *job) over() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.naming
}

// namesTo: j has given the path to to another than id already.
func (j *job) namesTo(id, to string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, l := range j.later {
		if l.id != id && strings.EqualFold(l.to, to) {
			return true
		}
	}
	return false
}

// renameLater keeps l, over the one before it of the same artifact and scope.
func (j *job) renameLater(l laterName) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for i, x := range j.later {
		if x.id == l.id && x.query == l.query {
			j.later[i] = l
			return
		}
	}
	j.later = append(j.later, l)
}

// cancelLater drops a pending rename of id and query when renamed back to its
// original on-disk name before the run ends.
func (j *job) cancelLater(id, query string) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.naming {
		return
	}
	out := j.later[:0]
	for _, x := range j.later {
		if x.id != id || x.query != query {
			out = append(out, x)
		}
	}
	j.later = out
}

// cancelRename clears a pending deferred rename on r's job, if any.
func (s *Server) cancelRename(r *http.Request, id string) {
	j, _ := r.Context().Value(jobKey{}).(*job)
	j.cancelLater(id, r.URL.RawQuery)
}

// nextLater is the next to rename, with its ID as it is now.
func (j *job) nextLater() (laterName, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.naming = true
	if len(j.later) == 0 {
		return laterName{}, false
	}
	l := j.later[0]
	j.later = j.later[1:]
	return l, true
}

// renameAtEnd gives what j named its names, its agent and workers done; the
// app follows their files as when a chat moves. One that cannot be (another
// chat works on it by now) keeps the name it had.
func (s *Server) renameAtEnd(ctx context.Context, j *job) {
	ctx = context.WithoutCancel(ctx)
	for {
		l, ok := j.nextLater()
		if !ok {
			return
		}
		data, err := s.Inside(ctx, http.MethodPatch, "/v1/artifacts/"+url.PathEscape(l.id)+"?"+l.query, map[string]string{"title": l.title})
		var now Artifact
		if err != nil || json.Unmarshal(data, &now) != nil || len(now.Moved) == 0 {
			continue
		}
		j.moved(ConversationMoved{Project: ProjectOf(ctx), Moved: []MovedWork{}, Kept: []KeptWork{}, IDs: now.Moved})
	}
}
