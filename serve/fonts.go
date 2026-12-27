// fonts.go: the typefaces a document may take, for the app's picker
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"net/http"
	"strings"

	goerrors "github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/fonts"
)

// fontRoute is where the files of Google's families are served.
const fontRoute = "/v1/fonts/file"

// listFonts answers the typefaces: the computer's, then Google Fonts'
// (most used first; none without Config.Fonts).
func (s *Server) listFonts(w http.ResponseWriter, _ *http.Request) {
	out := struct {
		System []fonts.Family `json:"system"`
		Google []fonts.Family `json:"google"`
	}{fonts.System(), []fonts.Family{}}
	if s.cfg.Fonts != nil {
		out.Google = fonts.Google()
	}
	w.Header().Set("Cache-Control", "no-cache")
	respond(w, http.StatusOK, out)
}

// fontCSS answers the CSS of a family of Google's (?family=), its files
// served here; ?preview, its name alone, under "<family> preview".
func (s *Server) fontCSS(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Fonts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server keeps no fonts"))
		return
	}
	family := r.URL.Query().Get("family")
	get := s.cfg.Fonts.CSS
	if r.URL.Query().Has("preview") {
		get = s.cfg.Fonts.Preview
	}
	css, err := get(r.Context(), family)
	if err != nil {
		failure(w, fontStatus(err), err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/css; charset=utf-8")
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write([]byte(css))
}

// fontFile serves a file of a family's, fetched the first time.
func (s *Server) fontFile(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Fonts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server keeps no fonts"))
		return
	}
	fontAt(w, r, s.cfg.Fonts, r.PathValue("family"), r.PathValue("name"))
}

// fontAt answers with a file of a family's of kept.
func fontAt(w http.ResponseWriter, r *http.Request, kept *fonts.Cache, family, name string) {
	path, err := kept.File(r.Context(), family, name)
	if err != nil {
		failure(w, fontStatus(err), err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "font/woff2")
	if strings.HasSuffix(name, ".ttf") {
		h.Set("Content-Type", "font/ttf")
	}
	h.Set("Cache-Control", "private, max-age=31536000, immutable") // named by its address's digest
	h.Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, path) // #nosec G703 -- Cache.File: a catalog family's folder, a name of [0-9a-f]{24}.woff2|ttf, a regular file
}

func fontStatus(err error) int {
	switch {
	case goerrors.HasCode(err, fonts.ErrFont):
		return http.StatusNotFound
	case goerrors.HasCode(err, fonts.ErrFetch):
		return http.StatusBadGateway
	}
	return http.StatusInternalServerError
}

// routed is fonts serving its files here, at fontRoute; nil, none kept.
func routed(fonts *fonts.Cache) *fonts.Cache {
	if fonts != nil {
		fonts.Route = fontRoute
	}
	return fonts
}
