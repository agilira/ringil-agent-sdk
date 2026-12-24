// details.go: a work's details, from the Canvas's «Edit details» (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/revision"
)

// Bounds of a work's details sent.
const (
	// maxContextFile bounds one file of a context, in bytes.
	maxContextFile = 20 << 20
	// maxDetailsBody bounds the body that sends them (the files in
	// base64: a third more).
	maxDetailsBody = 64 << 20
)

// textual are the context's files read as they are: text in UTF-8.
var textual = map[string]bool{".txt": true, ".md": true, ".markdown": true, ".csv": true, ".tsv": true, ".json": true}

// pictures are the context's files looked at: the pictures models take.
var pictures = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}

// recordings are the context's files heard: sounds and videos, their words
// transcribed by the host (Config.Recorded).
var recordings = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".ogg": true, ".oga": true, ".opus": true, ".flac": true, ".aac": true, ".aiff": true, ".aif": true,
	".mp4": true, ".m4v": true, ".mov": true, ".webm": true}

// IsRecording says whether name is a sound's or a video's, whose words
// Config.Recorded is for: those a context takes, and those only
// transcribed.
func IsRecording(name string) bool {
	switch ext := strings.ToLower(filepath.Ext(name)); ext {
	case ".m4b", ".mka", ".wma", ".amr", ".mkv", ".avi", ".wmv", ".3gp", ".mpg", ".mpeg":
		return true
	default:
		return recordings[ext]
	}
}

// recorded tells the host of a recording kept at path, given as name.
func (s *Server) recorded(name, path string) {
	if s.cfg.Recorded != nil && IsRecording(name) {
		s.cfg.Recorded(path)
	}
}

// contextRecordings tells the host of the recordings of a context.
func (s *Server) contextRecordings(files []artifact.Context) {
	for _, k := range files {
		if !k.Recording() || k.Linked() { // one linked is told as it is linked
			continue
		}
		if at, err := s.cfg.Artifacts.ContextCopy(k.ID); err == nil {
			s.recorded(k.Name, at)
		}
	}
}

// recordingType is the media type of a sound or a video, by its bytes.
func recordingType(data []byte) (string, error) {
	if p, err := agent.Video(data[:min(len(data), agent.MaxVideoBytes)]); err == nil {
		return p.MIME, nil
	}
	p, err := agent.Audio(data[:min(len(data), agent.MaxAudioBytes)])
	return p.MIME, err
}

// Details are a work's details as the API says them: never null lists.
type Details struct {
	Description string        `json:"description"`
	Context     []ContextFile `json:"context"`
	// Rev is what a change sends back, for it to be of these (DetailsRev).
	Rev string `json:"rev"`
}

// DetailsRev tells a description and a context from what they were: a
// change is sent whole, and one made meanwhile by another (the app, a
// chat) would go with it (audit 24/12).
func DetailsRev(description string, files []artifact.Context) string {
	h := sha256.New()
	_, _ = io.WriteString(h, description)
	for _, f := range files {
		_, _ = io.WriteString(h, "\x00"+f.ID)
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// SameRev refuses a change of what is no longer as it was read; one that
// says no rev is taken as it is.
func SameRev(rev, description string, files []artifact.Context) error {
	if rev == "" || rev == DetailsRev(description, files) {
		return nil
	}
	return fail(ErrBusy, "the details changed since they were read")
}

// ContextFile is a context's file as the API says it: one that refers to
// something in the library or the gallery named as that is now, or
// Missing when it is there no more.
type ContextFile struct {
	artifact.Context
	Missing bool `json:"missing,omitempty"`
}

// detailsAnswer is d as the API says it.
func (s *Server) detailsAnswer(ctx context.Context, d artifact.Details) Details {
	return Details{Description: d.Description, Context: s.ContextNow(ctx, d.Context), Rev: DetailsRev(d.Description, d.Context)}
}

// ContextNow is files, a context's, as the API says them now.
func (s *Server) ContextNow(ctx context.Context, files []artifact.Context) []ContextFile {
	out := make([]ContextFile, 0, len(files))
	var lib library
	if slices.ContainsFunc(files, func(k artifact.Context) bool { return k.Artifact != "" }) {
		lib = s.library(ctx)
	}
	for _, k := range files {
		f := ContextFile{Context: k}
		switch {
		case k.Artifact != "":
			f = lib.now(k)
		case k.Gallery != "":
			f.Name, f.Missing = s.itemNow(ctx, k)
		}
		out = append(out, f)
	}
	return out
}

// itemNow is the name of the gallery's item k refers to now, and whether
// it is gone: then the name it had.
func (s *Server) itemNow(ctx context.Context, k artifact.Context) (string, bool) {
	if s.cfg.Gallery == nil {
		return k.Name, true
	}
	it, err := s.cfg.Gallery.Get(ctx, k.Gallery)
	if err != nil {
		return k.Name, true
	}
	return cmp.Or(it.Title, it.Name), false
}

// library is the artifacts and their works, to name what is linked; ok
// when both could be read.
type library struct {
	rows  []artifact.Artifact
	works artifact.Works
	ok    bool
}

func (s *Server) library(ctx context.Context) library {
	if s.cfg.Artifacts == nil {
		return library{ok: true}
	}
	rows, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return library{}
	}
	works, err := s.cfg.Artifacts.Works(ctx)
	return library{rows: rows, works: works, ok: err == nil}
}

// now is k, a link to a work, as that is now: its key and its name, or
// Missing, called as when it was linked. A library that cannot be read says nothing gone.
func (l library) now(k artifact.Context) ContextFile {
	f := ContextFile{Context: k}
	if !l.ok {
		return f
	}
	key, files := l.works.Linked(l.rows, k.Artifact)
	if f.Artifact = key; len(files) == 0 {
		f.Missing = true
		return f
	}
	f.Name = l.name(files)
	return f
}

// name is what the app calls the work of files in its lists: its title,
// but a document alone in one, or a file of none, called as its file.
func (l library) name(files []artifact.Artifact) string {
	words := slices.DeleteFunc(slices.Clone(files), func(a artifact.Artifact) bool { return revision.IsStyle(a.Path) })
	if len(words) == 0 {
		words = files
	}
	w, ok := l.works.Of(words[0].Path)
	if !ok || words[0].Kind == artifact.Markdown && len(words) == 1 {
		return words[0].Title
	}
	return cmp.Or(w.Title, words[0].Title)
}

// Link is what the person has a context refer to, by its ID: an artifact
// of the library, or an item of the gallery.
type Link struct {
	Artifact string `json:"artifact"`
	Gallery  string `json:"gallery"`
}

// KeepLinks gives keep what links name as a context keeps them, for the
// details of the artifact path ("" none's): never itself. Nothing linked
// is moved until keep is done: what it keeps is where it says. One
// refused refuses all, with the answer's code; keep's own error is its
// caller's (code 0). Once kept, a recording's words are asked for, to be
// there when they are read.
func (s *Server) KeepLinks(ctx context.Context, links []Link, path string, keep func([]artifact.NewContext) error) (int, error) {
	if len(links) > artifact.MaxContext {
		return http.StatusBadRequest, fail(ErrInput, "a context is of at most 20 files")
	}
	s.places.Lock()
	defer s.places.Unlock()
	add, code, err := s.linkedAll(ctx, links, path)
	if err != nil {
		return code, err
	}
	if err := keep(add); err != nil {
		return 0, err
	}
	for _, c := range add {
		if c.Gallery == "" {
			continue
		}
		if it, err := s.cfg.Gallery.Get(ctx, c.Gallery); err == nil {
			s.recorded(it.Name, s.cfg.Gallery.Path(it))
		}
	}
	return http.StatusOK, nil
}

func (s *Server) linkedAll(ctx context.Context, links []Link, path string) ([]artifact.NewContext, int, error) {
	var lib library
	if slices.ContainsFunc(links, func(l Link) bool { return l.Artifact != "" }) {
		lib = s.library(ctx)
	}
	out := make([]artifact.NewContext, 0, len(links))
	for _, l := range links {
		c, err := s.linked(ctx, lib, l, path)
		if err != nil {
			return nil, linkStatus(l, err), err
		}
		out = append(out, c)
	}
	return out, http.StatusOK, nil
}

func (s *Server) linked(ctx context.Context, lib library, l Link, path string) (artifact.NewContext, error) {
	switch {
	case (l.Artifact == "") == (l.Gallery == ""):
		return artifact.NewContext{}, fail(ErrInput, "a link is to an artifact or to a gallery's item")
	case l.Gallery != "":
		return s.linkedItem(ctx, l.Gallery)
	case s.cfg.Artifacts == nil:
		return artifact.NewContext{}, fail(ErrNotFound, "the server keeps no artifacts")
	}
	a, err := s.cfg.Artifacts.Get(ctx, l.Artifact)
	if err != nil {
		return artifact.NewContext{}, err
	}
	key := lib.works.Key(a.Path)
	if path != "" && key == lib.works.Key(path) {
		return artifact.NewContext{}, fail(ErrInput, "a work is not in its own context")
	}
	f := lib.now(artifact.Context{Name: a.Title, Ref: artifact.Ref{Artifact: key}})
	if f.Missing {
		return artifact.NewContext{}, fail(ErrNotFound, "no file of this work is there any longer")
	}
	return artifact.NewContext{Name: f.Name, Ref: artifact.Ref{Artifact: key}}, nil
}

// linkedItem is the gallery's item id as a context keeps it.
func (s *Server) linkedItem(ctx context.Context, id string) (artifact.NewContext, error) {
	if s.cfg.Gallery == nil {
		return artifact.NewContext{}, fail(ErrNotFound, "the server keeps no gallery")
	}
	it, err := s.cfg.Gallery.Get(ctx, id)
	if err != nil {
		return artifact.NewContext{}, err
	}
	return artifact.NewContext{Name: cmp.Or(it.Title, it.Name), MediaType: it.MediaType, Ref: artifact.Ref{Gallery: it.ID}}, nil
}

// detailsOf answers the details of the artifact's work.
func (s *Server) detailsOf(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	d, err := s.cfg.Artifacts.DetailsOf(r.Context(), a.ID)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	respond(w, http.StatusOK, s.detailsAnswer(r.Context(), d))
}

// writeDetails gives the artifact's work its details, whole: its
// description, the context's files kept (by ID), the ones added (each
// its text read now: a PDF's, a sheet's, a note's; a picture made as a
// model is shown it), and what it is to refer to (link: the library's or
// the gallery's, by ID). One refused, none is kept and nothing changes;
// nor when they changed since rev was read (409).
func (s *Server) writeDetails(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Description string   `json:"description"`
		Keep        []string `json:"keep"`
		Add         []given  `json:"add"`
		Link        []Link   `json:"link"`
		Rev         string   `json:"rev"`
	}
	if !readJSONLimit(w, r, &in, maxDetailsBody) {
		return
	}
	desc := strings.TrimSpace(in.Description)
	switch {
	case utf8.RuneCountInString(desc) > artifact.MaxDescription || !utf8.ValidString(desc):
		failure(w, http.StatusBadRequest, fail(ErrInput, "a description is text of at most 4000 characters"))
		return
	case len(in.Keep)+len(in.Add)+len(in.Link) > artifact.MaxContext:
		failure(w, http.StatusBadRequest, fail(ErrInput, "a context is of at most 20 files"))
		return
	}
	add, err := s.contextGiven(in.Add)
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	var d artifact.Details
	code, err := s.KeepLinks(r.Context(), in.Link, a.Path, func(links []artifact.NewContext) error {
		if err := s.stillAt(r.Context(), a.ID, in.Rev); err != nil {
			return err
		}
		var err error
		d, err = s.cfg.Artifacts.SetDetails(context.WithoutCancel(r.Context()), a.ID, desc, in.Keep, append(add, links...))
		return err
	})
	if err != nil {
		failure(w, cmp.Or(code, artifactStatus(err)), err)
		return
	}
	s.contextRecordings(d.Context)
	respond(w, http.StatusOK, s.detailsAnswer(r.Context(), d))
}

// stillAt refuses a change of the details of the artifact id, read as rev.
func (s *Server) stillAt(ctx context.Context, id, rev string) error {
	now, err := s.cfg.Artifacts.DetailsOf(ctx, id)
	if err != nil {
		return err
	}
	return SameRev(rev, now.Description, now.Context)
}

// given is a file sent to a context: its name and its bytes.
type given struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// contextGiven are files as a context keeps them; one refused, none.
func (s *Server) contextGiven(files []given) ([]artifact.NewContext, error) {
	out := make([]artifact.NewContext, 0, len(files))
	for _, f := range files {
		c, err := s.contextFile(f.Name, f.Data)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// linkStatus is the answer's code for a link refused.
func linkStatus(l Link, err error) int {
	if l.Gallery != "" {
		return galleryStatus(err)
	}
	return artifactStatus(err)
}

// contextFile is a context's file named name as it is kept: a picture
// as a model is shown it (21/12, Antonio: a phone's photo kept at 1600
// pixels, never enlarged), a sound or a video as it is (its words come
// later: Config.Recorded), else with its text (contextText).
func (s *Server) contextFile(name string, data []byte) (artifact.NewContext, error) {
	base := filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if len(data) > maxContextFile {
		return artifact.NewContext{}, fail(ErrInput, base+" is too large: a context's file is of at most 20 MB")
	}
	if pictures[strings.ToLower(filepath.Ext(base))] {
		shown, mediaType, err := picture.ForModel(data)
		if err != nil {
			if errors.HasCode(err, picture.ErrTooLarge) {
				return artifact.NewContext{}, fail(ErrInput, base+" is too large to read (over 50 megapixels)")
			}
			return artifact.NewContext{}, fail(ErrUnreadable, base+" could not be read: it is not a picture read here, or it is damaged")
		}
		return artifact.NewContext{Name: name, Data: shown, MediaType: mediaType}, nil
	}
	if s.cfg.Recorded != nil && recordings[strings.ToLower(filepath.Ext(base))] {
		mediaType, err := recordingType(data)
		if err != nil {
			return artifact.NewContext{}, fail(ErrUnreadable, base+" could not be read: it is not a sound or a video read here, or it is damaged")
		}
		return artifact.NewContext{Name: name, Data: data, MediaType: mediaType}, nil
	}
	text, err := s.contextText(base, data)
	if err != nil {
		return artifact.NewContext{}, err
	}
	return artifact.NewContext{Name: name, Data: data, Text: text}, nil
}

// contextText is the text of a context's file named base: a text file's
// as it is, a document's as the host reads it (Config.ReadDocument: a
// Word file, a sheet, a PDF); any other kind is refused, said by its
// name.
func (s *Server) contextText(base string, data []byte) (string, error) {
	if textual[strings.ToLower(filepath.Ext(base))] {
		if !utf8.Valid(data) {
			return "", fail(ErrInput, base+" is not text in UTF-8")
		}
		return string(data), nil
	}
	if s.cfg.ReadDocument != nil {
		text, ok, err := s.cfg.ReadDocument(base, data)
		switch {
		case err != nil:
			return "", fail(ErrUnreadable, base+" could not be read: "+err.Error())
		case ok:
			return text, nil
		}
	}
	return "", fail(ErrInput, base+" is not a kind of file the context reads: notes, a draft, a PDF, a sheet, a CSV, a picture, a sound or a video")
}
