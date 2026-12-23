// media.go: making images (and, later, video and sound) for a person
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// ImageMaker makes images from words, and from images it is given (to
// change, or to take after). Implementations: provider/gemini (Nano
// Banana), provider/replicate, and any provider whose models make images.
// It is not a Provider: the agent reaches it through a tool, never as its
// model.
type ImageMaker interface {
	// MakeImages makes the images req asks for. With an error the result,
	// when not nil, carries what was paid all the same (its Usage) and
	// the model's words (a refusal's reason).
	MakeImages(ctx context.Context, req ImageRequest) (*ImageResult, error)
	// Model names the model that makes them.
	Model() string
}

// ImageRequest asks for images.
type ImageRequest struct {
	// Prompt says what to make, or what to change in References.
	Prompt string
	// References are images to start from: to change, or to take a
	// subject or a style after.
	References []Part
	// Aspect is the shape, as width:height (one of ImageAspects); "" the
	// model's own.
	Aspect string
	// Size is the detail, "1K", "2K" or "4K"; "" the model's own.
	Size string
	// Count is how many to make, at most MaxImageCount; 0 is one.
	Count int
}

// ImageResult is what an ImageMaker made.
type ImageResult struct {
	// Images are the images made, parts of type PartImage.
	Images []Part
	// Text is what the model said with them, if anything.
	Text  string
	Usage Usage
	// Model is the model that made them, as its provider names it.
	Model string
}

// Bounds of an ImageRequest.
const (
	MaxImageCount      = 4
	MaxImagePrompt     = 8000 // characters
	MaxImageReferences = 8
	// MaxImageReferenceBytes bounds the images to start from together:
	// they travel inline, and providers take about 20 MB.
	MaxImageReferenceBytes = 20 << 20
)

// ImageAspects are the shapes an ImageRequest may ask for: the common
// ones every image model takes, or most.
var ImageAspects = []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"}

// ImageSizes are the sizes an ImageRequest may ask for.
var ImageSizes = []string{"1K", "2K", "4K"}

// ErrMedia marks a request for media that cannot be made as asked.
const ErrMedia errors.ErrorCode = "MEDIA_REQUEST"

// Check says what is wrong with r, nil for nothing.
func (r ImageRequest) Check() error {
	switch {
	case strings.TrimSpace(r.Prompt) == "" || utf8.RuneCountInString(r.Prompt) > MaxImagePrompt:
		return errors.New(ErrMedia, "an image needs a description of 1 to 8000 characters")
	case r.Count < 0 || r.Count > MaxImageCount:
		return errors.New(ErrMedia, "at most 4 images at once")
	case r.Aspect != "" && !slices.Contains(ImageAspects, r.Aspect):
		return errors.New(ErrMedia, "the shape is one of "+strings.Join(ImageAspects, ", "))
	case r.Size != "" && !slices.Contains(ImageSizes, r.Size):
		return errors.New(ErrMedia, "the size is 1K, 2K or 4K")
	}
	return checkReferences(r.References)
}

// checkReferences: at most MaxImageReferences images, each an image.
func checkReferences(refs []Part) error {
	if len(refs) > MaxImageReferences {
		return errors.New(ErrMedia, "at most 8 images to start from")
	}
	total := 0
	for _, p := range refs {
		if p.Type != PartImage || len(p.Data) == 0 {
			return errors.New(ErrMedia, "the images to start from are images")
		}
		total += len(p.Data)
	}
	if total > MaxImageReferenceBytes {
		return errors.New(ErrMedia, "the images to start from are at most 20 MB together: use smaller ones")
	}
	return nil
}

// Images is how many r asks for: at least one.
func (r ImageRequest) Images() int { return max(r.Count, 1) }
