// artifacts.go: the files the agents made, for the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/internal/collation"
	"github.com/agilira/ringil-agent-sdk/internal/match"
	"github.com/agilira/ringil-agent-sdk/trash"
)

// Artifact is a file an agent made, as the app lists it: where it was
// made and whether it is still there as it was (artifact.Present,
// Changed, Missing).
type Artifact struct {
	artifact.Artifact
	// ConversationTitle is the title of the conversation it was made in
	// (its Scope), "" without one.
	ConversationTitle string `json:"conversation_title,omitzero"`
	// Project is the project of that conversation, "" none: a chat
	// started from it opens there (13/12).
	Project string `json:"project,omitzero"`
	State   string `json:"state"`
	// Version is the file as it is now (artifact.VersionOf): a view reads
	// the file again when it changes.
	Version string `json:"version,omitzero"`
	// Category is what it holds, as the app shows and filters it
	// (artifact.CategoryOf): document, web, media...
	Category string `json:"category"`
	// Gallery is the gallery's item of the same content, "" none (a
	// media made is kept as it is made); GallerySaved: that item is
	// bookmarked, the media's menu says so (15/12).
	Gallery      string `json:"gallery,omitzero"`
	GallerySaved bool   `json:"gallery_saved,omitzero"`
	// Shape is a media's width, height and length, from its file: the
	// app gives it its place before it loads.
	artifact.Shape
	// Look is what its card draws of it (a page's colours, a document's
	// heading and first lines), on the Artifacts page only: read for the
	// page of the list asked, never for a whole list (14/12).
	Look *artifact.Look `json:"look,omitempty"`
	// Preview names the picture its card shows, on the Artifacts page only
	// (GET preview?v=), "" none; PreviewDue: the file is another since, the
	// app asks for a new one (POST preview).
	Preview    string `json:"preview,omitzero"`
	PreviewDue bool   `json:"preview_due,omitzero"`
	// Work is the work it is a file of (a text's: a page, a document,
	// code), nil a media's: what the app names, renames and deletes.
	Work *Work `json:"work,omitempty"`
	// Moves are the projects its work can be moved into (a work of the
	// working folder itself; 13/12): none, it stays where it is.
	Moves []string `json:"moves,omitempty"`
	// Moved, in the answer of a rename or a move that moved files (a
	// file renamed, a work's folder renamed or moved: an ID is its
	// place's), is each moved row's new ID by its old, every chat's: the
	// app follows its open tabs by it (T2).
	Moved map[string]string `json:"moved,omitempty"`
	// Later, in the answer of a rename a run asked (202): done when the run
	// is over.
	Later bool `json:"later,omitempty"`
}

// listedArtifact is a as the app lists it, made in conv; kept is the
// gallery's item of each content (keptInGallery). What only its file says is
// left to readFile.
func (s *Server) listedArtifact(a artifact.Artifact, conv ConversationInfo, kept map[string]gallery.Item, works listedWorks, folders map[string]ProjectFolder) Artifact {
	work := works.of(a)
	return Artifact{
		Work:              work,
		Artifact:          a,
		ConversationTitle: conv.Title,
		Project:           cmp.Or(projectAt(a.Path, folders), conv.Project),
		Moves:             s.moves(workFolder(work), folders),
		Category:          string(artifact.CategoryOf(a.Kind, a.Path)),
		Gallery:           kept[a.SHA256].ID,
		GallerySaved:      !kept[a.SHA256].Saved.IsZero(),
	}
}

// readFile adds to a what its file says now: its state, its version, its
// shape. The file is read whole for it: for the rows shown, never for every
// one there is (28/12: one row asked read all the user's files).
func (s *Server) readFile(a *Artifact, works listedWorks) {
	// the folder as the list already has it: never the works read again
	// for each one listed
	dir := ""
	if w, ok := workIn(a.Artifact, works.all); ok {
		dir = w.Dir
	}
	a.Version, _ = s.pageVersion(a.Artifact, dir)
	a.State = artifact.StateOf(a.Artifact)
	a.Shape = s.shapes.of(a.Artifact, a.Version)
}

// Artifacts is a list of them, and whether this computer opens them
// (Config.Open): on one's own, the app opens a file and shows its
// folder; in a container it downloads it instead.
type Artifacts struct {
	Open      bool       `json:"open"`
	Artifacts []Artifact `json:"artifacts"`
}

// maxShown bounds a file the app shows or downloads; maxEmailPage the
// page of an email, its pictures in it (11/12: within maxShown, one
// picture named a thousand times made a page of gigabytes).
const (
	maxShown     = 256 << 20
	maxEmailPage = 32 << 20
)

// pageCSP is a page's when the app shows it: a sandbox of no origin,
// running its own scripts and styles but reaching nothing, not even this
// server, but for its typefaces (pagePolicy; 27/12); its scripts beside it
// come in as data: URLs (13/12).
const (
	pageCSP = "sandbox allow-scripts allow-forms; form-action 'none'; default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:"
	svgCSP  = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:"
	// emailCSP is an email's page: someone else's HTML, as a mail
	// reader shows it, its styles and its pictures in it, but no script
	// (11/12).
	emailCSP = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:"
)

// ListArtifacts lists the artifacts of a conversation, every one's for
// "", the latest first.
func (s *Server) ListArtifacts(ctx context.Context, conversation string) (Artifacts, error) {
	out, works, err := s.unreadArtifacts(ctx, conversation)
	for i := range out.Artifacts {
		s.readFile(&out.Artifacts[i], works)
	}
	return out, err
}

// unreadArtifacts is ListArtifacts before readFile, and the works it needs.
func (s *Server) unreadArtifacts(ctx context.Context, conversation string) (Artifacts, listedWorks, error) {
	out := Artifacts{Open: s.cfg.Open != nil, Artifacts: []Artifact{}}
	if s.cfg.Artifacts == nil {
		return out, listedWorks{}, nil
	}
	list, err := s.cfg.Artifacts.List(ctx, conversation)
	if err != nil {
		return out, listedWorks{}, err
	}
	convs := map[string]ConversationInfo{}
	if all, err := s.Conversations(ctx); err == nil {
		for _, c := range all {
			convs[c.ID] = c
		}
	}
	kept, works, folders := s.keptInGallery(ctx), s.works(ctx), s.projectFolders(ctx)
	for _, a := range list {
		out.Artifacts = append(out.Artifacts, s.listedArtifact(a, convs[a.Scope], kept, works, folders))
	}
	return out, works, nil
}

// allArtifacts is every document an agent made (never a media: its
// chat shows it, the gallery keeps it), of one project (?project=) or
// every one's, of one category (?type=) or all, with words in its title,
// its work's or its chat's (?q=), in
// the order asked (?sort=: changed, the default, created, name), a page
// at a time (?offset=, ?limit=, as the conversations): the count of them
// in X-Total-Count.
func (s *Server) allArtifacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	by, err := artifactOrder(q.Get("sort"))
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	only, err := artifactCategory(q.Get("type"))
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	offset, limit, err := ListPage(q)
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	list, works, err := s.unreadArtifacts(r.Context(), "")
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	project, has := q.Get("project"), match.Finder(q.Get("q"))
	list.Artifacts = slices.DeleteFunc(cardsOf(list.Artifacts), func(a Artifact) bool {
		return artifactHidden(a, only, project) || !titled(a, has)
	})
	sortArtifacts(list.Artifacts, by)
	w.Header().Set("X-Total-Count", strconv.Itoa(len(list.Artifacts)))
	list.Artifacts = Page(list.Artifacts, offset, limit)
	for i := range list.Artifacts {
		s.readFile(&list.Artifacts[i], works)
		a := list.Artifacts[i]
		if look := s.looks.of(a.Artifact, a.Version, workFolder(a.Work)); !look.Empty() {
			list.Artifacts[i].Look = &look
		}
		s.readPreview(&list.Artifacts[i])
	}
	respond(w, http.StatusOK, list)
}

func artifactCategory(v string) (artifact.Category, error) {
	if v == "" {
		return "", nil
	}
	c, ok := artifact.ParseCategory(v)
	if !ok || c.Media() {
		return "", fail(ErrInput, "type is one of document, web, data, code, archive, other")
	}
	return c, nil
}

// titled: a's title, its work's and its chat's have the words searched
// (match.Finder).
func titled(a Artifact, has func(...string) bool) bool {
	work := ""
	if a.Work != nil {
		work = a.Work.Title
	}
	return has(a.Title, work, a.ConversationTitle)
}

func artifactHidden(a Artifact, only artifact.Category, project string) bool {
	c := artifact.Category(a.Category)
	return !artifact.Written(a.Artifact) || (only != "" && c != only) || (project != "" && a.Project != project)
}

// onePerFile is list with one row per file (12/12, Antonio: the same
// thing never twice in a list): of those anchored by more than one chat,
// the one written last (the file as it is now), opened when any was and
// made when the first was. The order is list's.
func onePerFile(list []Artifact) []Artifact {
	row := map[string]Artifact{}
	for _, a := range list {
		was, ok := row[a.Path]
		if !ok {
			row[a.Path] = a
			continue
		}
		latest, other := was, a
		if a.Updated.After(was.Updated) {
			latest, other = a, was
		}
		if other.Opened.After(latest.Opened) {
			latest.Opened = other.Opened
		}
		if other.Created.Before(latest.Created) {
			latest.Created = other.Created
		}
		row[a.Path] = latest
	}
	out := list[:0]
	for _, a := range list {
		if r := row[a.Path]; r.ID == a.ID {
			out = append(out, r)
		}
	}
	return out
}

// artifactOrder reads ?sort= of the artifacts: "" is "changed".
func artifactOrder(word string) (string, error) {
	switch word {
	case "", "changed":
		return "changed", nil
	case "created", "name", "opened":
		return word, nil
	}
	return "", fail(ErrInput, "sort is opened, changed, created or name")
}

// lastSeen is when a person last met a file: opened, else changed (made,
// at the least), whichever is the later (12/12).
func lastSeen(opened, updated time.Time) time.Time {
	if opened.After(updated) {
		return opened
	}
	return updated
}

// sortArtifacts sorts list: the latest changed first, the latest made
// first, or by title as a person reads it (case and accents aside); ties
// keep the latest changed first.
func sortArtifacts(list []Artifact, by string) {
	slices.SortStableFunc(list, func(a, b Artifact) int {
		n := 0
		switch by {
		case "created":
			n = b.Created.Compare(a.Created)
		case "opened":
			n = lastSeen(b.Opened, b.Updated).Compare(lastSeen(a.Opened, a.Updated))
		case "name":
			n = collation.Compare(a.Named(), b.Named())
		}
		if n == 0 {
			n = b.Updated.Compare(a.Updated)
		}
		return n
	})
}

// oneArtifact is an artifact as the list has it: the app's page on one
// that is not among the list's page.
func (s *Server) oneArtifact(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.anchored(w, r); ok {
		s.answer(w, r, a, http.StatusOK, nil)
	}
}

func (s *Server) conversationArtifacts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.cfg.Store != nil && !s.exists(r.Context(), id) {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no conversation "+id))
		return
	}
	list, err := s.ListArtifacts(r.Context(), id)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	respond(w, http.StatusOK, list)
}

// anchored is the artifact the path names.
func (s *Server) anchored(w http.ResponseWriter, r *http.Request) (artifact.Artifact, bool) {
	if s.cfg.Artifacts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server keeps no artifacts"))
		return artifact.Artifact{}, false
	}
	a, err := s.cfg.Artifacts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		failure(w, artifactStatus(err), err)
		return artifact.Artifact{}, false
	}
	if a.Sent && !looks(r) {
		err := fail(ErrInput, "a file sent stays as it was sent")
		failure(w, http.StatusConflict, err)
		return artifact.Artifact{}, false
	}
	return a, true
}

// looks: r changes neither the file nor what is said of it.
func looks(r *http.Request) bool {
	last := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
	return r.Method == http.MethodGet || r.Method == http.MethodHead ||
		(r.Method == http.MethodPost && (last == "viewed" || last == "open" || last == "preview"))
}

// artifactContent answers the file's bytes, never as a page of this
// origin: an image or a PDF as itself, a page (?view) in a sandbox of no
// origin, other text as plain text, anything else (or ?download) as a
// download.
func (s *Server) artifactContent(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if streamed(a.Kind) && (artifact.Inline(a.MediaType) || r.URL.Query().Has("download")) {
		s.playArtifact(w, r, a)
		return
	}
	data, changed, err := artifact.Read(a, maxShown)
	if err != nil {
		failRead(w, r.URL.Query(), a, err)
		return
	}
	if emailHead(w, a, data, r.URL.Query()) {
		return
	}
	h := w.Header()
	if changed {
		h.Set("X-Artifact-Changed", "1")
	}
	contentHeaders(h, a, r.URL.Query())
	if a.Kind == artifact.Markdown {
		h.Set("ETag", etag(string(data))) // the very text read: a save writes over it (PUT, If-Match)
	}
	s.keptPage(r.Context(), h, a, r.URL.Query())
	s.answerShown(w, r, a, data)
}

// answerShown answers what a's bytes show, or that it is the same as the
// app keeps (revalidated).
func (s *Server) answerShown(w http.ResponseWriter, r *http.Request, a artifact.Artifact, data []byte) {
	at := s.fontsAt(r)
	if a.Kind == artifact.HTML && r.URL.Query().Has("view") && !r.URL.Query().Has("download") {
		w.Header().Set("Content-Security-Policy", pagePolicy(at))
	}
	if officeViewing(a, r.URL.Query()) {
		data = s.officeView(w.Header(), r, a.Path, data)
	}
	data = s.shown(a, data, r.URL.Query(), at)
	if revalidated(w, r, data) {
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // #nosec G705 -- never a page of this origin: a sandbox CSP of no origin, nosniff
}

// failRead answers why a's bytes could not be read: a framed Office view
// gets the HTML postMessage page instead of JSON.
func failRead(w http.ResponseWriter, q url.Values, a artifact.Artifact, err error) {
	if officeViewing(a, q) {
		notShown(w, artifactStatus(err))
		return
	}
	failure(w, artifactStatus(err), err)
}

// officeViewing reports whether the request asks to show an Office artifact in its page.
func officeViewing(a artifact.Artifact, q url.Values) bool {
	return isOffice(a) && q.Has("view") && !q.Has("download")
}

// shown is what a view shows of a file's bytes: a page with its pictures
// in it, its typefaces asked at that address (withFonts), an email as the
// page it reads as; else the bytes as they are.
func (s *Server) shown(a artifact.Artifact, data []byte, q url.Values, at string) []byte {
	if a.Kind == artifact.Email && q.Has("view") && !q.Has("download") {
		return artifact.EmailPage(data, maxEmailPage)
	}
	return s.withAssets(a, data, q, at)
}

// revalidated tags a view (?view) by what it shows, its site's files in
// it, and lets the app keep it while that stays the same: asked with its
// tag, it answers that nothing changed (20/12, Antonio: the Artifacts
// page drew each card's page again at each visit). A file read as it is
// (no view, a download) is never kept.
func revalidated(w http.ResponseWriter, r *http.Request, data []byte) bool {
	q := r.URL.Query()
	if !q.Has("view") || q.Has("download") {
		return false
	}
	h := w.Header()
	tag := viewTag(data)
	h.Set("ETag", tag)
	if h.Get("Cache-Control") == "no-store" {
		h.Set("Cache-Control", "no-cache")
	}
	if !matchesTag(r.Header.Get("If-None-Match"), tag) {
		return false
	}
	w.WriteHeader(http.StatusNotModified)
	return true
}

// matchesTag reports whether an If-None-Match header matches tag,
// handling weak validators (W/) and comma-separated lists (RFC 9110).
func matchesTag(header, tag string) bool {
	if header == "" {
		return false
	}
	for part := range strings.SplitSeq(header, ",") {
		cand := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "W/"))
		if cand == "*" || cand == tag {
			return true
		}
	}
	return false
}

// viewTag is a view's tag: its bytes' digest, as etag's of a text (the
// same for a document's text), read from the bytes as they are, never
// copied (audit 20/12: a page's pictures in it are large).
func viewTag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// emailHead answers an email's head (?headers), as JSON: the app shows it
// over the page, out of the email's reach (11/12).
func emailHead(w http.ResponseWriter, a artifact.Artifact, data []byte, q url.Values) bool {
	if a.Kind != artifact.Email || !q.Has("headers") {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, artifact.EmailHeaders(data))
	return true
}

// keptPage lets the app keep an email's or HTML page's view while its file
// (and, for HTML, its folder's assets) stays as it is: the address names
// the version it was made of (?v), and matching the current version means
// the same rendered page (11/12 email; 21/12 HTML previews).
func (s *Server) keptPage(ctx context.Context, h http.Header, a artifact.Artifact, q url.Values) {
	if !q.Has("view") || q.Has("download") {
		return
	}
	v := q.Get("v")
	if v == "" {
		return
	}
	if cur, ok := s.pageVersion(a, s.workDir(ctx, a)); ok && v == cur {
		h.Set("Cache-Control", "private, max-age=86400")
	}
}

// streamed: the kinds sent from the file as it is read, never whole in
// memory: a video, a sound, a picture (11/12: each picture shown was
// read whole and its SHA-256 computed again).
func streamed(kind string) bool { return artifact.Played(kind) || kind == artifact.Image }

// playArtifact sends a video, a sound or a picture in the ranges asked,
// read from the file as it goes, never whole: a seek reads only its
// part. No modification time: the file may be rewritten in place, and a
// range of the old must not join one of the new. Not hashed to say it
// changed (audit 11/12: each picture read twice; the app lists the state).
func (s *Server) playArtifact(w http.ResponseWriter, r *http.Request, a artifact.Artifact) {
	f, err := artifact.Open(a)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	defer func() { _ = f.Close() }()
	h := w.Header()
	contentHeaders(h, a, r.URL.Query())
	keptMedia(h, a, r.URL.Query())
	http.ServeContent(w, r, "", time.Time{}, f)
}

// keptMedia lets the app keep a media while its file stays as it is:
// its address names the version it was listed at (?v), and the file now
// is that version (11/12: each picture, each video, read again at each
// view). An edited file is another version: another address.
func keptMedia(h http.Header, a artifact.Artifact, q url.Values) {
	if v := q.Get("v"); v != "" && v == artifact.VersionOf(a) && !q.Has("download") {
		h.Set("Cache-Control", "private, max-age=86400")
	}
}

// contentHeaders say how the browser takes a's bytes: never from a cache,
// as the file may be rewritten under the same address.
func contentHeaders(h http.Header, a artifact.Artifact, q url.Values) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	switch {
	case q.Has("download"):
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+downloadName(a.Path)+`"`)
	case artifact.Inline(a.MediaType): // an image, a video, a sound or a PDF: they run nothing of this origin
		h.Set("Content-Type", a.MediaType)
		if a.MediaType == "application/pdf" {
			h.Del("Content-Security-Policy") // the browser's viewer does not open in a sandbox; a PDF runs nothing of this origin
		}
	case q.Has("view") && viewHeaders(h, a.Kind):
	case artifact.Textual(a.Kind):
		h.Set("Content-Type", "text/plain; charset=utf-8")
	default:
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+downloadName(a.Path)+`"`)
	}
}

func viewHeaders(h http.Header, kind string) bool {
	switch kind {
	case artifact.HTML:
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", pageCSP)
		h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
		return true
	case artifact.SVG:
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Content-Security-Policy", svgCSP)
		h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
		return true
	case artifact.Email:
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", emailCSP)
		h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
		h.Set("X-DNS-Prefetch-Control", "off") // its addresses are not even looked up
		return true
	case artifact.Office: // its policy names where the library is (answerShown)
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Permissions-Policy", "microphone=(), camera=(), geolocation=()")
		h.Set("X-DNS-Prefetch-Control", "off")
		return true
	}
	return false
}

// openArtifact opens the file with the computer's own program, or its
// folder ({"folder": true}): only where the host opens files (Config.Open).
func (s *Server) openArtifact(w http.ResponseWriter, r *http.Request) {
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
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if artifact.StateOf(a) == artifact.Missing { // gone, or its path now leads elsewhere
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the file is no longer there"))
		return
	}
	if err := s.cfg.Open(a.Path, in.Folder); err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, err.Error()))
		return
	}
	if !in.Folder { // its folder shown is not the file looked at
		_, _ = s.cfg.Artifacts.Opened(r.Context(), a.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// viewedArtifact says a person looked at it in the app (shown, played,
// downloaded): the list's order by the last opened (12/12).
func (s *Server) viewedArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	if _, err := s.cfg.Artifacts.Opened(r.Context(), a.ID); err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forgetArtifact removes an artifact from the list, and its file with
// Config.Delete: only one still at its very path, a regular file through
// no link; one gone is only forgotten.
func (s *Server) forgetArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	defer s.previews.again() // its picture goes with it
	del := s.cfg.Delete
	if r.URL.Query().Get("forever") == "true" && s.cfg.Erase != nil {
		del = s.cfg.Erase
	}
	file, ok := onlyFile(w, r)
	if !ok {
		return
	}
	if work, ok := s.workOf(r.Context(), a); ok && !file {
		s.forgetWork(w, r, work.ID, del)
		return
	}
	s.forgetFile(w, r, a, del)
}

// onlyFile: the request is for the file alone, never its work (?only=file:
// a tab's ⋯, T2); another value of only is refused.
func onlyFile(w http.ResponseWriter, r *http.Request) (bool, bool) {
	switch r.URL.Query().Get("only") {
	case "":
		return false, true
	case "file":
		return true, true
	}
	failure(w, http.StatusBadRequest, fail(ErrInput, "only=file, or none"))
	return false, false
}

// sameFile calls fn with each other artifact anchoring a's file (other
// chats'): a rename or a delete is the file's, never one row's (12/12).
func (s *Server) sameFile(ctx context.Context, a artifact.Artifact, fn func(artifact.Artifact)) {
	arts, err := s.cfg.Artifacts.List(context.WithoutCancel(ctx), "")
	if err != nil {
		return
	}
	for _, x := range arts {
		if x.Path == a.Path && x.ID != a.ID {
			fn(x)
		}
	}
}

// deleteCode is the code of a file's delete that failed: no trash (the
// app asks to delete it for good, when it can), cancelled by the person,
// else a plain failure.
func (s *Server) deleteCode(err error) errors.ErrorCode {
	switch {
	case errors.HasCode(err, trash.ErrNoTrash) && s.cfg.Erase != nil:
		return ErrNoTrash
	case errors.HasCode(err, trash.ErrCancelled):
		return ErrCancelled
	}
	return ErrInput
}

// renameArtifact gives the artifact a new title (Antonio 18/12: a title
// changed renames the file): its work's, its folder renamed with it (a
// set's, its title alone), or with ?only=file, or of no work, its file's
// (renameFile): with ?only=file a work's document alone, never a page's
// file, its links naming it.
func (s *Server) renameArtifact(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	file, ok := onlyFile(w, r)
	if !ok {
		return
	}
	work, ok := s.workOf(r.Context(), a)
	switch {
	case ok && !file:
		s.renameWork(w, r, a, work, in.Title)
	case ok && a.Kind != artifact.Markdown:
		// a page's file: its links name it (Antonio 19/12)
		failure(w, http.StatusConflict, fail(ErrInput, "a page's file is named by its links: rename its work"))
	case !artifact.Written(a):
		// a picture's file keeps its name: pages show it by it, and the
		// agent was told it (audit 24/12: a site lost its photo)
		s.retitle(w, r, a, strings.TrimSuffix(in.Title, filepath.Ext(a.Path)))
	default:
		s.renameFile(w, r, a, in.Title)
	}
}

// ownMedia: a is an image of its own of a chat of no project.
func (s *Server) ownMedia(a artifact.Artifact) bool {
	return s.cfg.Workdir != "" && samePath(filepath.Dir(a.Path), filepath.Join(s.cfg.Workdir, MediaFolder))
}

// renameAlike gives title to every media of content sha, the chats' and
// the gallery's: one renamed is renamed everywhere (12/12, Antonio). It
// is the rename's echo: one that fails leaves that one as it was, the
// rename asked done all the same; done whole, the asker gone midway.
func (s *Server) renameAlike(ctx context.Context, sha, title string) {
	if sha == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.renameKept(ctx, sha, title)
	s.renameMade(ctx, sha, title)
}

// renameKept renames the gallery's items of content sha.
func (s *Server) renameKept(ctx context.Context, sha, title string) {
	if s.cfg.Gallery == nil {
		return
	}
	items, err := s.cfg.Gallery.List(ctx)
	if err != nil {
		return
	}
	for _, it := range items {
		if it.SHA256 == sha && it.Title != title {
			_, _ = s.cfg.Gallery.Update(ctx, it.ID, gallery.Meta{Title: &title})
		}
	}
}

// renameMade renames the chats' artifacts of content sha.
func (s *Server) renameMade(ctx context.Context, sha, title string) {
	if s.cfg.Artifacts == nil {
		return
	}
	arts, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return
	}
	for _, a := range arts {
		// a media only: a page or a document of the same bytes is not one
		if a.SHA256 == sha && a.Title != title && gallery.Kept(a.Kind) {
			_, _ = s.cfg.Artifacts.Rename(ctx, a.ID, title)
		}
	}
}

// downloadName is the file's name as a header carries it.
func downloadName(path string) string {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == '"' || r == '\\' || r > 0x7e {
			return '_'
		}
		return r
	}, name)
}

func artifactStatus(err error) int {
	switch {
	case errors.HasCode(err, artifact.ErrNotFound), errors.HasCode(err, artifact.ErrMissing):
		return http.StatusNotFound
	case errors.HasCode(err, artifact.ErrInput):
		return http.StatusBadRequest
	}
	return status(err)
}

// workFolder is the folder of the work w, "" for none or a set (moved
// nowhere, its page's files read beside it).
func workFolder(w *Work) string {
	if w == nil {
		return ""
	}
	return w.Dir
}
