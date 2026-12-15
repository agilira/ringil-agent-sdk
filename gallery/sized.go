// sized.go: a picture at another size, in another format
//
// A picture made at 4K, put in a site, weighs megabytes (15/12, Antonio):
// the gallery gives it at a size, its long side that long and the rest
// in proportion (never larger than it is), in its own format or as a
// WebP. Each copy is made the first time it is asked and kept
// beside the small copies, gone with its item.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	stderrors "errors"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/agilira/go-errors"
	"github.com/gen2brain/webp"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// Sizes are a picture's sizes by name: the long side, in pixels, as the
// phones give theirs; original its own.
var Sizes = map[string]int{"small": 800, "medium": 1600, "large": 2560, "original": 0}

const (
	// sizedVersion names the way the copies are made, in their names: a
	// copy made another way is never one kept from before.
	sizedVersion = "1"
	sizedQuality = 85
	webpType     = "image/webp"
)

// exts are the file extensions of the pictures' types made here.
var exts = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", webpType: ".webp"}

// Ext is the file extension of a picture's type made here; "" for
// another.
func Ext(mediaType string) string { return exts[mediaType] }

// Sized opens the item's picture at size (Sizes), in its own format or
// as a WebP (the one a site wants: the lightest), made now if it is not
// yet, and says its media type. False where the item's own file is the
// one: at its own size (a size as large as it, or larger) in its own
// format, or not a picture read here (a GIF: its frames; an SVG). The
// caller closes the file.
func (l *Local) Sized(ctx context.Context, it Item, size string, webp bool) (*os.File, string, bool, error) {
	side, kind, own, err := sizedAs(it, size, webp)
	if err != nil || own {
		return nil, "", false, err
	}
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, "", false, errors.Wrap(err, ErrIO, "cannot open the gallery")
	}
	defer closeRoot(root)
	if f, err := openSized(root, it, side, kind); err != nil || f != nil {
		return f, kind, f != nil, err
	}
	key := it.ID + "/" + strconv.Itoa(side) + "/" + kind
	if err := l.sized.made(ctx, key, func() error { return makeSized(root, it, side, kind) }); err != nil {
		return nil, "", false, err
	}
	f, err := openSized(root, it, side, kind)
	if err == nil && f == nil {
		err = errors.New(ErrIO, "the copy is gone") // removed meanwhile
	}
	return f, kind, f != nil, err
}

// sizedAs is the long side (0 its own) and the media type the item is
// asked at; own where its own file is the one.
func sizedAs(it Item, size string, webp bool) (side int, kind string, own bool, err error) {
	side, ok := Sizes[size]
	if !ok {
		return 0, "", false, refuse("size is small, medium, large or original")
	}
	if !sizable(it) {
		return 0, "", true, nil
	}
	if side >= max(it.Width, it.Height) {
		side = 0
	}
	kind = it.MediaType
	if webp {
		kind = webpType
	}
	return side, kind, side == 0 && kind == it.MediaType, nil
}

// sizable: a picture read here, within the bound of those decoded.
func sizable(it Item) bool {
	if exts[it.MediaType] == "" {
		return false
	}
	return it.Kind == artifact.Image && it.Width > 0 && it.Height > 0 &&
		int64(it.Width)*int64(it.Height) <= maxThumbPixels
}

// sizedOf is the item's copy at side (0 its own) as kind, within the
// directory.
func sizedOf(it Item, side int, kind string) string {
	return filepath.Join(thumbsDir, it.ID+".s"+strconv.Itoa(side)+".v"+sizedVersion+exts[kind])
}

// sizedNames are every name the item's sized copies may have.
func sizedNames(it Item) []string {
	var out []string
	for _, side := range Sizes {
		for _, kind := range []string{it.MediaType, webpType} {
			if exts[kind] != "" {
				out = append(out, sizedOf(it, side, kind))
			}
		}
	}
	return out
}

// openSized opens the item's copy at side as kind; none (nil) where it
// is not made yet.
func openSized(root *os.Root, it Item, side int, kind string) (*os.File, error) {
	f, err := atomicfile.OpenRegular(root, sizedOf(it, side, kind))
	if err == nil {
		return f, nil
	}
	if stderrors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return nil, errors.Wrap(err, ErrIO, "cannot read the copy")
}

// makeSized makes the item's copy at side (0 its own) as kind: shrunk as
// it is stored, then turned upright (the turn moves fewer pixels).
func makeSized(root *os.Root, it Item, side int, kind string) error {
	src, o, err := readPicture(root, it, func(int, int) bool { return true })
	if err != nil {
		return err
	}
	if side > 0 {
		w, h := src.Rect.Dx(), src.Rect.Dy()
		long := max(w, h)
		src = shrink(src, max(1, w*side/long), max(1, h*side/long))
	}
	data, err := encodeAs(upright(src, o), kind)
	if err != nil {
		return err
	}
	if err := root.MkdirAll(thumbsDir, 0o700); err != nil {
		return errors.Wrap(err, ErrIO, "cannot keep the copy")
	}
	if err := atomicfile.Write(root, sizedOf(it, side, kind), data); err != nil {
		return errors.Wrap(err, ErrIO, "cannot keep the copy")
	}
	return nil
}

// encodeAs encodes m as kind: its own format (a JPEG's is opaque), or a
// WebP.
func encodeAs(m *image.NRGBA, kind string) ([]byte, error) {
	var b bytes.Buffer
	var err error
	switch kind {
	case "image/jpeg":
		err = jpeg.Encode(&b, m, &jpeg.Options{Quality: sizedQuality})
	case webpType:
		err = webp.Encode(&b, m, webp.Options{Quality: sizedQuality, Method: webp.DefaultMethod})
	default:
		err = png.Encode(&b, m)
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrIO, "cannot make the copy")
	}
	return b.Bytes(), nil
}
