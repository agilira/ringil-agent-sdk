// gallery.go: the media a person kept, for the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	stderrors "errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/internal/collation"
)

// GalleryList is a page of the gallery, and whether this computer opens
// its files (Config.Open), as Artifacts.
type GalleryList struct {
	Open  bool           `json:"open"`
	Items []gallery.Item `json:"items"`
}

// galleryTypes are the gallery's filter: an SVG is an image.
var galleryTypes = map[string][]string{
	"image": {artifact.Image, artifact.SVG},
	"video": {artifact.Video},
	"audio": {artifact.Audio},
}

// galleryList is the gallery, of one type (?type=image|video|audio) or
// all, the bookmarked only (?saved=1), with words (?q=, in its title,
// tags or name), the bookmarked first and then the
// latest kept first, the latest written about, or by name (?sort=
// created|changed|name, as the app's other lists), a page at a time
// (?offset=&limit=, X-Total-Count): the app scrolls it without end.
func (s *Server) galleryList(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	q, err := readGalleryQuery(r.URL.Query())
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	items, err := s.cfg.Gallery.List(r.Context())
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	items = slices.DeleteFunc(items, func(it gallery.Item) bool {
		return !q.shows(it)
	})
	sortGallery(items, q.by)
	savedFirst(items)
	w.Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	respond(w, http.StatusOK, GalleryList{Open: s.cfg.Open != nil, Items: Page(items, q.offset, q.limit)})
}

// sortGallery sorts items (the latest saved first, as List gives them):
// the latest written about first, or by title as a person reads it;
// ties keep the latest saved first.
func sortGallery(items []gallery.Item, by string) {
	switch by {
	case "changed":
		slices.SortStableFunc(items, func(a, b gallery.Item) int { return b.Updated.Compare(a.Updated) })
	case "opened":
		slices.SortStableFunc(items, func(a, b gallery.Item) int {
			return lastSeen(b.Opened, b.Updated).Compare(lastSeen(a.Opened, a.Updated))
		})
	case "name":
		slices.SortStableFunc(items, func(a, b gallery.Item) int { return collation.Compare(a.Title, b.Title) })
	}
}

// savedFirst puts the bookmarked items first, each part in the order it
// has (15/12, Antonio: the bookmark is the gallery's pin).
func savedFirst(items []gallery.Item) {
	slices.SortStableFunc(items, func(a, b gallery.Item) int {
		switch {
		case a.Saved.IsZero() == b.Saved.IsZero():
			return 0
		case a.Saved.IsZero():
			return 1
		}
		return -1
	})
}

// galleryQuery is what a page of the gallery asks.
type galleryQuery struct {
	galleryFilter
	by            string
	offset, limit int
}

func readGalleryQuery(v url.Values) (galleryQuery, error) {
	q := galleryQuery{galleryFilter: galleryFilter{has: gallery.Matcher(v.Get("q")), project: v.Get("project")}, by: v.Get("sort")}
	var ok bool
	if q.kinds, ok = galleryTypes[v.Get("type")]; !ok && v.Get("type") != "" {
		return q, fail(ErrInput, "type is image, video or audio")
	}
	switch q.by {
	case "", "created", "changed", "name", "opened":
	default:
		return q, fail(ErrInput, "sort is opened, created, changed or name")
	}
	switch v.Get("saved") {
	case "", "0":
	case "1":
		q.saved = true
	default:
		return q, fail(ErrInput, "saved is 1 or 0")
	}
	var err error
	q.offset, q.limit, err = ListPage(v)
	return q, err
}

// gallerySave keeps an artifact's file in the gallery ({"artifact", and
// "title", "tags" if written}): 201 with the item, or 200
// with the one the same content already is.
func (s *Server) gallerySave(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	var in struct {
		Artifact string `json:"artifact"`
		gallery.Meta
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.checkLinks(r.Context(), nil, in.Meta); err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	if s.cfg.Artifacts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server keeps no artifacts"))
		return
	}
	a, err := s.cfg.Artifacts.Get(r.Context(), in.Artifact)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	it, added, err := s.cfg.Gallery.Save(r.Context(), a, in.Meta)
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

func (s *Server) galleryOne(w http.ResponseWriter, r *http.Request) {
	if it, ok := s.galleryItem(w, r); ok {
		respond(w, http.StatusOK, it)
	}
}

// galleryUpdate writes the title, the tags, the projects, the colour or
// the bookmark given.
func (s *Server) galleryUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	var m gallery.Meta
	if !readJSON(w, r, &m) {
		return
	}
	before, err := s.cfg.Gallery.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	if err := s.checkLinks(r.Context(), before.Projects, m); err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	it, err := s.cfg.Gallery.Update(r.Context(), before.ID, m)
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	// renamed only when its name changed: a window saving its tags sends
	// its name too (audit 12/12)
	if it.Title != before.Title {
		s.renameAlike(r.Context(), it.SHA256, it.Title)
	}
	respond(w, http.StatusOK, it)
}

// checkLinks refuses a project m links that is not there (or archived);
// those linked already stay, as a chat stays in its archived project.
func (s *Server) checkLinks(ctx context.Context, had []string, m gallery.Meta) error {
	if m.Projects == nil {
		return nil
	}
	for _, p := range *m.Projects {
		if p = strings.TrimSpace(p); p == "" || slices.Contains(had, p) {
			continue
		}
		if err := s.checkProject(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// galleryPoster keeps a video's frame, drawn by the app (a JPEG, the
// body), as its picture in the grid.
func (s *Server) galleryPoster(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "image/jpeg" {
		failure(w, http.StatusUnsupportedMediaType, fail(ErrInput, "send the frame as image/jpeg"))
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, gallery.MaxPosterBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if stderrors.As(err, &tooBig) {
			failure(w, http.StatusRequestEntityTooLarge, fail(ErrInput, "the frame is larger than 4 MiB"))
			return
		}
		failure(w, http.StatusBadRequest, fail(ErrInput, "the frame was not received whole"))
		return
	}
	it, err := s.cfg.Gallery.SetPoster(r.Context(), r.PathValue("id"), data)
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	respond(w, http.StatusOK, it)
}

// galleryRemove deletes the item and its copy; the artifact it came
// from stays.
func (s *Server) galleryRemove(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	if err := s.cfg.Gallery.Remove(r.Context(), r.PathValue("id")); err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// galleryContent sends the copy, in the ranges a player asks, as itself
// (an SVG in a sandbox that runs nothing), or as a download (?download).
// Its address names its content: the browser keeps it.
func (s *Server) galleryContent(w http.ResponseWriter, r *http.Request) {
	it, ok := s.galleryItem(w, r)
	if !ok {
		return
	}
	f, thumb, err := s.galleryFile(r.Context(), it, r.URL.Query())
	if err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	defer func() { _ = f.Close() }()
	h := w.Header()
	it = servedAs(h, it, thumb, r.URL.Query())
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	switch {
	case r.URL.Query().Has("download") || (it.Kind != artifact.SVG && !artifact.Inline(it.MediaType)):
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+downloadName(it.Name)+`"`)
	case it.Kind == artifact.SVG:
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Content-Security-Policy", svgCSP)
	default:
		h.Set("Content-Type", it.MediaType)
	}
	http.ServeContent(w, r, "", time.Time{}, f)
}

// servedAs is the item as it is answered: a copy's type (thumb), a sized
// copy's name; how long the browser keeps it.
func servedAs(h http.Header, it gallery.Item, thumb string, q url.Values) gallery.Item {
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	if thumb != "" {
		it.MediaType = thumb // the copy's own type
	}
	if q.Has("size") || q.Has("webp") {
		// a sized copy's address does not name the way it is made: asked
		// again each time (it is kept, made once)
		h.Set("Cache-Control", "private, no-cache")
		it.Name = sizedName(it, q.Get("size"), it.MediaType)
	}
	return it
}

// galleryFile is the file answered: with ?thumb=ThumbVersion the
// picture's small copy for the grid (its media type said), where it has
// one; with ?size= (gallery.Sizes) or ?webp the picture at that size
// (its own where not said), as a WebP with ?webp; else the item's
// (another version's address too: never a copy made another way kept
// under it).
func (s *Server) galleryFile(ctx context.Context, it gallery.Item, q url.Values) (*os.File, string, error) {
	if q.Has("size") || q.Has("webp") {
		return s.gallerySized(ctx, it, q)
	}
	if q.Get("thumb") == gallery.ThumbVersion && !q.Has("download") {
		f, kind, ok, err := s.cfg.Gallery.Thumb(ctx, it)
		switch {
		case err != nil && !errors.HasCode(err, gallery.ErrInput):
			return nil, "", err
		case ok:
			return f, kind, nil
		case it.Kind == artifact.Video:
			// never a video's bytes kept by the browser as its picture
			// (audit 12/12)
			const none = "no frame kept of this video"
			return nil, "", errors.New(gallery.ErrNotFound, none).WithUserMessage(none)
		} // none, or a picture not read here (damaged): the item's file
	}
	f, err := s.cfg.Gallery.Open(it)
	return f, "", err
}

// gallerySized is the item's picture at ?size=, as a WebP with ?webp, or
// its own file where that is the one.
func (s *Server) gallerySized(ctx context.Context, it gallery.Item, q url.Values) (*os.File, string, error) {
	f, kind, ok, err := s.cfg.Gallery.Sized(ctx, it, cmp.Or(q.Get("size"), "original"), q.Has("webp"))
	if err != nil || ok {
		return f, kind, err
	}
	f, err = s.cfg.Gallery.Open(it)
	return f, "", err
}

// sizedName is the name of the item at size in kind, downloaded: its
// own, its long side after it and the kind's extension (post-1600.webp);
// its own name where it is its own size and kind (post.jpeg stays so).
func sizedName(it gallery.Item, size, kind string) string {
	ext := gallery.Ext(kind)
	side := gallery.Sizes[size]
	smaller := side > 0 && side < max(it.Width, it.Height)
	if ext == "" || (!smaller && kind == it.MediaType) {
		return it.Name
	}
	base := strings.TrimSuffix(it.Name, filepath.Ext(it.Name))
	if smaller {
		base += "-" + strconv.Itoa(side)
	}
	return base + ext
}

// galleryOpen opens the copy with the computer's program, or its folder
// ({"folder": true}): only where the host opens files (Config.Open).
func (s *Server) galleryOpen(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Open == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server opens no files: download it"))
		return
	}
	var in struct {
		Folder bool `json:"folder"`
	}
	if !readOptionalJSON(w, r, &in, 1<<10) {
		return
	}
	it, ok := s.galleryItem(w, r)
	if !ok {
		return
	}
	if err := s.cfg.Open(s.cfg.Gallery.Path(it), in.Folder); err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, err.Error()))
		return
	}
	if !in.Folder {
		_, _ = s.cfg.Gallery.Opened(r.Context(), it.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// galleryViewed says a person looked at it in the app (shown, played,
// downloaded): the gallery's order by the last opened (12/12).
func (s *Server) galleryViewed(w http.ResponseWriter, r *http.Request) {
	if !s.keepsGallery(w) {
		return
	}
	if _, err := s.cfg.Gallery.Opened(r.Context(), r.PathValue("id")); err != nil {
		failure(w, galleryStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// galleryItem is the item the path names.
func (s *Server) galleryItem(w http.ResponseWriter, r *http.Request) (gallery.Item, bool) {
	if !s.keepsGallery(w) {
		return gallery.Item{}, false
	}
	it, err := s.cfg.Gallery.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, galleryStatus(err), err)
		return gallery.Item{}, false
	}
	return it, true
}

// keepsGallery answers 404 where the server keeps no gallery.
func (s *Server) keepsGallery(w http.ResponseWriter) bool {
	if s.cfg.Gallery == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server keeps no gallery"))
		return false
	}
	return true
}

// keptInGallery is the gallery's item of each content, by its SHA-256:
// an artifact listed says it is kept, and whether bookmarked (the app's
// menu: Bookmark or Remove bookmark). Empty without a gallery, or when
// it cannot be read.
func (s *Server) keptInGallery(ctx context.Context) map[string]gallery.Item {
	kept := map[string]gallery.Item{}
	if s.cfg.Gallery == nil {
		return kept
	}
	items, err := s.cfg.Gallery.List(ctx)
	if err != nil {
		return kept
	}
	for _, it := range items {
		kept[it.SHA256] = it
	}
	return kept
}

func galleryStatus(err error) int {
	switch {
	case errors.HasCode(err, gallery.ErrNotFound):
		return http.StatusNotFound
	case errors.HasCode(err, gallery.ErrInput):
		return http.StatusBadRequest
	}
	return status(err)
}
