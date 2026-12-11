// shapes.go: the media artifacts' shapes, read once per version
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"sync"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// maxShapes bounds the shapes kept: past it they are read again, the
// cache started over (a list of thousands of images reads each once).
const maxShapes = 4096

// shapeCache keeps each media artifact's shape by its version (the file
// as it is now): a list does not read every image's header each time.
type shapeCache struct {
	mu   sync.Mutex
	kept map[string]artifact.Shape // by ID and version
}

// of is a's shape at version, read when not kept; none without a version
// (its file gone).
// Only media are kept (audit 11/12: every artifact kept, thousands of
// pages emptied it at each list); one not read (a read failed) is not.
func (c *shapeCache) of(a artifact.Artifact, version string) artifact.Shape {
	if version == "" || !artifact.IsMedia(a.Kind) {
		return artifact.Shape{}
	}
	key := a.ID + "\x00" + version
	c.mu.Lock()
	sh, ok := c.kept[key]
	c.mu.Unlock()
	if ok {
		return sh
	}
	sh, err := artifact.ShapeOf(a) // read unlocked: one slow disk holds no other list
	if err != nil {
		return artifact.Shape{} // the app measures it as it loads; read again next time
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kept == nil || len(c.kept) >= maxShapes {
		c.kept = make(map[string]artifact.Shape)
	}
	c.kept[key] = sh
	return sh
}
