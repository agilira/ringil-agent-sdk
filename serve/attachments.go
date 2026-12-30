// attachments.go: a message's images and documents, for the app to show
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Attachment returns the n-th image or document of a conversation's
// message at index (in the order of the message's attachments in its
// History): while a run holds the conversation, from the run.
func (s *Server) Attachment(ctx context.Context, id string, index, n int) (agent.Part, error) {
	if s.cfg.Store == nil {
		return agent.Part{}, fail(ErrNotFound, "the server keeps no conversations")
	}
	if err := agent.ValidateSessionID(id); err != nil {
		return agent.Part{}, err
	}
	if index < 0 || n < 0 {
		return agent.Part{}, fail(ErrNotFound, "no such attachment")
	}
	parts, ok, err := s.runningFiles(ctx, id, index)
	if !ok && err == nil {
		parts, err = s.storedFiles(ctx, id, index)
	}
	if err != nil {
		return agent.Part{}, err
	}
	if n >= len(parts) {
		return agent.Part{}, fail(ErrNotFound, "no such attachment")
	}
	return parts[n], nil
}

// storedFiles are the files of the stored message at index (none when
// there is no such message).
func (s *Server) storedFiles(ctx context.Context, id string, index int) ([]agent.Part, error) {
	// a session is read whole for one of its files: two at most at once,
	// however many images a page asks for (audit 30/11)
	select {
	case decoding <- struct{}{}:
		defer func() { <-decoding }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	msgs, err := s.stored(ctx, id)
	if err != nil {
		return nil, err
	}
	if index >= len(msgs) {
		return nil, nil
	}
	return files(msgs[index]), nil
}

// decoding bounds the sessions read whole for their files at once.
var decoding = make(chan struct{}, 2)

// runningFiles are the files of the message at index of the run on
// conversation id, if one holds it.
func (s *Server) runningFiles(ctx context.Context, id string, index int) ([]agent.Part, bool, error) {
	j := s.runningJob(id)
	if j == nil {
		return nil, false, nil
	}
	select {
	case <-j.ready:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.ended.IsZero() || j.files == nil {
		return nil, false, nil
	}
	if index >= len(j.files) {
		return nil, true, nil
	}
	return j.files[index], true, nil
}

// attachment answers an image (as itself) or a PDF (to download), with
// headers that run nothing of it in this origin.
func (s *Server) attachment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.attachmentOf(w, r)
	if !ok {
		return
	}
	if isSent(p) { // on the disk, where it was sent: opened there
		failure(w, http.StatusNotFound, fail(ErrNotFound, "a file sent is opened, not downloaded"))
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	// not kept by the browser (a page of another port, the same site, would
	// find it in the cache), nor loaded by another origin at all
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	switch {
	case p.Type == agent.PartImage && agent.CheckImage(p.MIME, p.Data) == nil:
		h.Set("Content-Type", p.MIME) // JPEG, PNG, GIF or WebP: checked again
	default: // a PDF, a video, a sound, or anything else: downloaded, never shown here
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="attachment-`+r.PathValue("n")+attachmentExt(p)+`"`)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(p.Data) // #nosec G705 -- an image of the checked kinds or a download; nosniff, sandbox CSP
}

// sentArtifact answers the PDF or Office file sent with a message as an
// artifact (30/12, Antonio: one panel, whatever is open in it): the same
// one each time, in no list (artifact.Artifact.Sent).
func (s *Server) sentArtifact(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Artifacts == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "the server keeps no artifacts"))
		return
	}
	p, ok := s.attachmentOf(w, r)
	if !ok {
		return
	}
	a, err := s.keepSent(r.Context(), r.PathValue("id"), p)
	if err != nil {
		failure(w, artifactStatus(err), err)
		return
	}
	s.answer(w, r, a, http.StatusOK, nil)
}

// keepSent is p, sent in conversation id, among the artifacts.
func (s *Server) keepSent(ctx context.Context, id string, p agent.Part) (artifact.Artifact, error) {
	where, title, err := s.sentFile(p)
	if err != nil {
		return artifact.Artifact{}, err
	}
	// checked in Uploads, through no link of its own; Uploads itself may
	// be reached by one, and a file is read at its real path alone
	if where, err = filepath.EvalSymlinks(where); err != nil {
		return artifact.Artifact{}, fail(ErrNotFound, "the file is no longer where it was sent")
	}
	if kind, _ := artifact.KindOf(where, ""); kind != artifact.PDF && kind != artifact.Office {
		return artifact.Artifact{}, fail(ErrNotFound, "only a PDF or an Office file is shown")
	}
	a, err := artifact.SentAt(id, where, title)
	if err != nil {
		return artifact.Artifact{}, err
	}
	return s.cfg.Artifacts.Add(ctx, a)
}

// sentFile is where p's file is on the disk, and its title.
func (s *Server) sentFile(p agent.Part) (where, title string, err error) {
	if p.Type == agent.PartDocument {
		where, err = s.keptDocument(p.Data)
		return where, "PDF", err
	}
	where, err = s.sentPlace(p)
	return where, filepath.Base(where), err
}

// keptDocument is where a PDF held in its message is kept as a file: in
// Uploads, as one sent today is, once (its batch ends with its digest's
// first letters).
func (s *Server) keptDocument(data []byte) (string, error) {
	if s.cfg.Uploads == "" {
		return "", fail(ErrNotFound, "this server keeps no files sent")
	}
	const name = "document.pdf"
	sum := sha256.Sum256(data)
	of := hex.EncodeToString(sum[:3])
	there, _ := os.ReadDir(s.cfg.Uploads)
	for _, d := range there {
		if !batchName.MatchString(d.Name()) || !strings.HasSuffix(d.Name(), "-"+of) {
			continue
		}
		at := filepath.Join(s.cfg.Uploads, d.Name(), name)
		if kept, err := os.ReadFile(at); err == nil && bytes.Equal(kept, data) { // #nosec G304 -- a batch of Uploads
			return at, nil
		}
	}
	batch := time.Now().Format("2006-01-02_150405") + "-" + of
	if _, err := s.keepUpload(batch+"/"+name, bytes.NewReader(data)); err != nil {
		return "", err
	}
	return filepath.Join(s.cfg.Uploads, batch, name), nil
}

// notShown answers, in a frame of the app's, a page that tells it why its
// file is not there: a frame says nothing of its status, and an error's
// JSON was read in it (audits 29/12).
func notShown(w http.ResponseWriter, code int) {
	why := "failed"
	switch code {
	case http.StatusNotFound:
		why = "gone"
	case http.StatusRequestEntityTooLarge:
		why = "large"
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", officePolicy("", "", ""))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write(officeSays(why))
}

// attachmentExt returns the download filename extension for non-image attachments.
func attachmentExt(p agent.Part) string {
	switch p.Type {
	case agent.PartDocument:
		return ".pdf"
	case agent.PartVideo:
		switch p.MIME {
		case "video/mp4":
			return ".mp4"
		case "video/quicktime":
			return ".mov"
		case "video/webm":
			return ".webm"
		}
	case agent.PartAudio:
		if f := agent.AudioFormat(p.MIME); f != "" {
			return "." + f
		}
	}
	return ""
}

// openSent opens a file or a folder sent with a message, or the folder it
// is in ({"folder": true}): only where the host opens files (Config.Open),
// and only while it is still where it was sent.
func (s *Server) openSent(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Open == nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server opens no files"))
		return
	}
	var in struct {
		Folder bool `json:"folder"`
	}
	if !readOptionalJSON(w, r, &in, 1<<10) {
		return
	}
	p, ok := s.attachmentOf(w, r)
	if !ok {
		return
	}
	where, err := s.sentPlace(p)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	// a folder is shown; a file opened with its program when the host
	// opens its kind (a document), else shown in its folder
	if p.Source != attachedFile || in.Folder || s.cfg.Open(where, false) != nil {
		err = s.cfg.Open(where, true)
	}
	if err != nil {
		failure(w, http.StatusConflict, fail(ErrInput, err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// attachmentOf is the attachment the path names; false, w answered.
func (s *Server) attachmentOf(w http.ResponseWriter, r *http.Request) (agent.Part, bool) {
	p, code, err := s.partOf(r)
	if err != nil {
		failure(w, code, err)
	}
	return p, err == nil
}

// partOf is the attachment r's address names, or its failure's status.
func (s *Server) partOf(r *http.Request) (agent.Part, int, error) {
	index, err1 := strconv.Atoi(r.PathValue("index"))
	n, err2 := strconv.Atoi(r.PathValue("n"))
	if err1 != nil || err2 != nil {
		return agent.Part{}, http.StatusBadRequest, fail(ErrInput, "index and n are numbers, from 0")
	}
	p, err := s.Attachment(r.Context(), r.PathValue("id"), index, n)
	if err != nil {
		return agent.Part{}, status(err), err
	}
	return p, 0, nil
}
