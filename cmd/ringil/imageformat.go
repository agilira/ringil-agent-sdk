package main

import (
	"bytes"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"

	agent "github.com/agilira/ringil-agent-sdk"
)

// encoders write an image in the kind its file is named for: the ones
// the standard library writes (a .webp asked is named as it came).
var encoders = map[string]func(*bytes.Buffer, image.Image) error{
	".png":  func(b *bytes.Buffer, m image.Image) error { return png.Encode(b, m) },
	".jpg":  func(b *bytes.Buffer, m image.Image) error { return jpeg.Encode(b, m, &jpeg.Options{Quality: 92}) },
	".jpeg": func(b *bytes.Buffer, m image.Image) error { return jpeg.Encode(b, m, &jpeg.Options{Quality: 92}) },
	".gif":  func(b *bytes.Buffer, m image.Image) error { return gif.Encode(b, m, nil) },
}

// asAsked is img as a file at path: in the kind path names, converted
// when the model made another (11/12: a .png asked was saved as .jpg,
// and the agent had to excuse it). One that cannot be converted keeps
// its kind, path its extension.
func asAsked(path string, img agent.Part) (string, []byte) {
	ext := strings.ToLower(filepath.Ext(path))
	if withExt(path, img.MIME) == path {
		return path, img.Data
	}
	encode, ok := encoders[ext]
	if !ok {
		return withExt(path, img.MIME), img.Data
	}
	m, _, err := image.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return withExt(path, img.MIME), img.Data
	}
	var b bytes.Buffer
	if encode(&b, m) != nil {
		return withExt(path, img.MIME), img.Data
	}
	return path, b.Bytes()
}
