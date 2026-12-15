// appgallerymade.go: the media made before the gallery kept them all
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"os"
	"path/filepath"
)

// madeKeptName marks, in the gallery's folder, that the media made
// before every media went to the gallery were put in it (15/12).
const madeKeptName = ".made-kept"

// keepMadeOnce runs keep (serve's KeepMade) beside serve, the first time
// it starts with this gallery only: done, it is marked, and a media the
// person deleted from the gallery stays deleted (audit 15/12). The stop
// it gives cuts it short and waits for it, before serve goes (an import
// replaces the gallery after); run's end cuts it short too. Cut short,
// it is not marked, and runs again at the next start.
func (c *cli) keepMadeOnce(run context.Context, keep func(context.Context) error) (stop func()) {
	data, err := c.dataDir()
	if err != nil {
		return func() {}
	}
	mark := filepath.Join(data, "gallery", madeKeptName)
	if _, err := os.Stat(mark); err == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(run)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if keep(ctx) == nil { // cut short, keep says so (ctx's error)
			_ = os.WriteFile(mark, nil, 0o600)
		}
	}()
	return func() { cancel(); <-done }
}
