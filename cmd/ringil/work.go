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
	"illustration": "The user is working on an illustration. Draw it in code, as SVG or as HTML and CSS.",
	"animation":    "The user is working on motion graphics. Make the animation in HTML, CSS and JavaScript. Render it to MP4 if the user asks for a video file. Do not use a generated video.",
	"document":     "The user is working on a document. Write it complete, structured and ready to share.",
	"dashboard":    "The user is working on a dashboard. Lay out the figures so that people can check them at a glance.",
	"presentation": "The user is working on a presentation. Put one idea on each slide. Make it as one HTML and CSS page. Make a PPTX or PDF file if the user asks for one.",
	"spreadsheet":  "The user is working on a spreadsheet. Make it with write_sheet, or as a CSV file if the user asks for one, and change it with edit_sheet. Add formulas where they help. Do not add colors or other decoration unless the user asks.",
	"web":          "The user is working on a website, a web app, an email or a newsletter. Use plain HTML and CSS, and only the JavaScript it needs. Use build tools or frameworks only if the user asks. Make it accessible, fast and responsive. A web app must work when opened as a file, and every button must do what it says. For an email, use tables for the layout, inline styles, images with alt text and a width of about 600 pixels, use no scripts, and add a plain text version.",
}

// howTo is how a work of kind is made here, "" for none said: a tool is
// named only where it is (audit 24/12: sent to generate_image with no
// model for it, a watercolor could only be drawn).
func (c *cli) howTo(kind string) string {
	how := works[kind]
	switch {
	case kind != "illustration":
	case c.pictures:
		how += " If the user wants a photographic or painterly image, such as a watercolor, use " + generateImageTool + " instead."
	default:
		how += " Photographic and painterly images cannot be made here: if the user wants one, tell them."
	}
	return how
}

// workSystem adds to system what the run's message asks to make, when it
// says.
func (c *cli) workSystem(system string) string {
	if w := c.howTo(c.chosenWork); w != "" {
		return system + "\n\n" + w
	}
	return system
}
