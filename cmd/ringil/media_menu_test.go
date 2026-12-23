// media_menu_test.go: the models the top bar's menus offer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/agilira/orpheus/pkg/orpheus"
)

// The Image menu offers the models generate_image makes with, in order,
// the first the default: an image model it cannot use (OpenAI's, first
// in the list) is not offered, so the model shown is never another than
// the one that makes and costs; no tool makes video or audio yet.
func TestMediaMenus(t *testing.T) {
	body := "providers:\n  - name: openai\n    models:\n      - id: gpt-image-x\n        caps: [image_gen]\n" +
		"  - name: google\n    models:\n      - id: nano\n        caps: [image_gen]\n      - id: pro\n        caps: [image_gen]\n"
	settingsAPI(t, body, map[string]string{"OPENAI_API_KEY": "k", "GEMINI_API_KEY": "g"}, func(call callFn, _ string) {
		out := must(t, call, "GET", "/v1/media", "", http.StatusOK)
		var got map[string][]MediaModel
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		want := map[string][]MediaModel{
			"image": {{Ref: "google:nano", Model: "nano", Logo: "google"}, {Ref: "google:pro", Model: "pro", Logo: "google"}},
			"video": {}, "audio": {},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s", out)
		}
	})
}

// replicateAPI is Replicate with one good key and one image to make.
func replicateAPI(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/files/a.png":
			_, _ = w.Write(pngData)
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"title":"Unauthenticated","detail":"You did not pass a valid authentication token","status":401}`)
		case r.URL.Path == "/account":
			_, _ = io.WriteString(w, `{"type":"user","username":"someone"}`)
		default:
			_, _ = io.WriteString(w, `{"id":"p","status":"succeeded","output":["`+srv.URL+`/files/a.png"]}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Replicate's key is checked on its account, and its model proposed for
// images: a key refused is said.
func TestReplicateVerified(t *testing.T) {
	body := "providers:\n  - name: replicate\n    base: " + replicateAPI(t).URL + "\n    key: "
	settingsAPI(t, body+"GOOD_KEY\n", map[string]string{"GOOD_KEY": "good"}, func(call callFn, path string) {
		out := must(t, call, "POST", "/v1/settings/providers/replicate/verify", "", http.StatusOK)
		if !strings.Contains(out, `"image_gen":"black-forest-labs/flux-schnell"`) {
			t.Fatal(out)
		}
		// who the account is of is not kept
		if kept, _ := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(path)), "data", "models", "replicate*")); len(kept) != 0 {
			t.Error(kept)
		}
	})
	settingsAPI(t, body+"BAD_KEY\n", map[string]string{"BAD_KEY": "bad"}, func(call callFn, _ string) {
		if out := must(t, call, "POST", "/v1/settings/providers/replicate/verify", "", http.StatusBadRequest); !strings.Contains(out, "PROVIDER_KEY_REFUSED") {
			t.Fatal(out)
		}
	})
}

// First in the list, Replicate's model makes the chat's image, and its
// price goes on the month's spend; ElevenLabs', which ringil does not
// make images with, is passed over, as one without its key is.
func TestReplicateMakes(t *testing.T) {
	h := imageCLI(t)
	env(h, map[string]string{"REPLICATE_API_TOKEN": "good", "ELEVENLABS_API_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - name: elevenlabs\n    models:\n      - id: gpt-image-2\n        caps: [image_gen]\n"+
		"  - name: google\n    models:\n      - id: nano\n        caps: [image_gen]\n"+
		"  - name: replicate\n    base: "+replicateAPI(t).URL+"\n    key: REPLICATE_API_TOKEN\n    models:\n      - id: black-forest-labs/flux-schnell\n        caps: [image_gen]\n")
	loaded(t, h.c, nil, func(ctx *orpheus.Context) error {
		res, err := h.c.resolver(ctx)
		if err != nil {
			t.Fatal(err)
		}
		here := h.c.imageCandidates(ctx, res)
		if len(here) != 1 || here[0].ref.provider != "replicate" {
			t.Fatalf("%+v", here)
		}
		out, err := h.c.makeImages(t.Context(), here[0], imageIn{Prompt: "a plate", Path: "a.png", Aspect: "1:1", Count: 2}, nil)
		if !strings.Contains(out, "Made 1 of 2 image(s)") { // fewer than asked is said
			t.Error(out)
		}
		return err
	})
	if got := h.c.ledger().Spent().Total; math.Abs(got-0.003) > 1e-9 {
		t.Errorf("spent %v", got)
	}
}
