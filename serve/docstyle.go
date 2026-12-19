// docstyle.go: a document's style read and written from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"path/filepath"

	"github.com/agilira/ringil-agent-sdk/docstyle"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// maxStylePatch bounds a change of the style from the app.
const maxStylePatch = 64 << 10

// styleOf answers a document's style as the page lays it out: what its
// .style.json says over the default (the default alone when it says
// something wrong: docstyle.Parse), and its version, the file's digest
// ("" for none), which a change names (If-Match).
func (s *Server) styleOf(w http.ResponseWriter, r *http.Request) {
	a, ok := s.document(w, r)
	if !ok {
		return
	}
	files, err := revision.Read(a.Path)
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	raw := files[filepath.Base(revision.StyleOf(a.Path))]
	style, problems := docstyle.Parse([]byte(raw))
	respond(w, http.StatusOK, struct {
		Style    docstyle.Style     `json:"style"`
		Problems []docstyle.Problem `json:"problems,omitempty"`
		Version  string             `json:"version"`
	}{style, problems, etag(raw)})
}

// writeStyle changes a document's style from the app (the bar's fonts,
// 18/12): the body is a JSON merge patch (RFC 7386: a value set, null
// the default's again) over what the file says, so that the agent's
// settings stay and no default is written in; only over the version
// read (409 with the version now, 428 without one); refused whole when
// the style it makes has problems. A step of the person's.
func (s *Server) writeStyle(w http.ResponseWriter, r *http.Request) {
	a, ok := s.document(w, r)
	if !ok {
		return
	}
	read := r.Header.Get("If-Match")
	if read == "" {
		failure(w, http.StatusPreconditionRequired, fail(ErrInput, "say the version written over (If-Match)"))
		return
	}
	patch, ok := stylePatch(w, r)
	if !ok {
		return
	}
	release, ok := s.holdDocument(w, a)
	if !ok {
		return
	}
	defer release()
	before, err := revision.Read(a.Path)
	if err != nil {
		failure(w, revisionStatus(err), err)
		return
	}
	name := filepath.Base(revision.StyleOf(a.Path))
	if now := etag(before[name]); read != now {
		respond(w, http.StatusConflict, conflict{errorInfo(fail(ErrBusy, "the style changed since it was read")), now})
		return
	}
	data, ok := patched(w, before[name], patch)
	if !ok {
		return
	}
	after := maps.Clone(before)
	after[name] = string(data)
	if s.applyStep(w, r, a, revision.Author{By: revision.Person, Alone: true}, before, after) {
		respond(w, http.StatusOK, written{etag(after[name])})
	}
}

// patched is the style file raw with patch merged in, checked: its
// problems answered (false) when it has some.
func patched(w http.ResponseWriter, raw string, patch map[string]any) ([]byte, bool) {
	doc := map[string]any{}
	if len(bytes.TrimSpace([]byte(raw))) > 0 && json.Unmarshal([]byte(raw), &doc) != nil {
		failure(w, http.StatusConflict, fail(ErrInput, "the style's file is not JSON: the agent is to mend it"))
		return nil, false
	}
	mergePatch(doc, patch)
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		failure(w, http.StatusBadRequest, fail(ErrInput, "not a style"))
		return nil, false
	}
	if _, ps := docstyle.Parse(data); len(ps) > 0 {
		respond(w, http.StatusBadRequest, struct {
			Error    *ErrorInfo         `json:"error"`
			Problems []docstyle.Problem `json:"problems"`
		}{errorInfo(fail(ErrInput, ps[0].String())), ps})
		return nil, false
	}
	return append(data, '\n'), true
}

// mergePatch applies patch to doc as RFC 7386 says: an object merged
// into an object, null taking the key away, anything else set. An object
// merged into a value that is not one replaces it (then refused by the
// schema: red team 18/12, {"size":{"x":null}} took the size away); an
// object left empty where there was one is taken away.
func mergePatch(doc, patch map[string]any) {
	for k, v := range patch {
		switch v := v.(type) {
		case nil:
			delete(doc, k)
		case map[string]any:
			old := doc[k]
			inner, ok := old.(map[string]any)
			if !ok {
				inner = map[string]any{}
			}
			mergePatch(inner, v)
			if len(inner) == 0 && ok {
				delete(doc, k)
			} else {
				doc[k] = inner
			}
		default:
			doc[k] = v
		}
	}
}

// stylePatch reads the body: a JSON object of at most maxStylePatch.
func stylePatch(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	var patch map[string]any
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStylePatch))
	err := dec.Decode(&patch)
	if err == nil && dec.Decode(new(json.RawMessage)) != io.EOF {
		err = errors.New("more than one JSON value") // a body is one object
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		failure(w, http.StatusRequestEntityTooLarge, fail(ErrInput, "a style's change is at most 64 KiB"))
		return nil, false
	case err != nil || patch == nil:
		failure(w, http.StatusBadRequest, fail(ErrInput, "a style's change is a JSON object"))
		return nil, false
	}
	return patch, true
}
