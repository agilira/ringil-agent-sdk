// add_test.go: media sent from the computer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gallery

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// Sent from the computer, a media is kept as one saved from a chat: its
// type from its name, its shape read, its title its name without the
// extension, nothing it came from (12/12).
func TestAddKeepsAFile(t *testing.T) {
	g := newGallery(t)
	data := pngOf(t, 640, 480)
	it, added, err := g.Add(context.Background(), `C:\Users\me\Foto Natale.PNG`, bytes.NewReader(data), Meta{Tags: &[]string{"natale"}})
	if err != nil || !added {
		t.Fatal(added, err)
	}
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	want := Item{ID: hexSum[:idLen], Title: "Foto Natale", Tags: []string{"natale"}, Kind: artifact.Image,
		MediaType: "image/png", Name: "Foto Natale.PNG", Size: int64(len(data)), SHA256: hexSum,
		Shape: artifact.Shape{Width: 640, Height: 480}, Created: it.Created, Updated: it.Created}
	if !reflect.DeepEqual(it, want) {
		t.Fatalf("%+v", it)
	}
	again, added, err := g.Add(context.Background(), "other.png", bytes.NewReader(data), Meta{})
	if err != nil || added || again.ID != it.ID {
		t.Fatalf("again: %v %v %+v", added, err, again)
	}
}

// Each kind of media the app shows goes in, by its name.
func TestAddKinds(t *testing.T) {
	g := newGallery(t)
	for name, want := range map[string][2]string{
		"logo.svg":   {artifact.SVG, "image/svg+xml"},
		"a.jpeg":     {artifact.Image, "image/jpeg"},
		"spot.mp4":   {artifact.Video, "video/mp4"},
		"clip.webm":  {artifact.Video, "video/webm"},
		"voce.mp3":   {artifact.Audio, "audio/mpeg"},
		"jingle.m4a": {artifact.Audio, "audio/mp4"},
	} {
		it, _, err := g.Add(context.Background(), name, bytes.NewReader([]byte(name)), Meta{})
		if err != nil || it.Kind != want[0] || it.MediaType != want[1] {
			t.Errorf("%s: %s %s %v", name, it.Kind, it.MediaType, err)
		}
	}
}

// Only a media the app shows goes in, under a name; one too large, or
// a gallery full, leaves nothing.
func TestAddRefuses(t *testing.T) {
	g := newGallery(t)
	g.MaxSize = 10
	ctx := context.Background()
	for _, name := range []string{"", " ", ".", "..", "/", "page.html", "doc.pdf", "run.exe", "film.mov", "png"} {
		if _, _, err := g.Add(ctx, name, bytes.NewReader([]byte("x")), Meta{}); !errors.HasCode(err, ErrInput) {
			t.Errorf("%q: %v", name, err)
		}
	}
	_, _, err := g.Add(ctx, "big.png", bytes.NewReader(pngOf(t, 8, 8)), Meta{})
	var coded *errors.Error
	if !errors.HasCode(err, ErrInput) || !stderrors.As(err, &coded) || coded.UserMsg != "The file is too large for the gallery." {
		t.Fatalf("too large, said to the person: %v", err)
	}
	if _, _, err := g.Add(ctx, "empty.png", bytes.NewReader(nil), Meta{}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("empty: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(g.dir, filesDir)); len(entries) != 0 {
		t.Fatalf("leftovers %v", entries)
	}
}

// A long name keeps its extension, cut where a character ends; a long
// path keeps its file's name (audit 12/12).
func TestAddLongName(t *testing.T) {
	for _, name := range []string{strings.Repeat("a", 300) + ".png", strings.Repeat("写真", 60) + ".png",
		strings.Repeat("d/", 200) + "foto.png"} {
		got := sentName(name)
		if len(got) > maxName || !strings.HasSuffix(got, ".png") || !utf8.ValidString(got) {
			t.Errorf("%d bytes: %q", len(name), got)
		}
	}
	if got := sentName(strings.Repeat("d/", 200) + "foto.png"); got != "foto.png" {
		t.Errorf("path: %q", got)
	}
}
