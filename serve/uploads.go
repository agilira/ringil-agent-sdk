// uploads.go: files and folders sent with a message, kept where the agent works
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
)

// A file or a folder sent with a message is not sent to the model: it is
// kept in Config.Uploads, a folder of the working directory, and the
// message says where it is, its type and size; the agent opens it with its
// tools, as it would any file of the person's. A link is said the same
// way. An image still goes to the model as itself (attachments), and a PDF
// a client sends so; the app keeps a PDF here, read by read_document.
//
// Each send is a batch: a folder of its own, named by its time, so two
// files of the same name sent twice never meet.

// Sources of the parts that say what was attached ([agent.PartContext]):
// not "host:", whose blocks the agent keeps one per name.
const (
	attachedFile   = "attached:file"
	attachedFolder = "attached:folder"
	attachedLink   = "attached:link"
	attachedImage  = "attached:image"
	// askedWork is the part that says what a message asks to make
	// (Request.Work).
	askedWork = "asked:work"
)

// workSaid opens what an asked:work part says; the kind follows.
const workSaid = "The user asked to make: "

// withWork is input with what it asks to make said in it, a part of its
// own: the model reads it in the history at each turn after, and the
// history shows it (HistoryMessage.Work). input as it is for none, or
// when it says it already (never twice).
func withWork(input agent.Message, work string) agent.Message {
	if work == "" || workOf(input.Parts) != "" {
		return input
	}
	input.Parts = append(slices.Clone(input.Parts), agent.Part{Type: agent.PartContext, Source: askedWork, Text: workSaid + work + "."})
	return input
}

// workOf is what a message asked to make, "" for nothing (or a part
// that does not say one: written by another host, by hand).
func workOf(parts []agent.Part) string {
	for _, p := range parts {
		if p.Type == agent.PartContext && p.Source == askedWork {
			kind, ok := strings.CutPrefix(strings.TrimSuffix(p.Text, "."), workSaid)
			if ok && agent.LabelWork(kind) {
				return kind
			}
			return ""
		}
	}
	return ""
}

// Bounds of what is sent.
const (
	maxUploadBytes = 4 << 30 // a file
	maxUploadPath  = 1024    // a file's path in its batch, in bytes
	maxUploadDepth = 32
	maxLinkBytes   = 2048
	maxFolderWalk  = 100_000  // the files of a folder counted for the message
	maxSentWords   = 24 << 10 // the texts of the recordings of a message
)

// errUploadIO is a file sent not kept for the disk's sake (500).
const errUploadIO = "SERVE_UPLOAD_IO"

// batchName is a batch's folder: its time, and a few random letters.
var batchName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}-[0-9a-f]{6}$`)

// newBatch names a new batch.
func newBatch() string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return time.Now().Format("2006-01-02_150405") + "-" + hex.EncodeToString(b[:])
}

// uploadPath checks a path inside a batch (slashes between its names):
// local, no name empty, hidden behind dots or with a control character.
func uploadPath(p string) (string, error) {
	switch {
	case p == "" || len(p) > maxUploadPath || !utf8.ValidString(p):
		return "", fail(ErrInput, "a file's path is 1 to 1024 bytes of UTF-8")
	case strings.ContainsRune(p, '\\') || strings.IndexFunc(p, unicode.IsControl) >= 0:
		return "", fail(ErrInput, "a file's path has no backslash or control character")
	case !uploadNames(strings.Split(p, "/")):
		return "", fail(ErrInput, "a file's path names each folder and the file, 1 to 255 bytes, at most 32 deep")
	case !filepath.IsLocal(filepath.FromSlash(p)): // a Windows device name
		return "", fail(ErrInput, "a file's path cannot be "+p)
	}
	return p, nil
}

// uploadNames says a path's names are each a name, not too many.
func uploadNames(names []string) bool {
	if len(names) > maxUploadDepth {
		return false
	}
	for _, n := range names {
		if n == "" || n == "." || n == ".." || len(n) > 255 {
			return false
		}
	}
	return true
}

// uploadedFile is the answer to an upload: where the file is in Uploads
// (its batch, then its path), as the run's input names it.
type uploadedFile struct {
	Path  string `json:"path"`
	Batch string `json:"batch"`
	Bytes int64  `json:"bytes"`
}

// uploadFile keeps one file: POST /v1/uploads?path=a/b.mp4[&batch=…], the
// file as the body (application/octet-stream). The first of a send makes
// its batch; the others name it. A file already there is refused.
func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Uploads == "" {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server keeps no files sent"))
		return
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/octet-stream" {
		failure(w, http.StatusUnsupportedMediaType, fail(ErrInput, "send the file as application/octet-stream"))
		return
	}
	rel, err := uploadPath(r.URL.Query().Get("path"))
	if err != nil {
		failure(w, status(err), err)
		return
	}
	batch := r.URL.Query().Get("batch")
	if batch != "" && !batchName.MatchString(batch) {
		failure(w, http.StatusBadRequest, fail(ErrInput, "no such batch"))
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
	got, err := s.keepIn(batch, rel, http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if err != nil {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusCreated, got)
}

// dropUpload removes a file or a folder kept for a message and not sent
// with it: a recording is kept as it is attached (23/12), and the person
// may take it away. DELETE /v1/uploads?path=[&folder=true], the path
// uploadFile answered.
func (s *Server) dropUpload(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Uploads == "" {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "this server keeps no files sent"))
		return
	}
	root, err := os.OpenRoot(s.cfg.Uploads)
	if err != nil {
		failure(w, http.StatusNotFound, fail(ErrNotFound, "no file sent there"))
		return
	}
	defer func() { _ = root.Close() }()
	name, _, err := sentEntry(root, sentIn{Path: r.URL.Query().Get("path"), Folder: r.URL.Query().Get("folder") == "true"})
	if err != nil {
		failure(w, status(err), err)
		return
	}
	if err := root.RemoveAll(name); err != nil {
		failure(w, http.StatusInternalServerError, fail(errUploadIO, "cannot remove the file"))
		return
	}
	for dir := path.Dir(filepath.ToSlash(name)); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if err := root.Remove(filepath.FromSlash(dir)); err != nil {
			break // not empty
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// KeepUpload keeps a file as POST /v1/uploads does, for a host that sends
// one of its own (a file of this computer the person chose in a native
// dialog): rel, a path checked as that route's, in batch ("" a new one).
// It answers where the file is, as the route does, for a run's input to
// name it (its batch, then rel; a folder: the batch, then its name).
func (s *Server) KeepUpload(batch, rel string, body io.Reader) (path, batchOut string, err error) {
	if s.cfg.Uploads == "" {
		return "", "", fail(ErrNotFound, "this server keeps no files sent")
	}
	if rel, err = uploadPath(rel); err != nil {
		return "", "", err
	}
	if batch != "" && !batchName.MatchString(batch) {
		return "", "", fail(ErrInput, "no such batch")
	}
	got, err := s.keepIn(batch, rel, io.LimitReader(body, maxUploadBytes+1))
	if err != nil {
		return "", "", err
	}
	if got.Bytes > maxUploadBytes {
		_ = os.Remove(filepath.Join(s.cfg.Uploads, filepath.FromSlash(got.Path)))
		return "", "", fail(ErrInput, "a file sent is at most 4 GiB")
	}
	return got.Path, got.Batch, nil
}

// keepIn keeps rel, checked, in batch ("" a new one).
func (s *Server) keepIn(batch, rel string, body io.Reader) (uploadedFile, error) {
	if batch == "" {
		batch = newBatch()
	}
	n, err := s.keepUpload(path.Join(batch, rel), body)
	if err != nil {
		return uploadedFile{}, err
	}
	s.recorded(rel, filepath.Join(s.cfg.Uploads, batch, filepath.FromSlash(rel)))
	return uploadedFile{Path: path.Join(batch, rel), Batch: batch, Bytes: n}, nil
}

// keep writes body to rel in Uploads, through a root that no link or
// name leads out of; nothing is left of a file not written whole.
func (s *Server) keepUpload(rel string, body io.Reader) (int64, error) {
	if err := os.MkdirAll(s.cfg.Uploads, 0o750); err != nil {
		return 0, fail(errUploadIO, "cannot make the folder of the files sent")
	}
	root, err := os.OpenRoot(s.cfg.Uploads)
	if err != nil {
		return 0, fail(errUploadIO, "cannot open the folder of the files sent")
	}
	defer func() { _ = root.Close() }()
	name := filepath.FromSlash(rel)
	if err := root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return 0, fail(ErrInput, "cannot make the folder of "+rel)
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return 0, fail(ErrInput, rel+" was already sent")
	}
	if err != nil {
		return 0, fail(ErrInput, "cannot write "+rel)
	}
	n, err := io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = root.Remove(name)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return 0, fail(ErrInput, "a file sent is at most 4 GiB")
		}
		return 0, fail(ErrInput, "the file was not received whole")
	}
	return n, nil
}

// keptImages keeps the images sent with a message in a batch of their
// own, and says where each is: the model sees an image, and a tool that
// starts from one (an image made from the person's logo) reads it there.
// A server that keeps no files sent keeps none. drop removes the batch:
// for a run that does not start, and for a batch not kept whole.
func (s *Server) keptImages(in []attachmentIn) (parts []agent.Part, drop func(), err error) {
	drop = func() {}
	if s.cfg.Uploads == "" {
		return nil, drop, nil
	}
	batch, taken := newBatch(), map[string]bool{}
	drop = func() { _ = os.RemoveAll(filepath.Join(s.cfg.Uploads, batch)) }
	for i, a := range in {
		if imageExt[a.MIME] == "" {
			continue
		}
		name := imageName(a, i, taken)
		if _, err := s.keepUpload(path.Join(batch, name), bytes.NewReader(a.Data)); err != nil {
			drop()
			return nil, func() {}, err
		}
		parts = append(parts, agent.Part{Type: agent.PartContext, Source: attachedImage, MIME: a.MIME,
			Text: "The user's image " + strconv.Itoa(len(parts)+1) + " above is also a file.\nPath: " + filepath.Join(s.cfg.Uploads, batch, name)})
	}
	return parts, drop, nil
}

// imageName is the name an image sent is kept under: its own, when it is
// one name of a file with no slash, else image-N; with its type's
// extension (an image is never kept as a page or a program), at most 200
// bytes, and one not yet taken in the batch.
func imageName(a attachmentIn, i int, taken map[string]bool) string {
	stem := strings.TrimSuffix(a.Name, filepath.Ext(a.Name))
	stem = strings.TrimRight(safeCut(stem, 200), ". ") // Windows drops them
	if _, err := uploadPath(stem); err != nil || strings.Contains(stem, "/") {
		stem = "image-" + strconv.Itoa(i+1)
	}
	ext := imageExt[a.MIME]
	name := stem + ext
	for n := 2; taken[strings.ToLower(name)]; n++ {
		name = stem + "-" + strconv.Itoa(n) + ext
	}
	taken[strings.ToLower(name)] = true
	return name
}

// safeCut is s cut to at most n bytes, whole characters.
func safeCut(s string, n int) string {
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// imageExt is the extension of an image's type.
var imageExt = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// sentIn is a file or a folder a run's input names, by its path in
// Uploads (as uploadFile answered it, or its folder).
type sentIn struct {
	Path   string `json:"path"`
	Folder bool   `json:"folder,omitempty"`
}

// sent are the parts that say what was sent with a message: each file or
// folder (there, in a batch) and each link.
func (s *Server) sent(ctx context.Context, files []sentIn, links []string) ([]agent.Part, error) {
	if len(files) == 0 && len(links) == 0 {
		return nil, nil
	}
	parts, err := s.sentFiles(ctx, files)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		p, err := linkPart(l)
		if err != nil {
			return nil, err
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// sentFiles say the files and folders sent, each checked.
func (s *Server) sentFiles(ctx context.Context, files []sentIn) ([]agent.Part, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if s.cfg.Uploads == "" {
		return nil, fail(ErrInput, "this server keeps no files sent")
	}
	root, err := os.OpenRoot(s.cfg.Uploads)
	if err != nil {
		return nil, fail(ErrInput, "the files sent are not there")
	}
	defer func() { _ = root.Close() }()
	parts, room := make([]agent.Part, 0, len(files)), maxSentWords
	for _, f := range files {
		p, err := s.sentPart(root, f)
		if err != nil {
			return nil, err
		}
		if words := s.sentWords(ctx, f, room); words != "" {
			p.Text += "\n" + words
			room = max(room-len(words), 0)
		}
		parts = append(parts, p)
	}
	return parts, nil
}

// sentWords is what the host says of a recording sent (Config.Words): an
// agent told only where it is may answer without reading it (23/12).
func (s *Server) sentWords(ctx context.Context, f sentIn, room int) string {
	if f.Folder || s.cfg.Words == nil || !IsRecording(f.Path) {
		return ""
	}
	return s.cfg.Words(ctx, filepath.Join(s.cfg.Uploads, filepath.FromSlash(f.Path)), room)
}

// sentPart says one file or folder: checked in a batch and there, of the
// kind named.
func (s *Server) sentPart(root *os.Root, f sentIn) (agent.Part, error) {
	name, info, err := sentEntry(root, f)
	if err != nil {
		return agent.Part{}, err
	}
	where := filepath.Join(s.cfg.Uploads, name)
	if f.Folder {
		count, size := folderSize(root, name)
		return agent.Part{Type: agent.PartContext, Source: attachedFolder, Text: "The user attached a folder.\nPath: " +
			where + "\nFiles: " + strconv.Itoa(count) + "\nSize: " + strconv.FormatInt(size, 10) + " bytes"}, nil
	}
	m, _, err := mime.ParseMediaType(mime.TypeByExtension(filepath.Ext(name)))
	if err != nil || m == "" {
		m = "application/octet-stream"
	}
	return agent.Part{Type: agent.PartContext, Source: attachedFile, MIME: m, Text: "The user attached a file.\nPath: " +
		where + "\nType: " + m + "\nSize: " + strconv.FormatInt(info.Size(), 10) + " bytes"}, nil
}

// sentEntry is a file or folder sent, there in a batch as named: its
// name in Uploads.
func sentEntry(root *os.Root, f sentIn) (string, fs.FileInfo, error) {
	rel, err := uploadPath(f.Path)
	batch, _, _ := strings.Cut(rel, "/")
	if err != nil || !batchName.MatchString(batch) || rel == batch {
		return "", nil, fail(ErrInput, "no file sent at "+f.Path)
	}
	name := filepath.FromSlash(rel)
	info, err := root.Lstat(name)
	if err != nil || info.IsDir() != f.Folder || !(info.Mode().IsRegular() || info.IsDir()) {
		return "", nil, fail(ErrInput, "no file sent at "+f.Path)
	}
	return name, info, nil
}

// folderSize counts a folder's files and their bytes (the first
// maxFolderWalk).
func folderSize(root *os.Root, name string) (count int, size int64) {
	_ = fs.WalkDir(root.FS(), filepath.ToSlash(name), func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if count++; count >= maxFolderWalk {
			return fs.SkipAll
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	})
	return count, size
}

// linkPart says a link: an address of the web, whole, on one line.
func linkPart(l string) (agent.Part, error) {
	u, err := url.Parse(l)
	if err != nil || len(l) > maxLinkBytes || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		strings.IndexFunc(l, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return agent.Part{}, fail(ErrInput, "a link is an http or https address, at most 2048 bytes")
	}
	return agent.Part{Type: agent.PartContext, Source: attachedLink, Text: "The user shared a link.\nURL: " + l}, nil
}

// isSent says a part is one of what sent says.
func isSent(p agent.Part) bool {
	return p.Type == agent.PartContext && (p.Source == attachedFile || p.Source == attachedFolder || p.Source == attachedLink)
}

// sentField is a field of what a sent part says ("Path", "Size"…).
func sentField(p agent.Part, field string) string {
	for line := range strings.Lines(p.Text) {
		if v, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), field+": "); ok {
			return v
		}
	}
	return ""
}

// sentAttachment is a sent part as the history lists it.
func sentAttachment(p agent.Part) Attachment {
	a := Attachment{Type: agent.PartType(strings.TrimPrefix(p.Source, "attached:")), MIME: p.MIME}
	if a.Type == "link" {
		a.URL = sentField(p, "URL")
		return a
	}
	where := sentField(p, "Path")
	a.Name = filepath.Base(where)
	size, _ := strconv.ParseInt(strings.TrimSuffix(sentField(p, "Size"), " bytes"), 10, 64)
	a.Bytes = size
	if a.Type == "folder" {
		a.Files, _ = strconv.Atoi(sentField(p, "Files"))
	}
	return a
}

// sentPlace is where a sent file or folder is, if it is still in Uploads
// as it was sent (the path a history holds is checked again).
func (s *Server) sentPlace(p agent.Part) (string, error) {
	gone := fail(ErrNotFound, "the file is no longer where it was sent")
	if !isSent(p) || p.Source == attachedLink {
		return "", fail(ErrNotFound, "only a file or a folder sent is opened")
	}
	where := sentField(p, "Path")
	rel, err := filepath.Rel(s.cfg.Uploads, where)
	if s.cfg.Uploads == "" || err != nil || !inBatch(rel) || !s.there(rel, p.Source == attachedFolder) {
		return "", gone
	}
	return where, nil
}

// inBatch says rel, in Uploads, is inside one of its batches: not Uploads
// itself, a batch alone or another folder.
func inBatch(rel string) bool {
	slash := filepath.ToSlash(rel)
	batch, _, _ := strings.Cut(slash, "/")
	return filepath.IsLocal(rel) && rel != "." && batchName.MatchString(batch) && slash != batch
}

// there says rel is in Uploads, a folder or a file as said, through no
// link.
func (s *Server) there(rel string, folder bool) bool {
	root, err := os.OpenRoot(s.cfg.Uploads)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(rel)
	return err == nil && info.IsDir() == folder && (info.Mode().IsRegular() || info.IsDir())
}
