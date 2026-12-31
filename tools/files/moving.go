// moving.go: which pictures move
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import "bytes"

// moves: data is a GIF, a PNG or a WebP of more than one frame.
func moves(data []byte) bool {
	switch {
	case bytes.HasPrefix(data, []byte("GIF8")):
		return gifFrames(data, 2) > 1
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		pixels := bytes.Index(data, []byte("IDAT"))
		return pixels > 0 && bytes.Contains(data[:pixels], []byte("acTL"))
	case len(data) > 20 && string(data[:4]) == "RIFF" && string(data[8:16]) == "WEBPVP8X":
		return data[20]&2 != 0
	}
	return false
}

// gifFrames counts the frames of a GIF, up to most.
func gifFrames(data []byte, most int) (n int) {
	at := 13
	if len(data) < at {
		return 0
	}
	at += gifColors(data[10])
	for at+10 < len(data) && n < most {
		switch data[at] {
		case 0x21: // something said of what follows
			at = pastBlocks(data, at+2)
		case 0x2c:
			n++
			at = pastBlocks(data, at+11+gifColors(data[at+9]))
		default:
			return n
		}
	}
	return n
}

// gifColors is how long the table of colours is, that flags tells of.
func gifColors(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}
	return 3 << (flags&7 + 1)
}

// pastBlocks is where the blocks that begin at at end.
func pastBlocks(data []byte, at int) int {
	for at < len(data) && data[at] != 0 {
		at += int(data[at]) + 1
	}
	return at + 1
}
