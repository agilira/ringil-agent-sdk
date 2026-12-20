// video_test.go: videos in messages (C1a)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"strings"
	"testing"
)

// box is an ISO media file's first box: its size, ftyp and brand.
func box(brand string) []byte {
	b := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p'}
	b = append(b, brand...)
	b = append(b, 0, 0, 2, 0)
	return append(b, bytes.Repeat([]byte{0}, 64)...)
}

var (
	mp4Bytes  = box("isom")
	movBytes  = box("qt  ")
	webmBytes = append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm'}, bytes.Repeat([]byte{0}, 64)...)
	mkvBytes  = append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x82, 0x88, 'm', 'a', 't', 'r', 'o', 's', 'k', 'a'}, bytes.Repeat([]byte{0}, 64)...)
)

// A video is told by its bytes: MP4, QuickTime and WebM, the formats both
// OpenRouter and Gemini take; a sound, a picture or a Matroska file in an
// ISO or EBML box is not one, whatever its label says.
func TestCheckVideo(t *testing.T) {
	for mime, data := range map[string][]byte{"video/mp4": mp4Bytes, "video/quicktime": movBytes, "video/webm": webmBytes} {
		if err := CheckVideo(mime, data); err != nil {
			t.Errorf("%s refused: %v", mime, err)
		}
		v, err := Video(data)
		if err != nil || v.Type != PartVideo || v.MIME != mime {
			t.Errorf("Video(%s) = %+v, %v", mime, v, err)
		}
	}
	for name, c := range map[string]struct {
		mime string
		data []byte
	}{
		"label lies":   {"video/webm", mp4Bytes},
		"m4a sound":    {"video/mp4", box("M4A ")},
		"heic picture": {"video/mp4", box("heic")},
		"matroska":     {"video/webm", mkvBytes},
		"an image":     {"video/mp4", pngBytes(t)},
		"empty":        {"video/mp4", nil},
		"too large":    {"video/mp4", append(box("isom"), make([]byte, MaxVideoBytes)...)},
		"other format": {"video/avi", mp4Bytes},
	} {
		if CheckVideo(c.mime, c.data) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := Video(box("M4A ")); err == nil {
		t.Error("a sound taken for a video")
	}
}

// Camera and phone MP4 brands are videos; the bound is exact; a WebM is
// told by its DocType's value, not by "webm" somewhere in its header (an
// audit, 20/12).
func TestVideoTypeEdges(t *testing.T) {
	for _, brand := range []string{"XAVC", "mp71", "M4VP", "M4VH", "iso6", "dash"} {
		if videoType(box(brand)) != "video/mp4" {
			t.Errorf("%q not taken for an MP4", brand)
		}
	}
	full := append(box("isom"), make([]byte, MaxVideoBytes-len(box("isom")))...)
	if CheckVideo("video/mp4", full) != nil || CheckVideo("video/mp4", append(full, 0)) == nil {
		t.Error("the bound is not MaxVideoBytes exactly")
	}
	ebml := func(docType string, size byte) []byte {
		return append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x82, size}, docType...)
	}
	// Matroska with a Void (0xEC) element hiding forged DocType=webm bytes
	// before the real DocType=matroska must be rejected.
	forgedPayload := []byte{0x42, 0x82, 0x84, 'w', 'e', 'b', 'm'}
	voidForged := append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x94, 0xec, 0x87}, forgedPayload...)
	voidForged = append(voidForged, 0x42, 0x82, 0x88)
	voidForged = append(voidForged, "matroska"...)
	// Valid WebM with a Void element pushing DocType past byte 64 (within 256).
	// Header body: 1 (0xEC) + 2 (0x40, 0x46 = 70) + 70 (pad) + 7 (DocType) = 80 = 0x4050.
	voidPad := bytes.Repeat([]byte{0}, 70)
	paddedWebM := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x40, 0x50, 0xec, 0x40, 0x46}
	paddedWebM = append(paddedWebM, voidPad...)
	paddedWebM = append(paddedWebM, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm')
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"webm":                 {ebml("webm", 0x84), "video/webm"},
		"webm trailing nul":    {ebml("webm\x00", 0x85), "video/webm"},
		"webm after void >64B": {paddedWebM, "video/webm"},
		"forged in void":       {voidForged, ""},
		"matroska saying webm": {ebml("matroskawebm", 0x8c), ""},
		"no DocType":           {append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01}, "webm"...), ""},
		"cut DocType":          {ebml("we", 0x84), ""},
		"long size form":       {ebml("webm", 0x04), ""},
		"too short":            {[]byte{0x1a, 0x45, 0xdf}, ""},
	} {
		if got := videoType(c.data); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	late := append(append([]byte{0x1a, 0x45, 0xdf, 0xa3}, make([]byte, 64)...), ebml("webm", 0x84)[4:]...)
	if videoType(late) != "" {
		t.Error("a DocType past the header's first 64 bytes read")
	}
}

// The bound leaves a video, in base64 with its request, under the 20 MB
// Gemini takes inline.
func TestMaxVideoFitsInline(t *testing.T) {
	if base64Len := (MaxVideoBytes + 2) / 3 * 4; base64Len > 19<<20 {
		t.Fatalf("a video of %d bytes is %d in base64", MaxVideoBytes, base64Len)
	}
}

// Models name QuickTime video/mov (OpenRouter's list, Gemini's enum).
func TestModelVideoMIME(t *testing.T) {
	for in, want := range map[string]string{"video/quicktime": "video/mov", "video/mp4": "video/mp4", "video/webm": "video/webm"} {
		if got := ModelVideoMIME(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// A video counts with the images and documents, costs by its size, and
// is noted when no longer shown.
func TestVideosCountAndAreNoted(t *testing.T) {
	v, err := Video(mp4Bytes)
	if err != nil {
		t.Fatal(err)
	}
	msg := UserMessage("look", v)
	if msg.Images() != 1 || attachmentTokens(msg) != videoTokens(mp4Bytes) {
		t.Fatalf("counted %d, %d tokens", msg.Images(), attachmentTokens(msg))
	}
	noted := latestImages([]Message{msg, UserMessage("again", v)}, 1)
	if noted[0].Images() != 0 || !strings.Contains(noted[0].Text(), "image, document or video") {
		t.Fatalf("not noted: %q", noted[0].Text())
	}
}

// A video's tokens grow with it, never below a few hundred: 4 s at
// 720×1280 (1.6 MB) were 4,856 for GLM (20/12).
func TestVideoTokensBySize(t *testing.T) {
	if got := videoTokens(make([]byte, 1_603_563)); got < 4_000 || got > 6_000 {
		t.Fatalf("%d", got)
	}
	if got := videoTokens(make([]byte, 10)); got < 300 {
		t.Fatalf("%d", got)
	}
}

// What a model cannot see is said once, each kind counted.
func TestUnseenNote(t *testing.T) {
	if UnseenNote(0, 0, 0) != "" {
		t.Fatal("a note for nothing")
	}
	if got, want := UnseenNote(2, 1, 3), "[2 images and 1 PDF documents and 3 videos here, which this model cannot see: say so.]"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got, want := UnseenNote(0, 0, 1), "[1 videos here, which this model cannot see: say so.]"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
