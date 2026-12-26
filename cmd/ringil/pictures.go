// pictures.go: where an image goes, a work's or one of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// An image asked for in a chat is a media, not a work (Antonio, 15/12: the
// library has the works, the gallery the media). It was still saved as a
// work, in a folder of its own: asked for a photo, the agent was told to
// start a work first, started an "illustration", was told that one is never
// generated, and drew a child on a bicycle in SVG (24/12). So an image of
// its own goes in the folder of the media and starts no work; one of the
// work the run is on goes in it.

// imagePath is where in's image is saved, whole: the run may go to another
// work while it is made.
func (c *cli) imagePath(in imageIn) string {
	if !c.movable() {
		return in.Path
	}
	return c.shop.imagePath(filepath.Clean(in.Path), in.Alone)
}

// imagePath: alone, the image is one of its own. A work with no file yet
// takes it whatever it is said to be.
func (w *workshop) imagePath(path string, alone bool) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	whole := path
	if !filepath.IsAbs(whole) {
		whole = filepath.Join(w.from(), whole)
	}
	name, loose := w.folderOf(whole)
	switch {
	case loose || strings.EqualFold(name, serve.MediaFolder):
	case filepath.IsLocal(path): // from the work the run is on, if any
		if w.takes(alone) {
			return whole
		}
	case name == "" || there(filepath.Join(w.root, name)): // a folder there is
		return whole
	}
	return filepath.Join(w.root, serve.MediaFolder, withNumber(filepath.Base(path)))
}

// takes: the work the run is on takes an image. mu is held.
func (w *workshop) takes(alone bool) bool {
	return w.begun != "" && there(w.begun) && (!alone || empty(w.begun))
}

// withNumber is name with a number no other image has: the folder of the
// media is every chat's, and an artifact is known by its path (audit
// 24/12: an image deleted, the next of its name in another chat took its
// place in the first; a hundredth cat was paid and lost).
func withNumber(name string) string {
	ext := filepath.Ext(name)
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return name // SaveNew gives it a free one
	}
	return fmt.Sprintf("%s-%06d%s", strings.TrimSuffix(name, ext), n, ext)
}

// ownNumber is what withNumber and SaveNew add.
var ownNumber = regexp.MustCompile(`-\d{6}(-\d+)?(\.\w+)$`)

// unnumbered is the name asked of the image at path: withNumber's taken
// off, in a folder of the media alone (a date in a name is no number).
func unnumbered(path string) string {
	name := filepath.Base(path)
	if !strings.EqualFold(filepath.Base(filepath.Dir(path)), serve.MediaFolder) {
		return name
	}
	return ownNumber.ReplaceAllString(name, "$2")
}

// imageName is how an image saved is named to the agent: by its whole
// path, as good from any work, when it is not in the one the run is on.
func (c *cli) imageName(path string) string {
	if c.movable() {
		real := pathsec.Real(path)
		dir := filepath.Dir(real)
		inMedia := strings.EqualFold(dir, pathsec.Real(filepath.Join(c.shop.root, serve.MediaFolder)))
		if rel, err := filepath.Rel(pathsec.Real(c.shop.from()), real); err != nil || !filepath.IsLocal(rel) || inMedia {
			return path
		}
	}
	return c.shownName(path)
}

// madeImage is the file of the image from names: there where it says, else
// one the chat made, moved since or named alone. Never another chat's, nor
// a guess between two: an image started from is paid for.
func (c *cli) madeImage(ctx context.Context, from string) (string, error) {
	whole := from
	if !filepath.IsAbs(whole) {
		whole = filepath.Join(c.ws.Start(), whole)
	}
	whole = pathsec.Real(filepath.Clean(whole))
	if there(whole) {
		return from, nil
	}
	asked := from
	from, _, _ = strings.Cut(from, " in «") // as shownName says it
	var named []string
	for _, a := range c.chatImages(ctx) {
		if slices.Contains(a.Before, whole) {
			return a.Path, nil
		}
		if filepath.Base(a.Path) == from || unnumbered(a.Path) == from {
			named = append(named, a.Path)
		}
	}
	switch len(named) {
	case 0:
		return asked, nil
	case 1:
		return named[0], nil
	}
	return "", agent.ToolError(agent.ErrToolInput, "This chat has more than one "+from+". Give the whole path of one in from: "+strings.Join(named, ", "))
}

// chatImages are the images of the run's chat that are still there.
func (c *cli) chatImages(ctx context.Context) []artifact.Artifact {
	store, err := c.artifacts()
	if err != nil || c.runConversation == "" {
		return nil
	}
	list, _ := store.List(ctx, c.runConversation)
	return slices.DeleteFunc(list, func(a artifact.Artifact) bool { return a.Kind != artifact.Image || !there(a.Path) })
}

func there(path string) bool {
	_, err := os.Lstat(path) // #nosec G703 -- only whether it is there: nothing is opened
	return err == nil
}
