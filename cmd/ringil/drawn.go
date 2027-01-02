// drawn.go: the agent sees the pages and the drawings it makes
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"path/filepath"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// drawnPages is how many pages, slides or sheets of an Office file the
// agent is shown, one under the other.
const drawnPages = 6

type drawnIn struct {
	Width int `json:"width,omitempty" desc:"Of a page or an SVG, how wide to draw it, in pixels: 1280 when not given, 390 for a phone. It is always given whole, as tall as it is" min:"16" max:"2560"`
}

// drawnDesc is what view_media says of pages, where they can be drawn.
const drawnDesc = " A web page (HTML), an SVG or an email is drawn for you as the user sees it: look at one you made or changed before you say it is done, and never look for a program that would draw it. A page has any family of Google Fonts it asks for by its usual <link>, and nothing else from the web; draw its icons as inline SVG." +
	" A Word, Excel or PowerPoint file (.docx, .xlsx, .pptx) is drawn too, its first six pages, slides or sheets one under the other (of a sheet, its top): look at one you made before you say it is done."

// drawable says why a file name, of kind and size bytes, cannot be drawn here, if so.
func (c *cli) drawable(name, kind string, size int) error {
	if c.camera == nil {
		return agent.ToolError(agent.ErrToolInput, name+" cannot be drawn here: only the Ringil app draws pages. Read it with read_file, and do not look for a program that draws it.")
	}
	if kind == artifact.Office && c.officeFolder() == "" {
		return agent.ToolError(agent.ErrToolInput, name+" cannot be drawn yet: Office Viewer, which draws it, is not installed (Settings, Extensions). Its text is read with read_document.")
	}
	if kind == artifact.Office && size > serve.MaxOffice {
		return agent.ToolError(agent.ErrToolInput, name+" is too large to be drawn here. Read its text with read_document.")
	}
	return nil
}

// drawn is the page or the drawing at path, of kind, as it looks.
func (c *cli) drawn(ctx context.Context, path, kind string, data []byte, in viewIn, steps ...camera.Step) (agent.ToolOutput, error) {
	name := filepath.Base(path)
	if err := c.drawable(name, kind, len(data)); err != nil {
		return agent.ToolOutput{}, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return agent.ToolOutput{Content: name + " is empty: there is nothing to draw."}, nil
	}
	s := camera.WindowOf(kind, in.Width)
	file := c.toDraw(ctx, path, kind, data)
	file.Pages = drawnPages
	file.Script, file.Nonce = camera.Script(s.Ready, steps), rand.Text()
	img, said, err := camera.TakeWhole(ctx, c.camera, c.officeFolder, &s, file)
	if err != nil {
		if ctx.Err() != nil {
			return agent.ToolOutput{}, ctx.Err()
		}
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, name+" could not be drawn: "+plainly(err))
	}
	if kind == artifact.Office && serve.Blank(img) {
		return agent.ToolOutput{}, agent.ToolError(agent.ErrToolInput, name+" drew nothing: it is empty, damaged, or too long to be drawn here. Read its text with read_document before you say which.")
	}
	out, err := camera.Shown(name, steps, s, said, img, max(in.Part, 1))
	if err == nil {
		out.Content += wrongFonts(file)
		out.Shows = fmt.Sprintf("%s %d %d %s", path, s.Width, max(in.Part, 1), saidJSON(steps)) // after other steps it is another look
	}
	return out, err
}
