// applocal.go: files and folders of this computer the person gave the app
// by their path (dropped on the desktop window, chosen in a native dialog)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// The desktop window on Linux (WebKitGTK) gives the page no folder: its
// file dialog picks files only, and a folder dropped on it comes without
// what it holds (08/12). There the window gives the app the paths of
// what is dropped, the folder dialog is the system's, and the server
// copies from those paths: into the files sent with a message, or into a
// project's folder. A path is checked as a linked folder is: no system or
// credentials place, none of ringil's own, nothing that holds keys.

// Bounds of a folder copied: its files, and how deep.
const (
	maxLocalFiles = 10_000
	maxLocalDepth = 32
	// maxLocalRead: a file the app takes itself (a PDF to the model is
	// at most 20 MiB); a larger one is copied by the server
	maxLocalRead = 32 << 20
	// maxLocalBytes: a folder copied, all its files
	maxLocalBytes = 16 << 30
)

// localIn is a path of this computer, to check or copy.
type localIn struct {
	// From: the file or the folder, an absolute path
	From string `json:"from"`
	// As: its name in the batch, as the app planned it (uploads only)
	As string `json:"as"`
	// Batch: the batch of the message's files so far, "" for a new one
	Batch string `json:"batch"`
}

// localOut says what a path is, or where it was copied.
type localOut struct {
	Path   string `json:"path"`
	Name   string `json:"name,omitempty"`
	Folder bool   `json:"folder,omitempty"`
	Batch  string `json:"batch,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
}

// mountLocal adds the routes of the paths of this computer, for the
// desktop window only (serve.go): a page served elsewhere reads no file
// of the host by its path.
//
//	POST /v1/local/check {from}                 {path,name,folder?,bytes?}: what it is, if the app may take it
//	POST /v1/local/read {from}                  the file itself, at most maxLocalRead: one the app sends as itself (an image to the model)
//	POST /v1/local/list {from}                  {files:[{path,name,bytes}]}: a folder's files, as a copy would take them (a document's context reads them one by one)
//	POST /v1/uploads/local {from,as,batch?}     {path,batch,folder?}: copied into the files sent, as POST /v1/uploads would
//	POST /v1/projects/{id}/import {from}        {path}: copied into the project's folder
func (c *cli) mountLocal(srv *serve.Server) {
	srv.Mount("POST /v1/local/check", http.HandlerFunc(c.checkLocalPath))
	srv.Mount("POST /v1/local/read", http.HandlerFunc(c.readLocal))
	srv.Mount("POST /v1/local/list", http.HandlerFunc(c.listLocalPath))
	srv.Mount("POST /v1/uploads/local", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c.uploadLocal(srv, w, r) }))
	srv.Mount("POST /v1/projects/{id}/import", http.HandlerFunc(c.importLocal))
}

// readLocalIn reads a request's path, checked.
func (c *cli) readLocalIn(w http.ResponseWriter, r *http.Request) (localIn, string, fs.FileInfo, bool) {
	var in localIn
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "LOCAL", "send {\"from\": an absolute path}")
		return in, "", nil, false
	}
	from, info, err := c.checkLocal(in.From)
	if err != nil {
		fail(w, http.StatusBadRequest, "LOCAL", describe(err))
		return in, "", nil, false
	}
	return in, from, info, true
}

// checkLocal checks a path the app was given: absolute, a file or a
// folder there, in no place no agent reads.
func (c *cli) checkLocal(raw string) (string, fs.FileInfo, error) {
	const what = "a file or a folder given"
	if !filepath.IsAbs(raw) {
		return "", nil, errors.New(project.ErrInput, what+" is an absolute path")
	}
	if err := gatePath(what, raw); err != nil {
		return "", nil, errors.New(project.ErrInput, describe(err))
	}
	from := filepath.Clean(raw)
	if err := c.notOwn(from, what); err != nil {
		return "", nil, errors.New(project.ErrInput, describe(err))
	}
	info, err := localInfo(from)
	return from, info, err
}

// localInfo is what the path from is: a file or a folder there, holding
// no keys, a file no larger than one sent.
func localInfo(from string) (fs.FileInfo, error) {
	const what = "a file or a folder given"
	info, err := os.Stat(from)
	switch {
	case err != nil || !(info.IsDir() || info.Mode().IsRegular()):
		return nil, errors.New(project.ErrInput, what+" is not a file or a folder there: "+from)
	case files.Excluded(absReal(from), files.DefaultExclude):
		return nil, errors.New(project.ErrInput, what+" holds credentials or keys, which no agent reads: "+from)
	case !info.IsDir() && info.Size() > maxUpload:
		return nil, errors.New(project.ErrInput, "a file sent is at most 4 GiB: "+from)
	}
	return info, nil
}

// checkLocalPath answers POST /v1/local/check.
func (c *cli) checkLocalPath(w http.ResponseWriter, r *http.Request) {
	_, from, info, ok := c.readLocalIn(w, r)
	if !ok {
		return
	}
	out := localOut{Path: from, Name: filepath.Base(from), Folder: info.IsDir()}
	if !info.IsDir() {
		out.Bytes = info.Size()
	}
	writeJSON(w, http.StatusOK, out)
}

// listLocalPath answers POST /v1/local/list: the files of a folder, as
// localFiles would take them, each by its path (to read) and by its
// slash path in the folder (its name), with its bytes.
func (c *cli) listLocalPath(w http.ResponseWriter, r *http.Request) {
	_, from, info, ok := c.readLocalIn(w, r)
	if !ok {
		return
	}
	if !info.IsDir() {
		fail(w, http.StatusBadRequest, "LOCAL", "not a folder: "+from)
		return
	}
	dir := absReal(from)
	found, err := listLocal(dir)
	if err != nil {
		fail(w, http.StatusBadRequest, "LOCAL", describe(err))
		return
	}
	out := make([]localOut, 0, len(found))
	for _, rel := range found {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			out = append(out, localOut{Path: p, Name: rel, Bytes: fi.Size()})
		}
	}
	writeJSON(w, http.StatusOK, map[string][]localOut{"files": out})
}

// localFiles calls fn on each file of the folder dir, by its slash path
// in it, open: links, and what no agent reads, are left; more than
// maxLocalFiles or maxLocalBytes, or deeper than maxLocalDepth (with the
// folder's own name), is refused before any. The folder is walked where
// it is (a link to a folder, followed once), and each file is opened
// through a root of it, by a name no link leads out of.
func localFiles(dir string, fn func(rel string, body io.Reader) error) error {
	dir = absReal(dir)
	found, err := listLocal(dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Wrap(err, project.ErrInput, "the folder cannot be read")
	}
	defer func() { _ = root.Close() }()
	for _, rel := range found {
		if err := rootFile(root, rel, fn); err != nil {
			return err
		}
	}
	return nil
}

// localList is what listLocal found so far: the files, their bytes.
type localList struct {
	found []string
	total int64
}

// listLocal lists the files of dir to copy, by their slash paths in it.
func listLocal(dir string) ([]string, error) {
	var l localList
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		return l.add(dir, p, d)
	})
	if err != nil && !errors.HasCode(err, project.ErrInput) {
		return nil, errors.Wrap(err, project.ErrInput, "the folder cannot be read")
	}
	return l.found, err
}

// add takes the entry p of the walk of dir: a file to copy, a folder to
// walk, or one left.
func (l *localList) add(dir, p string, d fs.DirEntry) error {
	rel, _ := filepath.Rel(dir, p)
	rel = filepath.ToSlash(rel)
	switch {
	case files.Excluded(p, files.DefaultExclude) && d.IsDir():
		return filepath.SkipDir
	case files.Excluded(p, files.DefaultExclude):
		return nil
	case strings.Count(rel, "/") >= maxLocalDepth-1:
		return errors.New(project.ErrInput, "the folder is more than 31 deep: "+rel)
	case d.IsDir() || !d.Type().IsRegular():
		return nil // a folder, walked; a link or a device, left
	}
	return l.take(rel, d)
}

// take counts the file rel in, within the bounds of a folder copied.
func (l *localList) take(rel string, d fs.DirEntry) error {
	if len(l.found) == maxLocalFiles {
		return errors.New(project.ErrInput, "the folder holds more than 10000 files")
	}
	if info, err := d.Info(); err == nil {
		l.total += info.Size()
	}
	if l.total > maxLocalBytes {
		return errors.New(project.ErrInput, "the folder holds more than 16 GiB")
	}
	l.found = append(l.found, rel)
	return nil
}

// rootFile calls fn on the file rel of root, open; one made a link since
// it was listed is left, as one listed so.
func rootFile(root *os.Root, rel string, fn func(rel string, body io.Reader) error) error {
	name := filepath.FromSlash(rel)
	if info, err := root.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return errors.Wrap(err, project.ErrInput, "cannot read "+rel)
	}
	defer func() { _ = f.Close() }()
	return readFile(f, rel, fn)
}

// readFile calls fn on f, if it is a file of no more than a file sent
// may be.
func readFile(f *os.File, rel string, fn func(rel string, body io.Reader) error) error {
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxUpload {
		return errors.New(project.ErrInput, "not a file of at most 4 GiB: "+rel)
	}
	return fn(rel, f)
}

// withFile calls fn on the file at abs, open, if it is no more than a
// file sent may be.
func withFile(abs string, fn func(io.Reader) error) error {
	f, err := os.Open(abs) // #nosec G304 -- a path the person gave, checked by checkLocal
	if err != nil {
		return errors.Wrap(err, project.ErrInput, "cannot read "+abs)
	}
	defer func() { _ = f.Close() }()
	return readFile(f, abs, func(_ string, body io.Reader) error { return fn(body) })
}

// uploadLocal answers POST /v1/uploads/local: the file, or the folder
// whole, kept with the message's files as the app would send them. A
// folder not copied whole leaves nothing.
func (c *cli) uploadLocal(srv *serve.Server, w http.ResponseWriter, r *http.Request) {
	in, from, info, ok := c.readLocalIn(w, r)
	if !ok {
		return
	}
	if !validFileName(in.As) {
		fail(w, http.StatusBadRequest, "LOCAL", `"as" is the name it is sent under`)
		return
	}
	// batch: the one the server answered, once a file is kept in it (the
	// app's, checked by it; or one it made)
	batch, asked := "", in.Batch
	keep := func(rel string, body io.Reader) error {
		_, b, err := srv.KeepUpload(cmp.Or(batch, asked), rel, body)
		if err == nil {
			batch = b
		}
		return err
	}
	if !info.IsDir() {
		if err := withFile(from, func(body io.Reader) error { return keep(in.As, body) }); err != nil {
			fail(w, http.StatusBadRequest, "LOCAL", describe(err))
			return
		}
		writeJSON(w, http.StatusCreated, localOut{Path: path.Join(batch, in.As), Batch: batch})
		return
	}
	err := localFiles(from, func(rel string, body io.Reader) error { return keep(in.As+"/"+rel, body) })
	if err != nil {
		if batch != "" { // what was copied of it; the batch too, if it was new and is empty
			_ = os.RemoveAll(filepath.Join(c.uploads(), batch, in.As))
			_ = os.Remove(filepath.Join(c.uploads(), batch))
		}
		fail(w, http.StatusBadRequest, "LOCAL", describe(err))
		return
	}
	if batch == "" {
		fail(w, http.StatusBadRequest, "LOCAL", "the folder has no file to send: "+from)
		return
	}
	writeJSON(w, http.StatusCreated, localOut{Path: path.Join(batch, in.As), Batch: batch, Folder: true})
}

// importLocal answers POST /v1/projects/{id}/import: the file, or the
// folder with what it holds, copied into the project's folder under a
// name not taken there ("Foto", then "Foto 2"). A folder is copied into
// a hidden one first, then named: one not copied whole leaves nothing.
// It answers the path it is at.
func (c *cli) importLocal(w http.ResponseWriter, r *http.Request) {
	_, from, info, ok := c.readLocalIn(w, r)
	if !ok {
		return
	}
	folder := c.projectFolderFor(w, r.PathValue("id"))
	if folder == "" {
		return
	}
	name := filepath.Base(from)
	if !validFileName(name) {
		fail(w, http.StatusBadRequest, "LOCAL", "a name the project's folder cannot hold: "+name)
		return
	}
	var at string
	var err error
	if info.IsDir() {
		at, err = importFolder(folder, name, from)
	} else {
		err = withFile(from, func(body io.Reader) error {
			at, err = saveUpload(folder, name, body)
			return err
		})
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "LOCAL", describe(err))
		return
	}
	c.recordedIn(filepath.Join(folder, filepath.FromSlash(at)))
	writeJSON(w, http.StatusCreated, localOut{Path: at, Folder: info.IsDir()})
}

// importFolder copies the folder from into folder, as name or the first
// free name after it; nothing is left of one not copied whole.
func importFolder(folder, name, from string) (string, error) {
	var b [4]byte
	_, _ = rand.Read(b[:])
	tmp := ".ringil-import-" + hex.EncodeToString(b[:])
	defer func() { _ = os.RemoveAll(filepath.Join(folder, tmp)) }() // gone once named
	err := localFiles(from, func(rel string, body io.Reader) error {
		if !validUploadPath(name + "/" + rel) {
			return nil // a name no folder of every system holds: left
		}
		_, err := saveUpload(folder, tmp+"/"+rel, body)
		return err
	})
	if err != nil {
		return "", err
	}
	if !isDir(filepath.Join(folder, tmp)) { // nothing in it to copy
		if err := os.Mkdir(filepath.Join(folder, tmp), 0o755); err != nil { // #nosec G301 -- a folder of the person's project, as the others there
			return "", errors.Wrap(err, project.ErrInput, "cannot make "+name)
		}
	}
	for n := 1; n < 1000; n++ {
		at := name
		if n > 1 {
			at += " " + strconv.Itoa(n)
		}
		if exists(filepath.Join(folder, at)) {
			continue
		}
		if err := os.Rename(filepath.Join(folder, tmp), filepath.Join(folder, at)); err != nil {
			return "", errors.Wrap(err, project.ErrInput, "cannot name the folder copied "+at)
		}
		return at, nil
	}
	return "", errors.New(project.ErrInput, "no free name for "+name)
}

// readLocal answers POST /v1/local/read: a file small enough for the app
// to hold, its bytes, typed by its extension.
func (c *cli) readLocal(w http.ResponseWriter, r *http.Request) {
	_, from, info, ok := c.readLocalIn(w, r)
	if !ok {
		return
	}
	if info.IsDir() || info.Size() > maxLocalRead {
		fail(w, http.StatusBadRequest, "LOCAL", "a file of at most 32 MiB is read here: "+from)
		return
	}
	started := false
	err := withFile(absReal(from), func(body io.Reader) error {
		started = true
		kind := mime.TypeByExtension(filepath.Ext(from))
		if kind == "" {
			kind = "application/octet-stream"
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox")
		_, err := io.Copy(w, io.LimitReader(body, maxLocalRead))
		return err
	})
	if err != nil && !started {
		fail(w, http.StatusBadRequest, "LOCAL", describe(err))
	}
}
