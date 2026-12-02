// opaque.go: images with see-through parts, as people see them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"
)

// A PNG with see-through parts is drawn on white before a model reads it:
// a model reads them as black, and a logo in black on a clear ground was
// described as "a black ground with a small white diamond" (02/12). The
// conversation keeps the image as it was given; only what the model is
// sent changes.

// opaqueStore holds, for an agent, the images already looked at, by the
// hash of their bytes: an image is drawn once, however many turns send it
// (nil: it has no see-through parts, or is not drawn). Bounded: the
// oldest go first. Safe for concurrent use: an agent runs many turns.
type opaqueStore struct {
	mu    sync.Mutex
	done  map[[sha256.Size]byte][]byte
	order [][sha256.Size]byte
}

// maxOpaqueKept bounds the images an agent remembers.
const maxOpaqueKept = 256

func newOpaqueStore() *opaqueStore {
	return &opaqueStore{done: map[[sha256.Size]byte][]byte{}}
}

// opaqueImages is msgs with their see-through PNGs made opaque; the
// messages that hold none are the same values.
func (c *opaqueStore) opaqueImages(msgs []Message) []Message {
	var out []Message
	for i, m := range msgs {
		changed, ok := c.opaqueMessage(m)
		if !ok {
			continue
		}
		if out == nil {
			out = append([]Message(nil), msgs...)
		}
		out[i] = changed
	}
	if out == nil {
		return msgs
	}
	return out
}

// opaqueMessage is m with its images made opaque; ok when one changed.
func (c *opaqueStore) opaqueMessage(m Message) (Message, bool) {
	parts, partsChanged := c.opaqueParts(m.Parts)
	var images []Part
	resultChanged := false
	if m.Result != nil {
		images, resultChanged = c.opaqueParts(m.Result.Images)
	}
	if !partsChanged && !resultChanged {
		return m, false
	}
	m.Parts = parts
	if resultChanged {
		res := *m.Result
		res.Images = images
		m.Result = &res
	}
	return m, true
}

// opaqueParts is parts with their images made opaque, copied when one
// changed.
func (c *opaqueStore) opaqueParts(parts []Part) ([]Part, bool) {
	var out []Part
	for i, p := range parts {
		if p.Type != PartImage || p.MIME != "image/png" {
			continue
		}
		data, changed := c.opaque(p.Data)
		if !changed {
			continue
		}
		if out == nil {
			out = append([]Part(nil), parts...)
		}
		out[i].Data = data
	}
	if out == nil {
		return parts, false
	}
	return out, true
}

// opaque is a PNG drawn on white when it has see-through parts; changed
// is false for one that has none, or that cannot be read or redrawn
// within the size an image may have (it is sent as it was).
func (c *opaqueStore) opaque(data []byte) ([]byte, bool) {
	if !mayBeSeeThrough(data) {
		return nil, false
	}
	key := sha256.Sum256(data)
	c.mu.Lock()
	done, ok := c.done[key]
	c.mu.Unlock()
	if ok {
		return done, done != nil
	}
	flat := flatten(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.done[key]; !ok {
		c.done[key] = flat
		c.order = append(c.order, key)
		if len(c.order) > maxOpaqueKept {
			delete(c.done, c.order[0])
			c.order = c.order[1:]
		}
	}
	return flat, flat != nil
}

// mayBeSeeThrough reads a PNG's chunks before its pixels: only one with an
// alpha channel (colour types 4, 6) or a tRNS chunk can see through, so an
// opaque one is never decoded.
func mayBeSeeThrough(data []byte) bool {
	const sig = 8
	if len(data) < sig+8+13 || string(data[12:16]) != "IHDR" {
		return false
	}
	if t := data[sig+8+9]; t == 4 || t == 6 {
		return true
	}
	return hasTRNS(data[sig:])
}

// hasTRNS: a tRNS chunk comes before the pixels.
func hasTRNS(data []byte) bool {
	for i := 0; i+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[i:]))
		kind := string(data[i+4 : i+8])
		switch kind {
		case "tRNS":
			return true
		case "IDAT", "IEND":
			return false
		}
		if n < 0 || n > len(data) {
			return false
		}
		i += 12 + n
	}
	return false
}

// flatten draws a PNG with see-through parts on white; nil when it has
// none, or the result is not an image to send.
func flatten(data []byte) []byte {
	img := seeThrough(data)
	if img == nil {
		return nil
	}
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, b, img, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil || buf.Len() > MaxImageBytes {
		return nil
	}
	return buf.Bytes()
}

// seeThrough is the PNG decoded when it has see-through pixels and is of
// a size to draw; nil otherwise.
func seeThrough(data []byte) image.Image {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxFlattenPixels {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		return nil
	}
	return img
}

// maxFlattenPixels bounds the image drawn (a PNG of a few KiB may claim
// a huge size): beyond it, it is sent as it is.
// Providers scale an image far below it anyway (audit 02/12: 40 Mpx cost
// 1.7 s and 660 MB for each request).
const maxFlattenPixels = 8 << 20
