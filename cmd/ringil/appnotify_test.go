// appnotify_test.go: what the person should know, for the app's bell
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/agilira/ringil-agent-sdk/serve"
)

// The bell tells each state while it is: none at first; a change that
// needs a restart; the folder chosen not there, until another is chosen.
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
		chosen := filepath.Join(t.TempDir(), "Lavori")
		body, _ := json.Marshal(map[string]string{"dir": chosen})
		must(t, call, "PUT", "/v1/settings/workdir", string(body), http.StatusNoContent)
		if got := kinds(); got[notifyRestart] == "" {
			t.Fatalf("a change for the next start: %v", got)
		}
		gone := filepath.Join(t.TempDir(), "usb", "Ringil")
		h.c.workdirMissing = gone
		h.c.settings.current.Load().Serve.Workdir = gone // as serve found it at its start
		if got := kinds(); got[notifyWorkdirMissing] != gone {
			t.Fatalf("the folder not there: %v", got)
		}
		plugBack(t, gone) // the drive plugged in again: told, for a restart
		if got := kinds(); got[notifyWorkdirBack] != gone || got[notifyWorkdirMissing] != "" {
			t.Fatalf("the folder back: %v", got)
		}
		h.c.settings.current.Load().Serve.Workdir = chosen // another chosen
		if got := kinds(); got[notifyWorkdirMissing] != "" {
			t.Fatalf("still told missing: %v", got)
		}
	})
}
