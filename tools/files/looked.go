// looked.go: the PDFs a run made, and what it was shown of them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"crypto/sha256"
	"slices"
	"strconv"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/pathsec"
)

// maxAgain bounds the times a run makes a PDF again from the start: a model
// left to itself went on correcting, and looking, with no end (31/12,
// Antonio). Changes added to the PDF as it is are not counted.
const maxAgain = 3

// looked is what a run was shown of a PDF it made.
type looked struct {
	run   string
	sum   [sha256.Size]byte
	pages []int // attached, as the file is now
	again int   // the times it was made again from the start
}

// LookedAt are the pages of the PDF at path, that holds data, already shown to
// the run of ctx as they are now; none for one it did not make.
func (w *workspace) LookedAt(ctx context.Context, path string, data []byte) []int {
	l := w.lookedOf(agent.RunID(ctx), pathsec.Real(path))
	if l.sum != sha256.Sum256(data) {
		return nil
	}
	return slices.Clone(l.pages)
}

func (w *workspace) lookedOf(run, real string) looked {
	w.mu.Lock()
	defer w.mu.Unlock()
	if l := w.looks[real]; l.run == run && run != "" {
		return l
	}
	return looked{run: run}
}

// again is what is known of the PDF at real before run makes it: an error
// when it made it again too many times.
func (w *workspace) again(run, real string, afresh bool) (looked, error) {
	l := w.lookedOf(run, real)
	if l.sum == ([sha256.Size]byte{}) || !afresh {
		return l, nil
	}
	if l.again == maxAgain {
		return l, agent.ToolError(ErrInput, "Not made again: it was "+strconv.Itoa(maxAgain)+" times already. "+w.display(real)+" stays as it is now. Tell the user what is not as it should be, and ask how to go on.")
	}
	l.again++
	return l, nil
}

// look remembers what the run was shown of the PDF just made at real.
func (w *workspace) look(real string, l looked, data []byte, pages []int) {
	if l.run == "" {
		return
	}
	l.sum, l.pages = sha256.Sum256(data), pages
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.looks == nil {
		w.looks = map[string]looked{}
	}
	w.looks[real] = l
}
