// state.go: artifacts in the terminal
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/gallery"
)

// artifacts is the terminal's store: a scope per project. A run of serve
// (shared) works in the app's store instead, a scope per conversation:
// the two lists never meet (the files are where the user wanted them).
func (c *cli) artifacts() (*artifact.Local, error) {
	if c.shared {
		return c.appArtifacts()
	}
	return c.artifactStore("artifacts")
}

// appArtifacts is the store of serve's conversations, which the app reads.
func (c *cli) appArtifacts() (*artifact.Local, error) { return c.artifactStore("app-artifacts") }

// appKept are the app's artifacts and its gallery.
func (c *cli) appKept() (*artifact.Local, *gallery.Local, error) {
	arts, err := c.appArtifacts()
	if err != nil {
		return nil, nil, err
	}
	gal, err := c.appGallery()
	return arts, gal, err
}

// appGallery is the app's media gallery (11/12): the copies of the media
// a person kept, in the data directory, where they outlive the chats and
// the folders they were made in.
func (c *cli) appGallery() (*gallery.Local, error) {
	data, err := c.dataDir()
	if err != nil {
		return nil, errors.Wrap(err, clierr.Usage, "no user data directory")
	}
	return gallery.NewLocal(filepath.Join(data, "gallery"))
}

// galleryFiles is the folder of the gallery's copies, which the owner's
// own chat reads and never writes (24/12, Antonio: it takes a media from
// the gallery when asked); none elsewhere, or before the first is kept.
func (c *cli) galleryFiles() []string {
	if c.dataDir == nil || !c.inApp() {
		return nil
	}
	data, err := c.dataDir()
	if err != nil {
		return nil
	}
	dir := filepath.Join(data, "gallery", "files")
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return nil
	}
	return []string{dir}
}

func (c *cli) artifactStore(name string) (*artifact.Local, error) {
	base, err := c.configDir()
	if err != nil {
		return nil, errors.Wrap(err, clierr.Usage, "no user config directory")
	}
	return artifact.NewLocal(filepath.Join(base, "ringil", name))
}

// artifactScope is the project of the start directory: the agent, its
// workers and its workflows publish and read there.
func (c *cli) artifactScope() (string, error) {
	cwd, err := c.cwd()
	if err != nil {
		return "", err
	}
	return projectKey(cwd), nil
}

// artifactTools: in the terminal the agent and its workers add the
// files they made for the user to the project's artifacts; in serve a
// run's context gives its conversation, the only scope it and its workers
// add to (without one there is none). Either finds every artifact of its
// store, to open one again from another conversation.
func (c *cli) artifactTools(worker, canAdd bool) []agent.Tool {
	store, err := c.artifacts()
	if err != nil {
		return nil
	}
	by := "agent"
	if worker {
		by = "worker"
	}
	access := artifact.Access{By: by}
	if canAdd {
		access.Files = c.madeFile
	}
	if !c.shared {
		if access.Scope, err = c.artifactScope(); err != nil {
			return nil
		}
	}
	if c.keepsApart() {
		return c.lookGuards(artifact.Tools(ownStore{store, c}, access))
	}
	return artifact.Tools(store, access)
}

// maxFileArtifact bounds a file the agent adds as an artifact: it is read
// whole, for its digest.
const maxFileArtifact = 256 << 20

// madeFile is a file the agent made, read as read_file reads.
func (c *cli) madeFile(ctx context.Context, path string) (artifact.Made, error) {
	if c.ws == nil {
		return artifact.Made{}, agent.ToolError(artifact.ErrInput, "No files are open to this agent.")
	}
	f, err := c.ws.ReadFile(ctx, path, maxFileArtifact)
	return artifact.Made{Data: f.Data, MediaType: f.MediaType, Path: f.Path}, err
}

// cmdArtifacts lists this project's artifacts: their IDs (for artifact
// rm), titles, files and whether a file is still there as it was.
func (c *cli) cmdArtifacts(ctx *orpheus.Context) error {
	store, err := c.artifacts()
	if err != nil {
		return err
	}
	scope, err := c.artifactScope()
	if err != nil {
		return err
	}
	list, err := store.List(ctx.Context(), scope)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return c.line("no artifacts for this project")
	}
	for _, a := range list {
		state := ""
		if st := artifact.StateOf(a); st != artifact.Present {
			state = "  (" + st + ")"
		}
		// Model-written titles: escape sequences could rewrite the terminal.
		if err := c.line(a.ID + "  " + strconv.Quote(clean(a.Title)) + "  " + clean(a.Path) + "  " + a.Updated.Format("2006-01-02 15:04") + state); err != nil {
			return err
		}
	}
	return nil
}

// cmdArtifactRemove takes artifacts off the list; their files stay.
func (c *cli) cmdArtifactRemove(ctx *orpheus.Context) error {
	if len(ctx.Positional()) == 0 {
		return errors.New(clierr.Usage, "ringil artifact rm <id...>")
	}
	store, err := c.artifacts()
	if err != nil {
		return err
	}
	for _, id := range ctx.Positional() {
		if err := store.Remove(ctx.Context(), id); err != nil {
			return err
		}
	}
	return nil
}
