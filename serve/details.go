// details.go: a work's details, from the Canvas's «Edit details» (T3b)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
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
		if !k.Recording() {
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
	Description string             `json:"description"`
	Context     []artifact.Context `json:"context"`
}

// detailsAnswer is d as the API says it.
func detailsAnswer(d artifact.Details) Details {
	out := Details{Description: d.Description, Context: d.Context}
	if out.Context == nil {
		out.Context = []artifact.Context{}
	}
	return out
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
	respond(w, http.StatusOK, detailsAnswer(d))
}

// writeDetails gives the artifact's work its details, whole: its
// description, the context's files kept (by ID), the ones added (each
// its text read now: a PDF's, a sheet's, a note's; a picture made as a
// model is shown it). One refused, none is kept and nothing changes.
func (s *Server) writeDetails(w http.ResponseWriter, r *http.Request) {
	a, ok := s.anchored(w, r)
	if !ok {
		return
	}
	var in struct {
		Description string   `json:"description"`
		Keep        []string `json:"keep"`
		Add         []struct {
			Name string `json:"name"`
			Data []byte `json:"data"`
		} `json:"add"`
	}
	if !readJSONLimit(w, r, &in, maxDetailsBody) {
		return
	}
	desc := strings.TrimSpace(in.Description)
	switch {
	case utf8.RuneCountInString(desc) > artifact.MaxDescription || !utf8.ValidString(desc):
		failure(w, http.StatusBadRequest, fail(ErrInput, "a description is text of at most 4000 characters"))
		return
	case len(in.Keep)+len(in.Add) > artifact.MaxContext:
		failure(w, http.StatusBadRequest, fail(ErrInput, "a context is of at most 20 files"))
		return
	}
	add := make([]artifact.NewContext, 0, len(in.Add))
	for _, f := range in.Add {
		c, err := s.contextFile(f.Name, f.Data)
		if err != nil {
			failure(w, http.StatusBadRequest, err)
			return
		}
		add = append(add, c)
	}
	s.places.Lock() // never beside a move of its work
	defer s.places.Unlock()
	d, err := s.cfg.Artifacts.SetDetails(context.WithoutCancel(r.Context()), a.ID, desc, in.Keep, add)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.contextRecordings(d.Context)
	respond(w, http.StatusOK, detailsAnswer(d))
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
