// images.go: the agent makes images, with the models that make them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// generateImageTool makes images and keeps them as the user's files.
const generateImageTool = "generate_image"

// imageModel is a model that makes images, and where it is.
type imageModel struct {
	ref   modelRef
	maker agent.ImageMaker
}

// imageModels are the run's models that make images, in order, that
// ringil can reach (Google's, for now), each with its provider's key.
func (c *cli) imageModels(ctx *orpheus.Context, res secrets.Resolver) []imageModel {
	var out []imageModel
	for _, m := range c.capModels(catalog.ImageGen) {
		ep, err := c.conf().endpointNamed(m.provider)
		if err != nil || ep.kind != providerGemini || !c.reachable(ctx, res, ep) {
			continue
		}
		mk, err := gemini.NewImageMaker(c.geminiConfig(ctx, res, ep, m.model))
		if err != nil {
			continue
		}
		out = append(out, imageModel{ref: m, maker: mk})
	}
	return out
}

// imageIn is generate_image's input.
type imageIn struct {
	Prompt string   `json:"prompt" desc:"What to make, in detail: subject, setting, style, light, colours, any text to show in it (quoted). To change an image given in from: what to change."`
	Path   string   `json:"path" desc:"Where to save it, a file path ending in .png (in the work's folder: <folder>/<name>.png); more than one get -2, -3…"`
	Aspect string   `json:"aspect,omitempty" desc:"Shape as width:height: 1:1, 4:5, 9:16 (stories), 16:9 (screens), 3:2, 2:3, 4:3, 3:4, 5:4, 21:9; default the model's"`
	Size   string   `json:"size,omitempty" desc:"1K (default), 2K or 4K: larger costs more"`
	Count  int      `json:"count,omitempty" desc:"How many versions to make, 1-4 (default 1): each is paid"`
	From   []string `json:"from,omitempty" desc:"Images to start from, as paths you can read: to change one, or to keep a subject, a product or a style"`
}

// imageTools is generate_image, when a model the run can reach makes
// images and the agent has files to write in.
func (c *cli) imageTools(ctx *orpheus.Context) []agent.Tool {
	res, err := c.resolver(ctx)
	if err != nil || c.ws == nil {
		return nil
	}
	models := c.imageModels(ctx, res)
	if len(models) == 0 {
		return nil
	}
	return []agent.Tool{agent.NewTool(generateImageTool,
		"Make images (pictures, photos, illustrations, social posts, flyers, logos, product shots) with the image model, and save them as files the user sees in the chat. "+
			"Write a detailed prompt; to change an image, or keep its subject or style, give it in from (in a project, its logo and product images). "+
			"Text to show in it comes only from the user or the project: never invent an address, a phone number, a price, a date or a name for a real business; leave them out instead. "+
			"Each image is paid: make more than one only when versions help the user choose.",
		func(ctx context.Context, in imageIn) (string, error) { return c.makeImages(ctx, models, in) },
		// an edit: under Auto it runs, as making files is the work asked
		// for (asking at each image would make a creative suite unusable);
		// the month's limit is asked about before each (06/12)
		agent.Edits())}
}

// makeImages makes in's images with the first model that can, counts
// what each attempt cost, saves them and keeps them as artifacts.
func (c *cli) makeImages(ctx context.Context, models []imageModel, in imageIn) (string, error) {
	folder, err := c.imageFolder(in.Path)
	if err != nil {
		return "", err
	}
	if err := c.ws.CanSave(ctx, in.Path); err != nil {
		return "", err
	}
	req, err := c.imageRequest(ctx, in)
	if err != nil {
		return "", err
	}
	made, by, err := c.makeWithFirst(ctx, models, req)
	if err != nil {
		return "", err
	}
	saved, err := c.saveImages(ctx, in.Path, made.Images)
	if len(saved) == 0 {
		return "", err
	}
	if folder != "" {
		c.shop.mark(folder)
	}
	// the images saved were paid and are shown: an answer, not an error
	out := madeLine(by, made, saved, c.keepMade(ctx, saved))
	if err != nil {
		out += " The others were not saved: " + describe(err)
	}
	return out, nil
}

// madeLine tells the model what was made and saved: the files saved even
// when the next could not be (they were paid: not to be made again).
func madeLine(by imageModel, made *agent.ImageResult, saved []string, kept bool) string {
	out := "Made " + strconv.Itoa(len(saved)) + " of " + strconv.Itoa(len(made.Images)) + " image(s) with " + by.ref.String() + ", saved as (" + strings.Join(saved, "), (") + ")"
	if kept {
		out += ": they are among the user's artifacts already, shown in the chat (no add_artifact)."
	} else {
		out += "."
	}
	if made.Text != "" {
		out += " The model said: " + made.Text
	}
	return out
}

// imageRequest is in as a request, checked, its images to start from
// read, and the month's budget asked about before it is paid.
func (c *cli) imageRequest(ctx context.Context, in imageIn) (agent.ImageRequest, error) {
	req := agent.ImageRequest{Prompt: in.Prompt, Aspect: in.Aspect, Size: in.Size, Count: in.Count}
	var err error
	if req.References, err = c.references(ctx, in.From); err != nil {
		return req, err
	}
	if err := req.Check(); err != nil {
		return req, agent.ToolError(agent.ErrToolInput, describe(err))
	}
	return req, c.budgetGate()(ctx, agent.ModelCall{})
}

// imageFolder checks where an image goes before it is paid for: an
// image's name; with a workshop, in a work's folder (its name), never
// loose in the working folder.
func (c *cli) imageFolder(path string) (string, error) {
	if !imageExts[strings.ToLower(filepath.Ext(path))] {
		return "", agent.ToolError(agent.ErrToolInput, "Give the image a file path ending in .png, .jpg or .webp.")
	}
	if c.shop == nil {
		return "", nil
	}
	name, loose := c.shop.folderOf(path)
	if loose {
		return "", agent.ToolError(agent.ErrToolInput, "Images are not saved loose in the working folder: call "+newArtifactTool+" for this work's folder and save inside it.")
	}
	return name, nil
}

// imageExts are the names an image is saved under, by its kind.
var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true}

// references reads the images to start from: their number checked
// before any is read.
func (c *cli) references(ctx context.Context, paths []string) ([]agent.Part, error) {
	if len(paths) > agent.MaxImageReferences {
		return nil, agent.ToolError(agent.ErrToolInput, "At most "+strconv.Itoa(agent.MaxImageReferences)+" images to start from.")
	}
	var out []agent.Part
	total := 0
	for _, p := range paths {
		rem := agent.MaxImageReferenceBytes - total
		if rem <= 0 {
			return nil, agent.ToolError(agent.ErrToolInput, "The images to start from are at most 20 MB together: use smaller ones.")
		}
		f, err := c.ws.ReadFile(ctx, p, int64(rem))
		if err != nil {
			return nil, err
		}
		img, err := agent.Image(f.Data)
		if err != nil {
			return nil, agent.ToolError(agent.ErrToolInput, p+" is not an image to start from (JPEG, PNG, GIF or WebP).")
		}
		total += len(f.Data)
		out = append(out, img)
	}
	return out, nil
}

// makeWithFirst asks each model in turn until one makes the images, each
// attempt's cost counted, paid or not; a request that cannot be made as
// asked (or the model refusing it) is not asked of the next.
func (c *cli) makeWithFirst(ctx context.Context, models []imageModel, req agent.ImageRequest) (*agent.ImageResult, imageModel, error) {
	var last error
	for _, m := range models {
		res, err := m.maker.MakeImages(ctx, req)
		if res != nil {
			c.countImages(ctx, m, res)
		}
		if err == nil {
			return res, m, nil
		}
		if errors.HasCode(err, agent.ErrMedia) || ctx.Err() != nil {
			return nil, m, agent.ToolError(agent.ErrToolInput, "No image was made: "+describe(err))
		}
		last = err
	}
	return nil, imageModel{}, agent.ToolError(agent.ErrToolInput, "No image was made: "+describe(last))
}

// countImages puts the images' cost on the month's spend; a model with
// no price is said, as a chat model's is.
func (c *cli) countImages(ctx context.Context, by imageModel, made *agent.ImageResult) {
	u := made.Usage
	if u.Cost == 0 {
		pr, ok := c.priceOf(ctx, by.ref.model)
		if !ok {
			c.unpriced.Store(&by.ref.model)
			return
		}
		u.Cost = pr.Cost(u)
	}
	agent.ToolSpent(ctx, u.Cost)
	if l := c.ledger(); l != nil {
		l.Observe(agent.Event{Kind: agent.EventModel, Usage: u, Model: cmp.Or(made.Model, by.ref.model), Provider: by.ref.provider})
	}
}

// saveImages saves every image as a new file at path (its extension the
// image's own), up to the first that cannot be: the paths saved.
func (c *cli) saveImages(ctx context.Context, path string, images []agent.Part) ([]string, error) {
	var saved []string
	for _, img := range images {
		real, err := c.ws.SaveNew(ctx, withExt(path, img.MIME), img.Data)
		if err != nil {
			return saved, err
		}
		saved = append(saved, real)
	}
	return saved, nil
}

// keepMade adds the images saved to the user's artifacts, as far as
// the run keeps any (one with no conversation keeps none): the files
// are there all the same. true when every one was kept.
func (c *cli) keepMade(ctx context.Context, saved []string) bool {
	store, err := c.artifacts()
	if err != nil {
		return false
	}
	access := artifact.Access{By: "agent", Files: c.madeFile}
	if !c.shared {
		if access.Scope, err = c.artifactScope(); err != nil {
			return false
		}
	}
	all := true
	for _, p := range saved {
		if _, err := artifact.Keep(ctx, store, access, p, ""); err != nil {
			all = false
			if c.log != nil {
				c.log.Warn("image not kept as an artifact", "error", err.Error())
			}
		}
	}
	return all
}

// withExt is path with the extension of an image of mime.
func withExt(path, mime string) string {
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif"}[mime]
	if ext == "" || strings.EqualFold(filepath.Ext(path), ext) || ext == ".jpg" && strings.EqualFold(filepath.Ext(path), ".jpeg") {
		return path
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ext
}
