// gallery_upload_test.go: media sent from the computer to the gallery
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/gallery"
)

// sent is POST /v1/gallery/upload?query of data, its code and item.
func (s *galleryServer) sent(query, data string) (int, gallery.Item) {
	s.t.Helper()
	code, out := s.do("POST", "/v1/gallery/upload?"+query, data, "Content-Type", "application/octet-stream")
	var it gallery.Item
	_ = json.Unmarshal([]byte(out), &it)
	return code, it
}

// A file from the computer is kept: 201, its shape read; the same
// content again, 200 and the same item. Sent from a project's gallery,
// it is linked to it, kept before or not (12/12).
func TestGalleryUpload(t *testing.T) {
	s := galleryAPI(t)
	data := string(pngBytes(t, 800, 600))
	code, it := s.sent("name=Foto%20Natale.png", data)
	if got := []any{code, it.Title, it.Width, it.Height, it.Projects}; !reflect.DeepEqual(got, []any{http.StatusCreated, "Foto Natale", 800, 600, []string(nil)}) {
		t.Fatalf("%v", got)
	}
	code, again := s.sent("name=altra.png&project=xmas", data)
	if got := []any{code, again.ID, again.Projects}; !reflect.DeepEqual(got, []any{http.StatusOK, it.ID, []string{"xmas"}}) {
		t.Fatalf("again: %v", got)
	}
	code, v := s.sent("name=spot.mp4&project=logo", "a video")
	if got := []any{code, v.Kind, v.Projects}; !reflect.DeepEqual(got, []any{http.StatusCreated, "video", []string{"logo"}}) {
		t.Fatalf("video: %v", got)
	}
	if items, _ := s.listed("/v1/gallery?project=xmas"); len(items) != 1 || items[0].ID != it.ID {
		t.Fatalf("xmas: %+v", items)
	}
}

// Never what is not a media the app shows, nor with no name, nor to a
// project not there, nor not sent as a file.
func TestGalleryUploadRefused(t *testing.T) {
	s := galleryAPI(t)
	for _, bad := range []struct {
		query, kind string
		code        int
	}{
		{"name=page.html", "application/octet-stream", http.StatusBadRequest},
		{"name=", "application/octet-stream", http.StatusBadRequest},
		{"name=a.png&project=gone", "application/octet-stream", http.StatusBadRequest},
		{"name=a.png", "image/png", http.StatusUnsupportedMediaType},
	} {
		if code, _ := s.do("POST", "/v1/gallery/upload?"+bad.query, "x", "Content-Type", bad.kind); code != bad.code {
			t.Errorf("%s %s: %d, want %d", bad.query, bad.kind, code, bad.code)
		}
	}
	// said to the person as it is (audit 12/12: "The run failed.")
	if _, out := s.do("POST", "/v1/gallery/upload?name=page.html", "x", "Content-Type", "application/octet-stream"); !strings.Contains(out, "Only an image, a video or a sound") {
		t.Errorf("said: %s", out)
	}
	if items, _ := s.listed("/v1/gallery"); len(items) != 0 {
		t.Fatalf("kept %+v", items)
	}
}
