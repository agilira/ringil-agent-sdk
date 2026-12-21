// registry_attach_test.go: a tool's attachments, bounded
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"testing"
)

func TestToolAttachmentsBounded(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	var many []Part
	for range 50 {
		many = append(many, Part{Type: PartImage, MIME: "image/png", Data: png})
	}
	if got := checkedImages(many); len(got) != maxToolAttachments {
		t.Fatalf("%d kept", len(got))
	}
	big := Part{Type: PartDocument, MIME: "application/pdf", Data: append([]byte("%PDF-1.4"), bytes.Repeat([]byte(" "), 15<<20)...)}
	if got := checkedImages([]Part{big, big}); len(got) != 1 {
		t.Fatalf("%d large PDFs kept", len(got))
	}
}

// A tool's video is kept, as a model that watches takes it; one whose
// bytes are not the video its label says is dropped.
func TestToolAttachmentsVideo(t *testing.T) {
	got := checkedImages([]Part{
		{Type: PartVideo, MIME: "video/mp4", Data: mp4Bytes},
		{Type: PartVideo, MIME: "video/webm", Data: mp4Bytes},
		{Type: PartVideo, MIME: "video/mp4", Data: []byte("not a video")},
	})
	if len(got) != 1 || got[0].Type != PartVideo || got[0].MIME != "video/mp4" {
		t.Fatalf("%+v", got)
	}
}

// A tool's sound is kept when a model API takes it; one that is not a
// sound, left out.
func TestToolAttachmentsAudio(t *testing.T) {
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 16)...)
	got := checkedImages([]Part{
		{Type: PartAudio, MIME: "audio/mpeg", Data: mp3},
		{Type: PartAudio, MIME: "audio/mpeg", Data: []byte("<html>")},
	})
	if len(got) != 1 || got[0].Type != PartAudio {
		t.Fatalf("%+v", got)
	}
}
