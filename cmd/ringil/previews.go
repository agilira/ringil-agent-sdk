// previews.go: the pictures of the Artifacts page's cards
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"image"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// cardPictures draws a file for its card, with the window's browser, and
// says where the pictures are kept; none where nothing draws a page.
func (c *cli) cardPictures() (draw func(context.Context, serve.ToDraw) (image.Image, error), dir string) {
	cache, err := os.UserCacheDir()
	if c.camera == nil || err != nil {
		return nil, ""
	}
	return c.cardPicture, filepath.Join(cache, "ringil", "previews")
}

// cardWidth and cardHeight are the window a document is read in for its
// card (app/src/cardpage.css).
const cardWidth, cardHeight = 640, 480

// cardReader is the app's reader, built with it (app/vite.card.config.ts).
func (c *cli) cardReader() (r serve.Reader, err error) {
	if c.embeddedApp == nil {
		return r, errors.New(ErrUsage, "no app in this program")
	}
	if r.Script, err = fs.ReadFile(c.embeddedApp, "card/card.js"); err == nil {
		r.Style, err = fs.ReadFile(c.embeddedApp, "card/card.css")
	}
	return r, err
}

func (c *cli) cardPicture(ctx context.Context, file serve.ToDraw) (image.Image, error) {
	s := windowOf(file.Kind, 0)
	switch file.Kind {
	case artifact.PDF:
		return document.FirstPage(bytes.NewReader(file.Data), int64(len(file.Data)), cardWidth, 4*cardWidth, document.Limits{})
	case artifact.Markdown, artifact.Code, artifact.Text:
		reader, err := c.cardReader()
		if err != nil {
			return nil, err
		}
		file.Reader, s.Width, s.Height = reader, cardWidth, cardHeight
	}
	file.Script, file.Nonce, file.Fonts = cameraScript(s.Ready, nil), rand.Text(), c.fonts
	img, said, err := c.take(ctx, s, file)
	if err == nil && said.broken < 0 {
		err = errors.New(ErrUsage, "not a valid SVG")
	}
	if err == nil && said.fontless && file.Kind == artifact.Markdown {
		err = errors.New(ErrUsage, "its typefaces cannot be had now") // kept, it would stay so (audit 28/12)
	}
	return img, err
}
