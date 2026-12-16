// shapes.go: what the app draws of an artifact before it loads its file,
// read once per version: a media's shape, a document's look
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"path/filepath"
	"sync"

	"github.com/agilira/ringil-agent-sdk/artifact"
)

// maxShapes bounds what a cache keeps: past it they are read again, the
// cache started over (a list of thousands of images reads each once).
const maxShapes = 4096

// readCache keeps what was read of each artifact's file by its version
// (the file as it is now): a list does not read every file each time.
type readCache[T any] struct {
	mu   sync.Mutex
	kept map[string]T // by ID and version
}

// read is what read gives of a at version, read when not kept; none
// without a version (its file gone) or for a kind not read (wanted
// false: audit 11/12, every artifact kept, thousands of pages emptied it
// at each list); one not read (a read failed) is not kept.
func (c *readCache[T]) read(a artifact.Artifact, version string, wanted bool, read func(artifact.Artifact) (T, error)) T {
	var none T
	if version == "" || !wanted {
		return none
	}
	key := a.ID + "\x00" + version
	c.mu.Lock()
	v, ok := c.kept[key]
	c.mu.Unlock()
	if ok {
		return v
	}
	v, err := read(a) // read unlocked: one slow disk holds no other list
	if err != nil {
		return none // the app does without; read again next time
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kept == nil || len(c.kept) >= maxShapes {
		c.kept = make(map[string]T)
	}
	c.kept[key] = v
	return v
}

// shapeCache keeps each media artifact's shape.
type shapeCache struct{ readCache[artifact.Shape] }

// of is a's shape at version: the app gives a media its place before it
// loads.
func (c *shapeCache) of(a artifact.Artifact, version string) artifact.Shape {
	return c.read(a, version, artifact.IsMedia(a.Kind), artifact.ShapeOf)
}

// lookCache keeps each document's look (14/12): a page's colours, a
// document's heading and first lines.
type lookCache struct{ readCache[artifact.Look] }

// of is a's look at version: its card drawn with it.
func (c *lookCache) of(a artifact.Artifact, version, workDir string) artifact.Look {
	return c.read(a, version, artifact.Looked(a.Kind), func(a artifact.Artifact) (artifact.Look, error) {
		root := cmp.Or(workDir, filepath.Dir(a.Path))
		return artifact.LookOf(a, func(page []byte) []byte { return pageStyles(page, root, pageFolder(root, a.Path)) })
	})
}
