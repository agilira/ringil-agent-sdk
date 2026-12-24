// appmap.go: the app's pages, for Ringil to know where things are
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// appMapJSON are the app's pages, written from the app's own lists and
// words by app/tests/appmap.test.ts (app/src/appmap.ts): never by hand.
//
//go:embed appmap.json
var appMapJSON []byte

// appPlace is a page of the app: its names, what it is for, and whether
// the sidebar lists it.
type appPlace struct {
	En      string `json:"en"`
	It      string `json:"it"`
	For     string `json:"for"`
	Sidebar bool   `json:"sidebar"`
}

func (p appPlace) line() string {
	name := `"` + p.En + `"`
	if p.It != p.En {
		name += ` ("` + p.It + `" in Italian)`
	}
	if p.Sidebar {
		name += ", in the sidebar"
	}
	return "\n- " + name + ": " + p.For + "."
}

// appMapBlock tells Ringil the app's pages, in the owner's own chat in the
// app. It is the same at every turn: sent once, kept by the cache.
func (c *cli) appMapBlock() string {
	if !c.inApp() {
		return ""
	}
	var m struct{ Pages, Settings []appPlace }
	if json.Unmarshal(appMapJSON, &m) != nil {
		return "" // TestNoModelIsNamedToTheModel holds it readable
	}
	var b strings.Builder
	b.WriteString("<app_map>\nThe pages of the app, by the names the user sees. Asked where something is, say the page and how to get there; never a page that is not here.")
	for _, p := range m.Pages {
		b.WriteString(p.line())
	}
	b.WriteString("\nThe sections of the settings:")
	for _, p := range m.Settings {
		b.WriteString(p.line())
	}
	b.WriteString("\n</app_map>")
	return b.String()
}
