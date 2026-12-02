// images.go: the images a request may carry
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package gemini

import (
	"strconv"

	agent "github.com/agilira/ringil-agent-sdk"
)

// maxAttached bounds the bytes of the images and documents a request
// carries: the API takes requests of 20 MB at most, prompt included, and
// they travel in base64 (4/3 of their size).
const maxAttached = 13 << 20

// fitImages is msgs with the oldest images and documents replaced by a
// note, when together they would not fit in a request.
func fitImages(msgs []agent.Message) []agent.Message {
	total := 0
	var sizes []int
	for _, m := range msgs {
		for _, p := range attachments(m) {
			sizes = append(sizes, len(p.Data))
			total += len(p.Data)
		}
	}
	drop := 0
	for drop < len(sizes) && total > maxAttached {
		total -= sizes[drop]
		drop++
	}
	if drop == 0 {
		return msgs
	}
	out := append([]agent.Message(nil), msgs...)
	for i := 0; i < len(out) && drop > 0; i++ {
		var gone int
		out[i], gone = withoutImages(out[i], drop)
		drop -= gone
	}
	return out
}

// attachments are m's images and documents, a tool's first, in the order
// withoutImages takes them.
func attachments(m agent.Message) []agent.Part {
	var out []agent.Part
	if m.Result != nil {
		out = append(out, m.Result.Images...)
	}
	for _, p := range m.Parts {
		if p.Type == agent.PartImage || p.Type == agent.PartDocument {
			out = append(out, p)
		}
	}
	return out
}

// withoutImages takes up to n images out of m, oldest first, leaving a
// note; it returns how many it took.
func withoutImages(m agent.Message, n int) (agent.Message, int) {
	taken := 0
	if m.Result != nil && len(m.Result.Images) > 0 {
		res := *m.Result
		taken = min(n, len(res.Images))
		res.Images = res.Images[taken:]
		res.Content += "\n[" + plural(taken) + " the tool returned here no longer shown]"
		m.Result = &res
	}
	parts, gone := make([]agent.Part, 0, len(m.Parts)+1), 0
	for _, part := range m.Parts {
		if (part.Type == agent.PartImage || part.Type == agent.PartDocument) && taken < n {
			taken, gone = taken+1, gone+1
			continue
		}
		parts = append(parts, part)
	}
	if gone > 0 {
		m.Parts = append(parts, agent.Part{Type: agent.PartText, Text: "\n[" + plural(gone) + " sent here no longer shown]"})
	}
	return m, taken
}

func plural(n int) string {
	if n == 1 {
		return "1 image or document"
	}
	return strconv.Itoa(n) + " images or documents"
}
