// images.go: the images a request may carry
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import agent "github.com/agilira/ringil-agent-sdk"

// maxAttached bounds the bytes of the attachments a request
// carries: the API takes requests of 20 MB at most, prompt included, and
// they travel in base64 (4/3 of their size).
const maxAttached = 13 << 20

// fitImagesFor is msgs with the oldest attachments keep says (nil: all)
// replaced by a note, when together they would not fit in a request; what
// the API is not sent (an M4A to Gemini's API) neither counts nor goes.
func fitImagesFor(msgs []agent.Message, keep func(agent.Part) bool) []agent.Message {
	return agent.FitBytes(msgs, maxAttached, keep)
}
