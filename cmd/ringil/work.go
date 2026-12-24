// work.go: what the person works on in a chat, said to the agent
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

// works are what the agent is told for each kind of work the person's
// message asks to make (serve.WorkOf, the composer's Create), so that it
// knows at once and picks its tools: "make me a video" is a generated
// video or an animation in HTML, never a guess (07/12).
var works = map[string]string{
	"illustration": "The user is working on an illustration: a drawing made in code (SVG, or HTML and CSS), never a generated image.",
	"animation":    "The user is working on motion graphics: an animation made in HTML (CSS and JavaScript), and rendered to MP4 when they ask for a video file; never a generated video.",
	"document":     "The user is working on a document: written, structured and ready to share.",
	"dashboard":    "The user is working on a dashboard: figures for people to check, laid out to be read at a glance.",
	"presentation": "The user is working on a presentation: slides, one idea each, made as a page of HTML and CSS unless they ask for a file (PPTX or PDF).",
	"spreadsheet":  "The user is working on a spreadsheet: data in rows and columns, with formulas where they help, as a file (XLSX or CSV) unless they ask otherwise.",
	"web":          "The user is working on something made as a web page: a site, a web app, an email or a newsletter. Plain HTML and CSS (and only the JavaScript it needs), no build tools or frameworks unless they ask; accessible, fast, and responsive. A web app works at once, opened as a file: its buttons do what they say. An email is for mail programs instead: tables for the layout, inline styles, no scripts, images with alt text, about 600 pixels wide, with a plain text version.",
}

// workSystem adds to system what the run's message asks to make, when it
// says.
func (c *cli) workSystem(system string) string {
	if w, ok := works[c.chosenWork]; ok {
		return system + "\n\n" + w
	}
	return system
}
