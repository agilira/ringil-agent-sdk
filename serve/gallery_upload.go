// gallery_upload.go: media sent from the computer to the gallery
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agilira/ringil-agent-sdk/gallery"
)

// maxGalleryUpload bounds a file sent to the gallery: the gallery's own
// bound (gallery.Local.MaxSize) refuses one larger it allows less.
const maxGalleryUpload = 4 << 30

// galleryUpload keeps a file from the computer (the gallery's +, 12/12):
// POST /v1/gallery/upload?name=foto.png[&project=id], the file as the
// body (application/octet-stream). 201 with the item, or 200 with the
// one of the same content; sent from a project's gallery, linked to it.
func (s *Server) galleryUpload(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/octet-stream" {
		failure(w, http.StatusUnsupportedMediaType, fail(ErrInput, "send the file as application/octet-stream"))
		return
	}
	project, m, err := s.uploadProject(r.Context(), r)
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	release, ok := s.upload(w)
	if !ok {
		return
	}
	defer release()
	// the server's read timeout is for a request's JSON: a large file,
	// read from this computer, gets its own
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Minute))
	it, added, err := s.saveUpload(r.Context(), r.URL.Query().Get("name"), project, http.MaxBytesReader(w, r.Body, maxGalleryUpload), m)
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	code := http.StatusOK
	if added {
		code = http.StatusCreated
	}
	respond(w, code, it)
}

func (s *Server) uploadProject(ctx context.Context, r *http.Request) (string, gallery.Meta, error) {
	var m gallery.Meta
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		return "", m, nil
	}
	m.Projects = &[]string{project}
	return project, m, s.checkLinks(ctx, nil, m)
}

func (s *Server) saveUpload(ctx context.Context, name, project string, body io.Reader, m gallery.Meta) (gallery.Item, bool, error) {
	it, added, err := s.cfg.Gallery.Add(ctx, name, body, m)
	if err == nil && !added && project != "" && !gallery.InProject(it, project) {
		it, err = s.cfg.Gallery.Update(ctx, it.ID, gallery.Meta{Projects: new(append(slices.Clone(it.Projects), project))})
	}
	return it, added, err
}
