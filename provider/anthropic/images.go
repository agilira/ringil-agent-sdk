// images.go: the images a request may carry
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package anthropic

import agent "github.com/agilira/ringil-agent-sdk"

// The API takes at most 100 images in a request, and at most 2000 pixels
// a side for each when there are more than 20: a conversation of
// screenshots would be refused at every turn. The latest maxImages are
// sent, at least imageStep fewer when it trims, so that the older images
// leave in steps and the turns before stay the same for the prompt cache
// (audit 21/11). A request is also at most 32 MB, base64 inside, and
// carries at most agent.MaxDocumentPages PDF pages: past maxAttached
// bytes or those pages the oldest go too, or every turn after would be
// refused.
const (
	maxImages   = 20
	imageStep   = 10
	maxAttached = 22 << 20 // 29 MB in base64, room left for the text
)

// fitImages is msgs with all but the latest images replaced by a note,
// when there are more than maxImages, or they are too large together.
func fitImages(msgs []agent.Message) []agent.Message {
	sizes, pages := attached(msgs)
	total := len(sizes)
	drop := 0
	if total > maxImages {
		keep := total - (total-maxImages+imageStep-1)/imageStep*imageStep
		drop = total - keep
	}
	return agent.DropOldest(msgs, max(drop, overBudget(sizes, pages)), isClaudeMedia)
}

// isClaudeMedia reports whether Claude receives p inline. Videos and
// sounds are never sent to Claude, so they must not consume the
// attachment budget or be evicted.
func isClaudeMedia(p agent.Part) bool {
	return p.Type == agent.PartImage || p.Type == agent.PartDocument
}

// attached are the bytes and PDF pages of each image and document of
// msgs, oldest first, in the order agent.DropOldest takes them.
func attached(msgs []agent.Message) (sizes, pages []int) {
	for _, p := range agent.SentAttachments(msgs, isClaudeMedia) {
		sizes = append(sizes, len(p.Data))
		if p.Type == agent.PartDocument {
			pages = append(pages, agent.DocumentPages(p.Data))
		} else {
			pages = append(pages, 0)
		}
	}
	return sizes, pages
}

// overBudget is how many of the oldest must go for the rest to fit in
// maxAttached bytes and agent.MaxDocumentPages pages.
func overBudget(sizes, pages []int) int {
	return max(agent.Overflow(sizes, maxAttached), agent.Overflow(pages, agent.MaxDocumentPages))
}
