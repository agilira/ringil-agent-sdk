package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// 11/12: a .png asked is a .png, whatever kind the model made.
func TestAnImageIsSavedAsAsked(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 4, 4))
	m.Set(1, 1, color.RGBA{R: 200, A: 255})
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	img := agent.Part{MIME: "image/jpeg", Data: b.Bytes()}
	path, data := asAsked("/w/panettone.png", img)
	if path != "/w/panettone.png" || http.DetectContentType(data) != "image/png" {
		t.Fatalf("%s %s", path, http.DetectContentType(data))
	}
	if path, data := asAsked("/w/p.jpg", img); path != "/w/p.jpg" || !bytes.Equal(data, img.Data) {
		t.Fatal("one of the kind asked changed")
	}
	// none the library writes: named as it came
	if path, _ := asAsked("/w/p.webp", img); path != "/w/p.jpg" {
		t.Fatal(path)
	}
	// none that reads: as it came
	if path, data := asAsked("/w/p.png", agent.Part{MIME: "image/jpeg", Data: []byte("x")}); path != "/w/p.jpg" || string(data) != "x" {
		t.Fatal(path)
	}
}
