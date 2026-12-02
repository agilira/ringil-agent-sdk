// caps.go: what models can do, from the saved model list
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/catalog"
)

// savedCaps are the public catalogs as last saved (models.dev's, and
// OpenRouter's list with the prices, price.File), read again at most once
// an hour and never downloaded here: reading the settings never waits on
// the network.
type savedCaps struct {
	mu    sync.Mutex
	at    time.Time
	known catalog.Known
}

func (s *savedCaps) get(c *cli) catalog.Known {
	if s == nil {
		return catalog.Known{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.at.IsZero() && time.Since(s.at) < time.Hour {
		return s.known
	}
	s.at = time.Now()
	if dir, err := c.dataDir(); err == nil {
		src := &catalog.Sources{Dir: dir}
		s.known = catalog.Known{Dev: src.SavedModelsDev(), OpenRouter: src.SavedOpenRouter()}
	}
	return s.known
}

// refresh downloads the catalogs whose saved copy is older than a day
// (the providers' form asks it, as verify does), and reads them again;
// without the network, the saved copies stay.
func (s *savedCaps) refresh(ctx context.Context, c *cli) catalog.Known {
	dir, err := c.dataDir()
	if s == nil || err != nil {
		return s.get(c)
	}
	src := &catalog.Sources{Dir: dir}
	dev, _ := src.ModelsDev(ctx)   // an old copy, or none, is still an answer
	mods, _ := src.OpenRouter(ctx) // the same
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at, s.known = time.Now(), catalog.Known{Dev: dev, OpenRouter: mods}
	return s.known
}
