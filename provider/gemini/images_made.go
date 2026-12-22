// images_made.go: Gemini making images (its image models, Nano Banana)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/httpcall"
)

// Bounds of an image's making: how long one may take, and its reply (a
// 4K image, in base64, with the model's words).
var imageTimeout = 3 * time.Minute

const maxImageReply = 64 << 20

type imageMaker struct {
	*client
}

// NewImageMaker returns an ImageMaker for cfg.Model, one of Google's
// image models (gemini-nano-banana-2.1, gemini-3-pro-image...), through
// the Interactions API.
func NewImageMaker(cfg Config) (agent.ImageMaker, error) {
	c, err := newClient(cfg, "google", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	return &imageMaker{c}, nil
}

// Model implements [agent.ImageMaker].
func (m *imageMaker) Model() string { return m.cfg.Model }

// MakeImages implements [agent.ImageMaker]. One call makes one image:
// for more, as many calls at once (the API takes no count).
func (m *imageMaker) MakeImages(ctx context.Context, req agent.ImageRequest) (*agent.ImageResult, error) {
	if err := req.Check(); err != nil {
		return nil, err
	}
	body, err := m.imageBody(req)
	if err != nil {
		return nil, err
	}
	made := make([]imageCall, req.Images())
	var wg sync.WaitGroup
	for i := range made {
		wg.Go(func() { made[i] = m.makeOne(ctx, body) })
	}
	wg.Wait()
	return gathered(m.cfg.Model, made)
}

// gathered is the calls' images, words and cost together. With no image
// the cost paid comes back with the error: a reply with none, the model
// refusing, is ErrMedia with its words (another model is not asked).
func gathered(model string, made []imageCall) (*agent.ImageResult, error) {
	out := &agent.ImageResult{Model: model}
	var first error
	for _, c := range made {
		out.Usage = out.Usage.Add(c.usage)
		if c.err != nil {
			first = cmpErr(first, c.err)
			continue
		}
		out.Images = append(out.Images, c.images...)
		if out.Text == "" {
			out.Text = c.text
		}
	}
	switch {
	case len(out.Images) > 0:
		return out, nil // some made: those, and their cost
	case first != nil:
		return out, first
	}
	return out, errors.New(agent.ErrMedia, strings.TrimSpace("the model made no image. "+out.Text))
}

// imageCall is what one call made.
type imageCall struct {
	images []agent.Part
	text   string
	usage  agent.Usage
	err    error
}

// imageBody is the request of one image, encoded once for every call:
// the images to start from, then the words.
func (m *imageMaker) imageBody(req agent.ImageRequest) ([]byte, error) {
	content := make([]block, 0, len(req.References)+1)
	for _, p := range req.References {
		content = append(content, block{Type: blockImage, MIMEType: p.MIME, Data: base64.StdEncoding.EncodeToString(p.Data)})
	}
	content = append(content, block{Type: blockText, Text: req.Prompt})
	body, err := json.Marshal(wireRequest{
		Model:          m.cfg.Model,
		Input:          []step{{Type: stepUser, Content: content}},
		ResponseFormat: &responseFormat{Type: blockImage, AspectRatio: req.Aspect, ImageSize: req.Size},
	})
	if err != nil {
		return nil, errors.Wrap(err, agent.ErrProviderInput, "request does not encode")
	}
	return body, nil
}

// makeOne is one call: one image, its words and its cost.
func (m *imageMaker) makeOne(ctx context.Context, body []byte) imageCall {
	ctx, cancel := httpcall.WithTimeout(ctx, imageTimeout)
	defer cancel()
	resp, err := m.post(ctx, "/interactions", body, nil)
	if err != nil {
		return imageCall{err: err}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageReply+1))
	if cerr := httpcall.CloseError(resp); err == nil {
		err = cerr
	}
	if err != nil {
		return imageCall{err: httpcall.NetworkError(ctx, err)}
	}
	return imagesIn(data)
}

// imagesIn are the images, the words and the usage of a completed
// interaction.
func imagesIn(data []byte) imageCall {
	var reply struct {
		Status string     `json:"status"`
		Steps  []step     `json:"steps"`
		Usage  *wireUsage `json:"usage"`
	}
	if len(data) > maxImageReply || json.Unmarshal(data, &reply) != nil {
		return imageCall{err: errors.New(agent.ErrProviderResponse, "the reply is not a completed interaction")}
	}
	var out imageCall
	if reply.Usage != nil {
		out.usage = decodeUsage(*reply.Usage)
	}
	if reply.Status != "completed" {
		out.err = errors.New(agent.ErrProviderResponse, "the reply is not a completed interaction")
		return out
	}
	var text strings.Builder
	for _, s := range reply.Steps {
		if s.Type == stepOutput {
			out.images = append(out.images, readOutput(s.Content, &text)...)
		}
	}
	out.text = strings.TrimSpace(text.String())
	// the last image is the one made: a model that thinks may show one
	// on the way
	if len(out.images) > 1 {
		out.images = out.images[len(out.images)-1:]
	}
	return out
}

// readOutput is the images of an answer's blocks; its words go to text.
func readOutput(blocks []block, text *strings.Builder) []agent.Part {
	var out []agent.Part
	for _, b := range blocks {
		switch b.Type {
		case blockText:
			text.WriteString(b.Text)
		case blockImage:
			if p, ok := imagePart(b); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

// imagePart is an image block as a part, its type from its bytes.
func imagePart(b block) (agent.Part, bool) {
	data, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil || len(data) == 0 {
		return agent.Part{}, false
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") {
		return agent.Part{}, false
	}
	return agent.Part{Type: agent.PartImage, MIME: mime, Data: data}, true
}

// cmpErr is the first error of a and b.
func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
