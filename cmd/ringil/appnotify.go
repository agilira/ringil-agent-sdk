// appnotify.go: what the person should know, for the app's bell
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import "net/http"

// notification is one thing the person should know, with what to do
// about it: the app says it in their language by its kind.
type notification struct {
	// ID names it; a state's is its kind (it is there while the state is).
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Detail is what it is about: the folder missing, what needs the
	// restart.
	Detail string `json:"detail,omitzero"`
}

// Notification kinds.
const (
	// notifyRestart: a change in ringil.yaml is in force only from serve's
	// next start (restart).
	notifyRestart = "restart"
)

// The notifications' API:
//
//	GET /v1/notifications   [{"id","kind","detail"?}] what the person should know now: restart
func (c *cli) mountNotifications(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/notifications", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.notifications())
	}))
}

// notifications are the states the person should know of, as they are
// now: each is there while its state is.
func (c *cli) notifications() []notification {
	out := []notification{}
	if what := c.restartNeeded(); what != "" {
		out = append(out, notification{ID: notifyRestart, Kind: notifyRestart, Detail: what})
	}
	return out
}
