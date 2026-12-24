// capabilities.go: what Ringil can do for the user, for it to know
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

// capabilitiesJSON is what the app makes and does, written from the app's
// own lists by app/tests/capabilities.test.ts: never by hand.
//
//go:embed capabilities.json
var capabilitiesJSON []byte

// capabilities are what the Canvas makes, the apps of Creative and what the
// app does: the same for everyone, whatever model answers.
func capabilities() []string {
	m := readCapabilities()
	var out []string
	for _, x := range slices.Concat(m.Canvas, m.Creative) {
		out = append(out, x.Does)
	}
	return append(out, m.App...)
}

// capability is a Canvas or an app of Creative: its kind and what it makes.
type capability struct{ Kind, Does string }

type capabilityList struct {
	Canvas, Creative []capability
	App              []string
}

func readCapabilities() capabilityList {
	var m capabilityList
	_ = json.Unmarshal(capabilitiesJSON, &m) // TestCapabilities holds it readable
	return m
}

// kindsSaid are the kinds of work of the Canvas, each with what it makes.
func kindsSaid() string {
	var out []string
	for _, x := range readCapabilities().Canvas {
		out = append(out, x.Kind+" ("+x.Does+")")
	}
	return strings.Join(out, ", ")
}

// capabilitiesBlock tells Ringil what it can do, in the owner's own chat in
// the app. It is the same at every turn: sent once, kept by the cache.
func (c *cli) capabilitiesBlock() string {
	if !c.inApp() {
		return ""
	}
	return "<capabilities>\nAll you do for the user in this app, by bare names: " +
		strings.Join(capabilities(), ", ") + "\n</capabilities>"
}
