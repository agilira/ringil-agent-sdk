// appworkdir.go: the folder serve's chats work in, as the app sees it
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
)

// The working folder is fixed (09/12): Ringil in the user's Documents,
// where an install and every update find it. The app does not move it;
// each work shows its own folder (14/12).

// workdirIO is the working folder's API body.
type workdirIO struct {
	// Dir is where serve works.
	Dir string `json:"dir"`
	// Pick: the system has a folder dialog serve can show.
	Pick bool `json:"pick,omitzero"`
	// Open: the folder is on this computer (not in a container, where it
	// is the container's): a project's deleted with it is gone for good.
	Open bool `json:"open,omitzero"`
}

// The working folder's API, mounted with the settings:
//
//	GET  /v1/settings/workdir        {"dir","pick"?,"open"?}
//	POST /v1/settings/workdir/pick   {"for":"scratchpads"} the folder dialog: {"dir"} ("" closed)
func (c *cli) mountWorkdir(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/workdir", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.workdirNow())
	}))
	srv.Mount("POST /v1/settings/workdir/pick", http.HandlerFunc(c.pickWorkdir))
}

// workdirNow is where serve works, and what the app may do with it.
func (c *cli) workdirNow() workdirIO {
	dir, _ := c.cwd()
	return workdirIO{Dir: dir, Pick: c.canPick(), Open: !c.inContainer()}
}

// pickWorkdir shows the system's folder dialog, one at a time, for the
// scratchpads kept, and answers the folder chosen ("" if closed).
func (c *cli) pickWorkdir(w http.ResponseWriter, r *http.Request) {
	var in struct {
		For string `json:"for"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in)
	if in.For != "scratchpads" {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", `"for" is "scratchpads"`)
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
	dir, err := c.pickFolder(r.Context(), existingDir(start), "Ringil: the folder for the scratchpads kept")
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", describe(err))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Dir string `json:"dir"`
	}{dir})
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
