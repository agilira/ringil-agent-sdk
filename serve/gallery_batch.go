// gallery_batch.go: several items of the gallery deleted at once (the
// app's selection in its list)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/agilira/ringil-agent-sdk/gallery"
)

// GalleryBatch is one change to several items: those named (IDs), or all
// those a list shows (All: its type, its words, its project, the
// bookmarked only). Delete
// deletes them for good (the gallery holds and deletes, 12/12); unlink
// takes them out of Project only: a project's page never deletes (12/12,
// Antonio: the gallery is the person's vault).
type GalleryBatch struct {
	Action string `json:"action"`
	// Project is the one unlink takes them out of.
	Project string   `json:"project,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	All     *struct {
		Type    string `json:"type,omitempty"`
		Q       string `json:"q,omitempty"`
		Project string `json:"project,omitempty"`
		Saved   bool   `json:"saved,omitempty"`
	} `json:"all,omitempty"`
}

func (b GalleryBatch) check() error {
	switch {
	case b.Action != "delete" && b.Action != "unlink":
		return fail(ErrInput, "action is delete or unlink")
	case (b.Action == "unlink") == (strings.TrimSpace(b.Project) == ""):
		return fail(ErrInput, "unlink names its project, and only unlink")
	case (len(b.IDs) == 0) == (b.All == nil):
		return fail(ErrInput, "name the items (ids) or all of a list (all), one of them")
	case len(b.IDs) > maxBatch:
		return fail(ErrInput, "at most 1000 items at once")
	}
	return nil
}

// galleryBatch deletes the items chosen: {"done","ids","failed"}, as a
// batch of conversations answers.
func (s *Server) galleryBatch(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	var in GalleryBatch
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.check(); err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	ids, err := s.galleryChosen(r.Context(), in)
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	// at once, under one lock (audit 12/12); the client gone, it ends
	// all the same, as begun
	ctx := context.WithoutCancel(r.Context())
	var gone []string
	if in.Action == "unlink" {
		gone, err = s.cfg.Gallery.Unlink(ctx, ids, in.Project)
	} else {
		gone, err = s.cfg.Gallery.RemoveMany(ctx, ids)
	}
	if gone == nil {
		gone = []string{}
	}
	done := BatchDone{IDs: gone, Failed: []BatchFailed{}}
	for _, id := range ids {
		if !slices.Contains(gone, id) {
			done.Failed = append(done.Failed, galleryFailed(id, err, in.Action))
		}
	}
	done.Done = len(done.IDs)
	respond(w, http.StatusOK, done)
}

// galleryChosen is the items a batch names: its ids, or those its list
// shows (the list's own filter, every page).
func (s *Server) galleryChosen(ctx context.Context, b GalleryBatch) ([]string, error) {
	if b.All == nil {
		return uniqueIDs(b.IDs), nil
	}
	kinds, ok := galleryTypes[b.All.Type]
	if !ok && b.All.Type != "" {
		return nil, fail(ErrInput, "type is image, video or audio")
	}
	items, err := s.cfg.Gallery.List(ctx)
	if err != nil {
		return nil, err
	}
	f := galleryFilter{kinds: kinds, has: gallery.Matcher(b.All.Q), project: b.All.Project, saved: b.All.Saved}
	var ids []string
	for _, it := range items {
		if f.shows(it) {
			ids = append(ids, it.ID)
		}
	}
	return ids, nil
}

// galleryFilter is what a list of the gallery shows: of kinds (nil:
// any), with words, of a project, the bookmarked only.
type galleryFilter struct {
	kinds   []string
	project string
	saved   bool
	// has: the words are in it (gallery.Matcher)
	has func(gallery.Item) bool
}

func (f galleryFilter) shows(it gallery.Item) bool {
	return (f.kinds == nil || slices.Contains(f.kinds, it.Kind)) && f.has(it) &&
		(f.project == "" || gallery.InProject(it, f.project)) && (!f.saved || !it.Saved.IsZero())
}

// galleryFailed is an item not deleted, in the API's words: none there,
// or the error that stopped the batch.
func galleryFailed(id string, err error, action string) BatchFailed {
	code, message := gallery.ErrNotFound, "no such item in the gallery"
	switch {
	case err != nil:
		code, message = gallery.ErrIO, "cannot "+action+" it"
	case action == "unlink":
		message = "no such item in this project"
	}
	return BatchFailed{ID: id, Code: string(code), Error: message}
}
