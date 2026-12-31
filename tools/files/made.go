// made.go: the files a run made, still as it left them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"os"

	agent "github.com/agilira/ringil-agent-sdk"
)

// madeFile is a file a run made: it may go on working on it in its place,
// where another's gets a second one beside it. Without, a document corrected
// four times left four files in the user's folder (31/12).
type madeFile struct {
	run  string
	info os.FileInfo
}

// madeNow records the file at real as the run of ctx leaves it.
func (w *workspace) madeNow(ctx context.Context, real string) {
	info, err := os.Lstat(real)
	if err != nil {
		return
	}
	os.SameFile(info, info) // Windows reads which file it is now, not once it has changed
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.made == nil {
		w.made = map[string]madeFile{}
	}
	w.made[real] = madeFile{run: agent.RootRunID(ctx), info: info}
}

// MadeHere implements [Workspace].
func (w *workspace) MadeHere(ctx context.Context, real string) bool {
	w.mu.Lock()
	m, ok := w.made[real]
	w.mu.Unlock()
	if !ok || m.run != agent.RootRunID(ctx) {
		return false
	}
	now, err := os.Lstat(real)
	return err == nil && asLeft(now, m.info)
}

// TakeBack implements [Workspace].
func (w *workspace) TakeBack(ctx context.Context, real string) bool {
	if !w.MadeHere(ctx, real) || os.Remove(real) != nil {
		return false
	}
	w.rebase(real, "")
	return true
}
