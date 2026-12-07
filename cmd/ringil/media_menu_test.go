// media_menu_test.go: the models the top bar's menus offer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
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
