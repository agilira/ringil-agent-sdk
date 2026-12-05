// title.go: a new conversation's short title, written from its first
// message while the first answer is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agent "github.com/agilira/ringil-agent-sdk"
)

// TitleAsk is what a title is written from: the conversation's first
// message, and the agent and model it was asked of ("" the host's).
type TitleAsk struct {
	Conversation string
	Profile      string
	Model        string
	Text         string
}

// Bounds of a title's writing: the message it reads, how long it may
// take, and how long a run's end waits for it.
const (
	maxTitleText = 2000
	titleTime    = 30 * time.Second
	titleWait    = 2 * time.Second
)

// nameConversation starts writing j's conversation a title from input,
// on its own: the run's end or cancel leaves it going, the server's
// close stops it (and waits for it). It returns the wait at the run's
// end: briefly, so the list read then has the title.
func (s *Server) nameConversation(j *job, input agent.Message) func() {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	text := strings.TrimSpace(input.Text())
	if s.cfg.Title == nil || !ok || j.conversation == "" || text == "" {
		return func() {}
	}
	ask := TitleAsk{Conversation: j.conversation, Profile: j.profile, Model: j.askedModel, Text: cutText(text, maxTitleText)}
	done := make(chan struct{})
	s.wg.Add(1) // within a run's: the server's close waits for it
	go func() {
		defer s.wg.Done()
		defer close(done)
		s.writeTitle(ls, ask)
	}()
	return func() {
		select {
		case <-done:
		case <-time.After(titleWait):
		}
	}
}

// writeTitle asks the host for ask's title and keeps it, unless a
// title was written meanwhile.
func (s *Server) writeTitle(ls agent.LabelStore, ask TitleAsk) {
	defer func() { _ = recover() }() // the host's function: a title is not worth a crash
	ctx, cancel := context.WithTimeout(s.ctx, titleTime)
	defer cancel()
	written, err := s.cfg.Title(ctx, ask)
	title := shortTitle(written)
	if err != nil || title == "" {
		return
	}
	release, err := s.hold(ask.Conversation, holdLabel)
	if err != nil {
		return
	}
	defer release()
	if !s.exists(ctx, ask.Conversation) {
		return
	}
	_ = ls.Label(ctx, ask.Conversation, func(l *agent.Labels) {
		if !l.Titled { // the person's own, written meanwhile, stays
			l.Title, l.Titled = title, true
		}
	})
}

// shortTitle is a written title as kept: its first line, without the
// quotes, marks and final stop models put around it; "" for none.
func shortTitle(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = trimMarks(s)
	if rest, ok := strings.CutPrefix(s, "Title:"); ok { // "**Title:** X"
		s = trimMarks(rest)
	}
	return agent.CleanTitle(s)
}

// trimMarks is s without the spaces, quotes, Markdown and stops around it.
// Leading dots (".gitignore") and trailing "#" ("C#") stay as part of the title.
func trimMarks(s string) string {
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`"'«»“”‘’*#_`+"`", r)
	})
	return strings.TrimRightFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`"'«»“”‘’*_.:`+"`", r)
	})
}

// cutText is s cut to at most n bytes, at a rune.
func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
