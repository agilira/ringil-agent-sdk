// previews.go: the pictures of the Artifacts page's cards
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"image"
	"os"
	"path/filepath"

	"github.com/agilira/go-errors"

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

func (c *cli) cardPicture(ctx context.Context, file serve.ToDraw) (image.Image, error) {
	s := windowOf(file.Kind, 0)
	file.Script, file.Nonce, file.Fonts = cameraScript(s.Ready, nil), rand.Text(), c.fonts
	img, said, err := c.take(ctx, s, file)
	if err == nil && said.broken < 0 {
		err = errors.New(ErrUsage, "not a valid SVG")
	}
	return img, err
}
