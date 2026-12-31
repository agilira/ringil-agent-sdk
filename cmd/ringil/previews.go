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
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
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

// officeFolder is where the library Office files are shown with is, ""
// while it is not installed.
func (c *cli) officeFolder() string {
	if c.components == nil {
		return ""
	}
	main, err := c.components.exe(context.Background(), "office", false)
	if err != nil || main == "" {
		return ""
	}
	return filepath.Dir(main)
}

// cardWidth and cardHeight are the window a document is read in for its
// card (app/src/cardpage.css).
const cardWidth, cardHeight = 640, 480

// cardReader is the app's reader, built with it (app/vite.card.config.ts).
func (c *cli) cardReader() (r serve.Reader, err error) {
	if c.embeddedApp == nil {
		return r, errors.New(clierr.Usage, "no app in this program")
	}
	if r.Script, err = fs.ReadFile(c.embeddedApp, "card/card.js"); err == nil {
		r.Style, err = fs.ReadFile(c.embeddedApp, "card/card.css")
	}
	return r, err
}

// cardWindow is the window file is drawn in for its card, given what
// draws it.
func (c *cli) cardWindow(file *serve.ToDraw) (s camera.Shot, err error) {
	s = camera.WindowOf(file.Kind, 0)
	switch file.Kind {
	case artifact.Markdown, artifact.Code, artifact.Text:
		s.Width, s.Height = cardWidth, cardHeight
		file.Reader, err = c.cardReader()
	case artifact.Office:
		if c.officeFolder() == "" {
			err = errors.New(clierr.Usage, "the library that draws it is not installed yet")
		}
	}
	return s, err
}

func (c *cli) cardPicture(ctx context.Context, file serve.ToDraw) (image.Image, error) {
	if file.Kind == artifact.PDF {
		return document.FirstPage(bytes.NewReader(file.Data), int64(len(file.Data)), cardWidth, 4*cardWidth, document.Limits{})
	}
	s, err := c.cardWindow(&file)
	if err != nil {
		return nil, err
	}
	file.Script, file.Nonce, file.Fonts = camera.Script(s.Ready, nil), rand.Text(), c.fonts
	img, said, err := camera.Take(ctx, c.camera, c.officeFolder, s, file)
	if err == nil && said.Broken < 0 {
		err = errors.New(clierr.Usage, "not a valid SVG")
	}
	if err == nil && said.Fontless && file.Kind == artifact.Markdown {
		err = errors.New(clierr.Usage, "its typefaces cannot be had now") // kept, it would stay so (audit 28/12)
	}
	return img, err
}
