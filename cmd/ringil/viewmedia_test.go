// viewmedia_test.go: the agent looks at a picture or a video
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// written is data written at name in dir, its path.
func written(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// testMP4 is the head of an MP4, as its bytes tell it.
var testMP4 = append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0}, make([]byte, 64)...)

// viewed is view_media on data written at name, its failure the test's.
func viewed(t *testing.T, c *cli, dir, name string, data []byte, watches bool) agent.ToolOutput {
	t.Helper()
	out, err := c.viewMedia(context.Background(), viewIn{Path: written(t, dir, name, data)}, seeing{images: true, videos: watches})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// shownAs says out shows one part, of type kind and MIME mime.
func shownAs(out agent.ToolOutput, kind agent.PartType, mime string) bool {
	return len(out.Images) == 1 && out.Images[0].Type == kind && out.Images[0].MIME == mime
}

// A phone's photo is shown at picture.ModelSide, its size as stored and
// as shown said.
func TestViewMediaPicture(t *testing.T) {
	c, work := showingCli(t)
	out := viewed(t, c, work, "foto.jpg", jpegBytes(t, 4000, 3000), false)
	if !shownAs(out, agent.PartImage, "image/jpeg") {
		t.Fatalf("%+v", out.Images)
	}
	if size, _, err := image.DecodeConfig(bytes.NewReader(out.Images[0].Data)); err != nil || size.Width != picture.ModelSide {
		t.Fatalf("%+v %v", size, err)
	}
	if want := "foto.jpg: a picture of 4000x3000 pixels, shown to you below at 1600x1200."; out.Content != want {
		t.Fatalf("%q", out.Content)
	}
}

// A small picture is shown at its size, a PNG as a PNG.
func TestViewMediaSmallPicture(t *testing.T) {
	c, work := showingCli(t)
	var small bytes.Buffer
	if err := png.Encode(&small, image.NewNRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	out := viewed(t, c, work, "logo.png", small.Bytes(), false)
	if out.Content != "logo.png: a picture of 40x30 pixels, shown to you below." || !shownAs(out, agent.PartImage, "image/png") {
		t.Fatalf("%q %+v", out.Content, out.Images)
	}
}

// A video is shown to a model that watches, within the inline bound; to
// one that does not, or past the bound, said, with no part.
func TestViewMediaVideo(t *testing.T) {
	c, work := showingCli(t)
	big := append(append([]byte{}, testMP4...), make([]byte, agent.MaxVideoBytes)...)
	for _, v := range []struct {
		name    string
		data    []byte
		watches bool
		shown   bool
		says    string
	}{
		{"clip.mp4", testMP4, true, true, "shown to you below"},
		{"clip.mp4", testMP4, false, false, "does not watch videos"},
		{"lungo.mp4", big, true, false, "too large"},
	} {
		out := viewed(t, c, work, v.name, v.data, v.watches)
		if shownAs(out, agent.PartVideo, "video/mp4") != v.shown || (!v.shown && len(out.Images) != 0) || !strings.Contains(out.Content, v.says) {
			t.Errorf("%s watches=%v: %q, %d parts", v.name, v.watches, out.Content, len(out.Images))
		}
	}
}

// A text, a damaged picture, a file out of the agent's places: refused,
// as the tools say a failure.
func TestViewMediaRefused(t *testing.T) {
	c, work := showingCli(t)
	cut := jpegBytes(t, 400, 300)
	for name, p := range map[string]string{
		"text":    written(t, work, "note.txt", []byte("ciao")),
		"damaged": written(t, work, "rotta.jpg", cut[:len(cut)/3]),
		"outside": written(t, t.TempDir(), "altrove.jpg", jpegBytes(t, 10, 10)),
	} {
		if _, err := c.viewMedia(context.Background(), viewIn{Path: p}, seeing{images: true, videos: true}); err == nil {
			t.Errorf("%s: shown", name)
		} else if name != "outside" && !errors.HasCode(err, agent.ErrToolInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// view_media is a tool of a run whose models see pictures, with files
// open; none else.
func TestViewToolOnlyWhereSeen(t *testing.T) {
	c, _ := showingCli(t)
	if got := c.viewToolFor(context.Background(), seeing{}); got != nil {
		t.Fatal("given to a model that sees no picture")
	}
	if got := c.viewToolFor(context.Background(), seeing{images: true}); len(got) != 1 || got[0].Spec().Name != viewMediaTool || !got[0].Spec().Annotations.ReadOnly {
		t.Fatalf("%v", got)
	}
	if got := c.viewToolFor(context.Background(), seeing{audio: true}); len(got) != 1 {
		t.Fatalf("not given to a model that hears: %v", got)
	}
	c.ws = nil
	if got := c.viewToolFor(context.Background(), seeing{images: true}); got != nil {
		t.Fatal("given with no files open")
	}
}

// contextPicture is the open work given a picture in its context, its
// copy's path.
func contextPicture(t *testing.T) (*cli, string) {
	t.Helper()
	c, a := openDoc(t, "# Volantino\n")
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.SetDetails(context.Background(), a.ID, "", nil, []artifact.NewContext{
		{Name: "logo.jpg", Data: jpegBytes(t, 40, 30), MediaType: "image/jpeg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	copyPath, err := store.ContextCopy(d.Context[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return c, copyPath
}

// 21/12: a picture of the open work's context is named with its copy, to
// look at with view_media; to a model that sees none, said so, with no
// path.
func TestTheContextsPictureIsNamed(t *testing.T) {
	c, copyPath := contextPicture(t)
	saysAll(t, openText(c, seeing{images: true}), []string{`"logo.jpg" (a picture, image/jpeg, `, copyPath, "look at it with view_media"}, []string{"its text"})
	saysAll(t, openText(c, seeing{}), []string{`"logo.jpg" (a picture`, "does not see pictures"}, []string{copyPath, "view_media"})
}

// The copy is a file view_media reads, while its work is open alone.
func TestTheContextsPictureIsLookedAt(t *testing.T) {
	c, copyPath := contextPicture(t)
	got, _ := c.contextFiles()
	if len(got) != 1 || got[0] != copyPath {
		t.Fatalf("%q, want %q", got, copyPath)
	}
	ws, err := files.New(files.Config{Dirs: []string{t.TempDir()}, Own: c.ownDirs(), OwnRead: got})
	if err != nil {
		t.Fatal(err)
	}
	c.ws = ws
	out, err := c.viewMedia(context.Background(), viewIn{Path: copyPath}, seeing{images: true})
	if err != nil || !shownAs(out, agent.PartImage, "image/jpeg") || !strings.Contains(out.Content, ": a picture of 40x30") {
		t.Fatalf("%+v %v", out.Content, err)
	}
	c.open = serve.Open{}
	if got, _ := c.contextFiles(); got != nil {
		t.Fatalf("with nothing open: %q", got)
	}
}

// sparse is a file at name in dir of size bytes, none taken on disk.
func sparse(t *testing.T, dir, name string, size int64) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	return p
}

// A file past maxViewed, or a video past the inline bound, is said too
// large by its size alone, never read: read, these zeros would be no
// picture and no video (audit 21/12).
func TestViewMediaTooLargeUnread(t *testing.T) {
	c, work := showingCli(t)
	for _, f := range []struct {
		name string
		size int64
		says string
	}{
		{"film.mkv", maxViewed + 1, "over 64 MiB"},
		{"clip.MOV", agent.MaxVideoBytes + 1, "a video (13.0 MiB), too large to be shown to you"},
		{"lunga.flac", agent.MaxAudioBytes + 1, "a sound (13.0 MiB), too large to be given to you"},
	} {
		out, err := c.viewMedia(context.Background(), viewIn{Path: sparse(t, work, f.name, f.size)}, seeing{images: true, videos: true, audio: true})
		if err != nil || len(out.Images) != 0 || !strings.Contains(out.Content, f.says) {
			t.Errorf("%s: %q %v", f.name, out.Content, err)
		}
	}
}

// Regression: EXIF-rotated JPEGs report their upright dimensions, and
// unsupported video formats (.mkv) over 13 MiB report unsupported format
// rather than "over 13 MiB".
func TestViewMediaEXIFAndUnsupportedVideo(t *testing.T) {
	c, work := showingCli(t)
	raw := jpegBytes(t, 40, 20)
	bo := binary.LittleEndian
	tiff := []byte{'I', 'I', 42, 0}
	tiff = bo.AppendUint32(tiff, 8)
	tiff = bo.AppendUint16(tiff, 1)
	tiff = bo.AppendUint16(tiff, 0x0112)
	tiff = bo.AppendUint16(tiff, 3)
	tiff = bo.AppendUint32(tiff, 1)
	tiff = append(bo.AppendUint16(tiff, 6), 0, 0, 0, 0, 0, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := append([]byte{0xFF, 0xE1}, binary.BigEndian.AppendUint16(nil, uint16(len(seg)+2))...)
	app1 = append(app1, seg...)
	rotated := append(append(append([]byte{}, raw[:2]...), app1...), raw[2:]...)
	out := viewed(t, c, work, "upright.jpg", rotated, false)
	if !strings.Contains(out.Content, "20x40 pixels") {
		t.Fatalf("expected upright 20x40 dimensions, got %q", out.Content)
	}
	if _, err := c.viewMedia(context.Background(), viewIn{Path: sparse(t, work, "clip.mkv", agent.MaxVideoBytes+1)}, seeing{images: true, videos: true}); !errors.HasCode(err, agent.ErrToolInput) || strings.Contains(err.Error(), "13 MiB") {
		t.Fatalf("expected unsupported video format error for .mkv, got %v", err)
	}
}

// Regression: view_media reports >50 MP PNG bombs accurately as exceeding
// 50 megapixels rather than saying the file is damaged.
func TestViewMediaTooManyPixels(t *testing.T) {
	c, work := showingCli(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	bomb := b.Bytes()
	binary.BigEndian.PutUint32(bomb[16:], 8192)
	binary.BigEndian.PutUint32(bomb[20:], 8192)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	if _, err := c.viewMedia(context.Background(), viewIn{Path: written(t, work, "bomb.png", bomb)}, seeing{images: true}); !errors.HasCode(err, agent.ErrToolInput) || !strings.Contains(err.Error(), "50 megapixels") {
		t.Fatalf("expected 50 megapixels error, got %v", err)
	}
}

// A sound is given to a model that hears, within the inline bound; to one
// that does not, said, with no part.
func TestViewMediaAudio(t *testing.T) {
	c, work := showingCli(t)
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 64)...)
	p := written(t, work, "voce.mp3", mp3)
	out, err := c.viewMedia(context.Background(), viewIn{Path: p}, seeing{audio: true})
	if err != nil || !shownAs(out, agent.PartAudio, "audio/mpeg") || !strings.Contains(out.Content, "given to you below") {
		t.Fatalf("%q %+v %v", out.Content, out.Images, err)
	}
	out, err = c.viewMedia(context.Background(), viewIn{Path: p}, seeing{images: true, videos: true})
	if err != nil || len(out.Images) != 0 || !strings.Contains(out.Content, "does not hear sounds") {
		t.Fatalf("%q %+v %v", out.Content, out.Images, err)
	}
}

// A picture, to a model that hears but does not see, is said, never
// shown.
func TestViewMediaPictureUnseen(t *testing.T) {
	c, work := showingCli(t)
	pic := written(t, work, "foto.jpg", jpegBytes(t, 40, 30))
	out, err := c.viewMedia(context.Background(), viewIn{Path: pic}, seeing{audio: true})
	if err != nil || len(out.Images) != 0 || !strings.Contains(out.Content, "does not see pictures") {
		t.Fatalf("%q %+v %v", out.Content, out.Images, err)
	}
}

// Regression: view_media recognizes MP3s with >4 KiB ID3v2 tags (e.g. cover
// art) and WAVs with >4 KiB metadata chunks before fmt.
func TestViewMediaAudioLargeHeader(t *testing.T) {
	c, work := showingCli(t)
	mp3 := append([]byte("ID3\x04\x00\x00\x00\x00\x40\x00"), make([]byte, 8192)...)
	mp3 = append(mp3, []byte{0xff, 0xfb, 0x90, 0x64}...)
	mp3 = append(mp3, make([]byte, 64)...)
	out, err := c.viewMedia(context.Background(), viewIn{Path: written(t, work, "cover.mp3", mp3)}, seeing{audio: true})
	if err != nil || !shownAs(out, agent.PartAudio, "audio/mpeg") {
		t.Fatalf("large-ID3 MP3 refused: %q %+v %v", out.Content, out.Images, err)
	}

	wav := append([]byte("RIFF\x00\x21\x00\x00WAVE"), []byte("LIST")...)
	wav = binary.LittleEndian.AppendUint32(wav, 8192)
	wav = append(wav, make([]byte, 8192)...)
	wav = append(wav, "fmt \x10\x00\x00\x00"...)
	wav = append(wav, 1, 0, 1, 0, 0x80, 0x3e, 0, 0, 0, 0x7d, 0, 0, 2, 0, 16, 0)
	wav = append(wav, make([]byte, 64)...)
	out, err = c.viewMedia(context.Background(), viewIn{Path: written(t, work, "meta.wav", wav)}, seeing{audio: true})
	if err != nil || !shownAs(out, agent.PartAudio, "audio/wav") {
		t.Fatalf("large-LIST WAV refused: %q %+v %v", out.Content, out.Images, err)
	}
}

// Regression: view_media is exposed for video-only models too.
func TestViewToolForVideoOnly(t *testing.T) {
	c, _ := showingCli(t)
	if tools := c.viewToolFor(context.Background(), seeing{videos: true}); len(tools) != 1 || tools[0].Spec().Name != viewMediaTool {
		t.Fatalf("expected view_media for video-only model, got %d tools", len(tools))
	}
	if tools := c.viewToolFor(context.Background(), seeing{}); len(tools) != 0 {
		t.Fatalf("expected no view_media for text-only model, got %d tools", len(tools))
	}
}

// blankPDF is one of eight empty pages.
func blankPDF() []byte {
	var b strings.Builder
	kids := ""
	for i := range 8 {
		kids += fmt.Sprintf("%d 0 R ", 3+i)
	}
	fmt.Fprintf(&b, "%%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[%s]/Count 8>>endobj\n", kids)
	for i := range 8 {
		fmt.Fprintf(&b, "%d 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 300]>>endobj\n", 3+i)
	}
	b.WriteString("trailer<</Root 1 0 R>>\n")
	return []byte(b.String())
}

// A PDF is looked at too, six pages at a time: a brochure's look is in no
// text.
func TestViewMediaPDF(t *testing.T) {
	c, work := showingCli(t)
	path := written(t, work, "brochure.pdf", blankPDF())
	for _, c2 := range []struct {
		part, want int
		says       string
	}{{0, 6, "pages 1 to 6 of 8"}, {7, 2, "pages 7 to 8 of 8"}} {
		out, err := c.viewMedia(context.Background(), viewIn{Path: path, Part: c2.part}, seeing{images: true})
		if err != nil || len(out.Images) != c2.want || !strings.Contains(out.Content, c2.says) {
			t.Fatalf("%d pages, %q %v", len(out.Images), out.Content, err)
		}
	}
	if _, err := c.viewMedia(context.Background(), viewIn{Path: path, Part: 9}, seeing{images: true}); err == nil || !strings.Contains(err.Error(), "8 pages") {
		t.Fatal(err)
	}
}

// The pages a run was shown when it made a PDF are not shown to it again.
func TestViewPDFLooked(t *testing.T) {
	data := blankPDF()
	for _, c := range []struct {
		first, pictures int
	}{{0, 0}, {2, 0}, {1, 1}, {3, 6}} {
		out, err := viewPDF("a.pdf", data, c.first, []int{2})
		if err != nil || len(out.Images) != c.pictures {
			t.Errorf("from %d: %d pictures, %v, %s", c.first, len(out.Images), err, out.Content)
		}
	}
}
