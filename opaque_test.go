// opaque_test.go: see-through images reach the model on white
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// pngOf is a 4x4 PNG: black in its first pixel, the rest of colour c.
func pngOf(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.SetNRGBA(i%4, i/4, c)
	}
	img.SetNRGBA(0, 0, color.NRGBA{A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 02/12: a logo in black on a clear ground was read as black on black.
func TestSeeThroughImageReachesTheModelOnWhite(t *testing.T) {
	clear := pngOf(t, color.NRGBA{})
	solid := pngOf(t, color.NRGBA{R: 200, G: 10, B: 10, A: 255})
	p := fake.New(fake.Reply("ok"))
	conv := agent.NewConversation()
	in := agent.UserMessage("what is it?", agent.Part{Type: agent.PartImage, MIME: "image/png", Data: clear},
		agent.Part{Type: agent.PartImage, MIME: "image/png", Data: solid})
	if _, err := newAgent(t, agent.Config{Provider: p}).Run(context.Background(), conv, in); err != nil {
		t.Fatal(err)
	}
	sent := p.Requests()[0].Messages[0].Parts
	onWhite(t, sent[1].Data)
	if !bytes.Equal(sent[2].Data, solid) {
		t.Fatal("an opaque image was changed")
	}
	if kept := conv.Messages()[0].Parts[1].Data; !bytes.Equal(kept, clear) {
		t.Fatal("the conversation lost the image as given")
	}
}

// onWhite: the image's clear ground is white, its drawing still black.
func onWhite(t *testing.T, data []byte) {
	t.Helper()
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, a := got.At(1, 1).RGBA(); r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		t.Fatalf("clear ground sent as %v", got.At(1, 1))
	}
	if r, _, _, _ := got.At(0, 0).RGBA(); r != 0 {
		t.Fatal("the drawing was lost")
	}
}
