// media_menu.go: the models the top bar's menus offer for each kind of
// generation
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
)

// MediaModel is one model of a top bar's menu: its provider:model, and
// the provider's logo when it is a native one.
type MediaModel struct {
	Ref   string `json:"ref"`
	Model string `json:"model"`
	Logo  string `json:"logo,omitempty"`
}

// getMedia answers GET /v1/media: for each kind of generation (image,
// video, audio), the models the agent makes it with, in order, the first
// the default; a kind no tool makes yet has none, and its menu is not
// shown. The same list generate_image picks from: the model the menu
// shows is the one that makes and costs.
func (c *cli) getMedia(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		out := map[string][]MediaModel{"image": {}, "video": {}, "audio": {}}
		if res, err := c.resolver(octx); err == nil {
			for _, m := range c.imageCandidates(octx, res) {
				v := MediaModel{Ref: m.ref.String(), Model: m.ref.Model}
				if _, ok := providers.Native(m.ref.Provider); ok {
					v.Logo = m.ref.Provider
				}
				out["image"] = append(out["image"], v)
			}
		}
		writeJSON(w, http.StatusOK, out)
	}
}
