// caps.go: what models can do, from the saved model list
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/catalog"
)

// savedCaps is OpenRouter's model list as last saved (with the prices,
// price.File), read again at most once an hour and never downloaded
// here: reading the settings never waits on the network.
type savedCaps struct {
	mu   sync.Mutex
	at   time.Time
	mods catalog.Modalities
}

func (s *savedCaps) get(c *cli) catalog.Modalities {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.at.IsZero() && time.Since(s.at) < time.Hour {
		return s.mods
	}
	s.at = time.Now()
	if dir, err := c.dataDir(); err == nil {
		s.mods = (&catalog.Sources{Dir: dir}).SavedOpenRouter()
	}
	return s.mods
}
