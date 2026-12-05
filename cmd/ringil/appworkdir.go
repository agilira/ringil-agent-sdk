// appworkdir.go: the folder serve's chats work in, from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// workdirIO is the working folder's API body.
type workdirIO struct {
	// Dir is where serve works now; the next start takes Set.
	Dir string `json:"dir"`
	// Default is Ringil in the user's Documents, the folder with none set.
	Default string `json:"default,omitzero"`
	// Set is serve.workdir in ringil.yaml, "" for the default.
	Set string `json:"set,omitzero"`
	// Pick: the system has a folder dialog serve can show.
	Pick bool `json:"pick,omitzero"`
	// Missing is the folder chosen, not there at serve's start: serve works
	// in the default until it is back (at the next start).
	Missing string `json:"missing,omitzero"`
	// Fixed says why the app cannot change it: "container" (the mounts
	// decide) or "flag" (--workspace given to ringil serve).
	Fixed string `json:"fixed,omitzero"`
}

// The working folder's API, mounted with the settings:
//
//	GET  /v1/settings/workdir        {"dir","default"?,"set"?,"missing"?,"pick"?,"fixed"?} where the chats work and leave their files; missing: the folder set, not there at serve's start (it works in the default)
//	PUT  /v1/settings/workdir        {"dir"} keep it in ringil.yaml (serve.workdir), "" for the default; in force at serve's next start
//	POST /v1/settings/workdir/pick   {"for"?} → {"dir"} the system's folder dialog on the person's computer: the folder chosen, "" if closed; for: "memory" or "scratchpads", else the chats' files
func (c *cli) mountWorkdir(octx *orpheus.Context, srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/workdir", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.workdirNow(octx))
	}))
	srv.Mount("PUT /v1/settings/workdir", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.putWorkdir(w, r, octx)
	}))
	srv.Mount("POST /v1/settings/workdir/pick", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.pickWorkdir(w, r, octx)
	}))
}

// putWorkdir keeps the folder asked in ringil.yaml, once it is one serve
// can work in.
func (c *cli) putWorkdir(w http.ResponseWriter, r *http.Request, octx *orpheus.Context) {
	var in struct {
		Dir string `json:"dir"`
	}
	if !decodeJSON(w, r, &in) || !c.workdirChangeable(w, octx) {
		return
	}
	dir, err := c.checkWorkdir(in.Dir, octx)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return
	}
	c.change(w, func(f *config) *refusal {
		if err := usableFolder(dir); err != nil {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", describe(err)}
		}
		f.Serve.Workdir = dir
		return nil
	}, func(ed *edit) { ed.set("serve.workdir", dir) })
}

// checkWorkdir is the folder to keep for raw: "" for the default (asked,
// or the default's own path: no restart for it), else an absolute path
// through the gate and outside ringil's own.
func (c *cli) checkWorkdir(raw string, octx *orpheus.Context) (string, error) {
	if raw == "" {
		return "", nil
	}
	if !filepath.IsAbs(raw) {
		return "", errors.New(ErrUsage, "the folder is an absolute path")
	}
	if err := gatePath("the folder", raw); err != nil {
		return "", err
	}
	dir := filepath.Clean(raw)
	if err := c.notOwn(dir, "the folder"); err != nil {
		return "", err
	}
	if def := c.workdirNow(octx).Default; def != "" && filepath.Clean(def) == dir {
		return "", nil
	}
	return dir, nil
}

// pickWorkdir shows the system's folder dialog, one at a time, and
// answers the folder chosen ("" if closed).
func (c *cli) pickWorkdir(w http.ResponseWriter, r *http.Request, octx *orpheus.Context) {
	var in struct {
		For string `json:"for"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in) // no body: the chats' files
	title, ok := pickTitles[in.For]
	if !ok {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", `"for" is "memory", "scratchpads" or nothing`)
		return
	}
	if in.For == "" && !c.workdirChangeable(w, octx) {
		return
	}
	if !c.canPick() {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", "this system has no folder dialog: write the folder's path")
		return
	}
	if !c.picking.TryLock() {
		fail(w, http.StatusConflict, "SETTINGS_BUSY", "a folder dialog is open already")
		return
	}
	defer c.picking.Unlock()
	start, _ := c.cwd()
	dir, err := c.pickFolder(r.Context(), existingDir(start), title)
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", describe(err))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Dir string `json:"dir"`
	}{dir})
}

// pickTitles name the folder dialog by what the folder is for.
var pickTitles = map[string]string{
	"":            "Ringil: the folder for the chats' files",
	"memory":      "Ringil: the folder for the memory",
	"scratchpads": "Ringil: the folder for the scratchpads kept",
}

// existingDir is p, or its nearest ancestor folder still on disk, or "".
func existingDir(p string) string {
	for p != "" {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
		next := filepath.Dir(p)
		if next == p {
			return ""
		}
		p = next
	}
	return ""
}

// usableFolder: dir is a folder serve can work in, made if missing: a
// file, a folder it may not write in, a drive not there would stop its
// next start.
func usableFolder(dir string) error {
	if dir == "" {
		return nil
	}
	// only the folder itself is made, in a folder there: a path on a drive
	// not plugged in would make its whole chain on the main disk
	if !isDir(dir) {
		if parent := filepath.Dir(dir); !isDir(parent) {
			return errors.New(ErrUsage, "the folder that would hold it is not there: "+parent)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return errors.Wrap(err, ErrUsage, "the folder cannot be made: "+dir)
		}
	}
	if err := markWorkdir(dir); err != nil { // and serve can write there
		return errors.Wrap(err, ErrUsage, "the folder cannot be written in: "+dir)
	}
	return nil
}

// workdirMarker marks the folder chosen for the chats' files as the one
// chosen: a mount point left empty while its drive is not plugged in is
// a folder there, but not this one.
const workdirMarker = ".ringil-a"

// markWorkdir puts the marker in dir, through a Root: a link at its name
// never writes it elsewhere.
func markWorkdir(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := root.OpenFile(workdirMarker, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString("Ringil keeps the chats' files in this folder. Leave this file: without it Ringil takes the folder for missing (a drive not plugged in).\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// marked: dir holds the marker, a file of its own (not a link).
func marked(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, workdirMarker))
	return err == nil && info.Mode().IsRegular()
}

// readyWorkdir: dir is there on disk with its marker.
func readyWorkdir(dir string) bool {
	return isDir(dir) && marked(dir)
}

// missingWorkdir is the folder chosen that serve did not find at its
// start, while it still is not there and no other is chosen; "" none.
func (c *cli) missingWorkdir() string {
	if m := c.workdirMissing; m != "" && c.conf().Serve.Workdir == m && !readyWorkdir(m) {
		return m
	}
	return ""
}

// workdirNow is where serve works, and what the app may do about it.
func (c *cli) workdirNow(octx *orpheus.Context) workdirIO {
	out := workdirIO{Fixed: c.workdirFixed(octx)}
	out.Missing = c.missingWorkdir()
	out.Dir, _ = c.cwd()
	if out.Fixed == "" { // fixed, the file's folder is not the next start's
		out.Set = c.conf().Serve.Workdir
		if docs, err := c.documents(); err == nil {
			out.Default = filepath.Join(docs, "Ringil")
		}
		out.Pick = c.canPick()
	}
	return out
}

// workdirFixed says why the app cannot change the working folder: in a
// container the mounts decide, and --workspace given to ringil serve wins
// over ringil.yaml; "" when it can.
func (c *cli) workdirFixed(octx *orpheus.Context) string {
	switch {
	case c.inContainer():
		return "container"
	case octx != nil && len(octx.GetFlagStringSlice("workspace")) > 0:
		return "flag"
	}
	return ""
}

// workdirChangeable answers 409 when the app cannot change the folder.
func (c *cli) workdirChangeable(w http.ResponseWriter, octx *orpheus.Context) bool {
	switch c.workdirFixed(octx) {
	case "container":
		fail(w, http.StatusConflict, "SETTINGS_FIXED", "in a container the folder is the one serve started in: mount another")
		return false
	case "flag":
		fail(w, http.StatusConflict, "SETTINGS_FIXED", "ringil serve was started with --workspace, which wins over the settings")
		return false
	}
	return true
}
