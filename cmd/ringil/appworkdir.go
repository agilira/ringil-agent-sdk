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
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/agilira/go-errors"
)

// The working folder is fixed (09/12): Ringil in the user's Documents,
// where an install and every update find it. The app opens it; it does
// not move it.

// workdirIO is the working folder's API body.
type workdirIO struct {
	// Dir is where serve works.
	Dir string `json:"dir"`
	// Pick: the system has a folder dialog serve can show.
	Pick bool `json:"pick,omitzero"`
	// Open: the app can open the folder on this computer (not in a
	// container, where it is the container's).
	Open bool `json:"open,omitzero"`
}

// The working folder's API, mounted with the settings:
//
//	GET  /v1/settings/workdir        {"dir","pick"?,"open"?}
//	POST /v1/settings/workdir/open   the folder in the computer's file manager
//	POST /v1/settings/workdir/pick   {"for":"scratchpads"} the folder dialog: {"dir"} ("" closed)
func (c *cli) mountWorkdir(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/settings/workdir", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.workdirNow())
	}))
	srv.Mount("POST /v1/settings/workdir/open", http.HandlerFunc(c.openWorkdir))
	srv.Mount("POST /v1/settings/workdir/pick", http.HandlerFunc(c.pickWorkdir))
}

// workdirNow is where serve works, and what the app may do with it.
func (c *cli) workdirNow() workdirIO {
	dir, _ := c.cwd()
	return workdirIO{Dir: dir, Pick: c.canPick(), Open: !c.inContainer()}
}

// openWorkdir shows the working folder in the computer's file manager.
func (c *cli) openWorkdir(w http.ResponseWriter, _ *http.Request) {
	if c.inContainer() {
		fail(w, http.StatusConflict, "SETTINGS_FIXED", "in a container the folder is the container's: open it where it is mounted")
		return
	}
	dir, err := c.cwd()
	if err == nil {
		err = c.openFolder(dir)
	}
	if err != nil {
		fail(w, http.StatusConflict, "SETTINGS_NO_DIALOG", describe(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// openFolder opens dir in the computer's file manager.
func openFolder(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir) // #nosec G204 -- the system's opener on serve's own working folder, no shell
	case "windows":
		cmd = exec.Command("explorer", dir) // #nosec G204 -- as above
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New(ErrUsage, "no graphical session to open it in")
		}
		cmd = exec.Command("xdg-open", dir) // #nosec G204 -- as above
	}
	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, ErrUsage, "it could not be opened")
	}
	go func() { _ = cmd.Wait() }()
	return nil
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
