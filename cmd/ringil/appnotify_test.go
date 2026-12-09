// appnotify_test.go: what the person should know, for the app's bell
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// The bell tells each state while it is: none at first; a change that
// needs a restart.
func TestNotifications(t *testing.T) {
	appAPIFlags(t, nil, "models: [openai:m]\n", nil, func(h *harness, _ *serve.Server, call appCall) {
		kinds := func() map[string]string {
			var list []notification
			_ = json.Unmarshal([]byte(must(t, call, "GET", "/v1/notifications", "", http.StatusOK)), &list)
			out := map[string]string{}
			for _, n := range list {
				out[n.Kind] = n.Detail
			}
			return out
		}
		if got := kinds(); len(got) != 0 {
			t.Fatalf("at first: %v", got)
		}
		next := *h.c.settings.current.Load() // a change saved in the file
		next.AllowHTTP = true
		h.c.settings.current.Store(&next)
		if got := kinds(); got[notifyRestart] != "allow_http" {
			t.Fatalf("a change for the next start: %v", got)
		}
	})
}
