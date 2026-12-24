// gallery_made.go: every media a chat makes is kept in the gallery
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"

	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/gallery"
)

// madeMedia says a is a media an agent made for the gallery: a picture,
// a video, a sound. A drawing in SVG is written, a work's, as a page.
func madeMedia(a artifact.Artifact) bool {
	switch a.Kind {
	case artifact.Image, artifact.Video, artifact.Audio:
		return true
	}
	return false
}

// keepMade keeps a in the gallery when it is a media made (15/12,
// Antonio: people look for what they made in the gallery, the bookmark
// brings the chosen ones up). The same content is one item; a save the
// gallery refuses (full, the file gone) leaves the artifact as it is,
// the media stays in its chat.
func (s *Server) keepMade(ctx context.Context, a artifact.Artifact) {
	if s.cfg.Gallery == nil || !madeMedia(a) {
		return
	}
	_, _, _ = s.cfg.Gallery.Save(ctx, a, s.madeIn(ctx, a.Scope))
}

// madeIn is what a media made in chat is given in the gallery: its
// project's name as a tag (24/12, Antonio), which the person changes or
// takes away as any other.
func (s *Server) madeIn(ctx context.Context, chat string) gallery.Meta {
	project, err := s.conversationProject(ctx, chat)
	if err != nil || project == "" {
		return gallery.Meta{}
	}
	if tag := s.projectFolders(ctx)[project].Tag; tag != "" {
		return gallery.Meta{Tags: &[]string{tag}}
	}
	return gallery.Meta{}
}

// keepMadeLater keeps a in the gallery beside the run, never in the way
// of its tool's call (a video's copy takes its time; audit 15/12): the
// run's end does not cut it, the server's Close waits for it.
func (s *Server) keepMadeLater(ctx context.Context, a artifact.Artifact) {
	if s.cfg.Gallery == nil || !madeMedia(a) {
		return
	}
	s.wg.Add(1) // the run is counted: Close is not past its wait
	go func() {
		defer s.wg.Done()
		s.keepMade(context.WithoutCancel(ctx), a)
	}()
}

// KeepMade keeps in the gallery the media made before every media went
// there, by their content, until ctx ends. A host calls it once, the
// first time it starts with this gallery: after, a media the person
// deleted from the gallery stays deleted (audit 15/12), and one whose
// save failed (the gallery full) stays out.
func (s *Server) KeepMade(ctx context.Context) error {
	if s.cfg.Gallery == nil || s.cfg.Artifacts == nil {
		return nil
	}
	kept, err := s.galleryContents(ctx)
	if err != nil {
		return err
	}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return err
	}
	for _, a := range all {
		if ctx.Err() != nil {
			break
		}
		if madeMedia(a) && !kept[a.SHA256] {
			s.keepMade(ctx, a)
			kept[a.SHA256] = true
		}
	}
	return ctx.Err()
}

// galleryContents are the contents the gallery has, by their SHA-256.
func (s *Server) galleryContents(ctx context.Context) (map[string]bool, error) {
	items, err := s.cfg.Gallery.List(ctx)
	if err != nil {
		return nil, err
	}
	kept := make(map[string]bool, len(items))
	for _, it := range items {
		kept[it.SHA256] = true
	}
	return kept, nil
}
