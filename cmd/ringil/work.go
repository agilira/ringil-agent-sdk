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
	"image":        "The user is working on an image: a generated one, made with " + generateImageTool + " (the image model chosen for this chat).",
	"illustration": "The user is working on an illustration: a drawing made in code (SVG, or HTML and CSS), never a generated image.",
	"video":        "The user is working on a video: a generated one, made with the video model chosen for this chat. When no tool here makes videos, say so; never make an animation in its place without asking.",
	"animation":    "The user is working on an animation: made in HTML (CSS and JavaScript), and rendered to MP4 when they ask for a video file; never a generated video.",
	"music":        "The user is working on music: generated with the music model chosen for this chat. When no tool here makes music, say so; never write a score or a page in its place without asking.",
	"document":     "The user is working on a document: written, structured and ready to share.",
	"dashboard":    "The user is working on a dashboard: figures for people to check, laid out to be read at a glance.",
}

// workSystem adds to system what the run's message asks to make, when it
// says.
func (c *cli) workSystem(system string) string {
	if w, ok := works[c.chosenWork]; ok {
		return system + "\n\n" + w
	}
	return system
}
