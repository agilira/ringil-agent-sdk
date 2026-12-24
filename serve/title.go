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

// titleTries bounds the runs that ask for a title: a model that never
// gives one is not paid at every message.
const titleTries = 3

// untitled says whether a run's conversation has no title written yet (a
// new one; one whose title could not be written, a model down at its
// first message, 07/12: tried again at its next messages, titleTries in
// all), and the message it is named from: its first with words, else
// this one. A conversation whose title is not its first message's words
// has one already (written by the person before Labels.Titled was kept).
func (s *Server) untitled(ctx context.Context, conversation string, history []agent.Message, input agent.Message) (agent.Message, bool) {
	if len(history) == 0 {
		return input, true
	}
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if !ok {
		return agent.Message{}, false
	}
	l, err := ls.Labels(ctx, conversation)
	if err != nil || l.Titled {
		return agent.Message{}, false
	}
	first, from, asked := firstWords(history, input)
	if asked >= titleTries || strings.TrimSpace(from.Text()) == "" || (l.Title != "" && l.Title != agent.CleanTitle(firstTitle(first))) {
		return agent.Message{}, false
	}
	return from, true
}

// firstWords is the conversation's first user message and first user
// message with words, else input; asked counts its user messages so far
// (each asked for a title).
func firstWords(history []agent.Message, input agent.Message) (first, from agent.Message, asked int) {
	for _, m := range history {
		if m.Role != agent.RoleUser || m.Notice() {
			continue // a notice (a /compact, a report) is not the person's words
		}
		if asked == 0 {
			first = m
		}
		asked++
		if strings.TrimSpace(from.Text()) == "" && strings.TrimSpace(m.Text()) != "" {
			from = m
		}
	}
	if strings.TrimSpace(from.Text()) == "" {
		from = input
	}
	return first, from, asked
}

// writeTitle asks the host for ask's title and keeps it, unless a
// title was written meanwhile.
func (s *Server) writeTitle(ls agent.LabelStore, ask TitleAsk) {
	defer func() { _ = recover() }() // the host's function: a title is not worth a crash
	ctx, cancel := context.WithTimeout(s.ctx, titleTime)
	defer cancel()
	written, err := s.cfg.Title(ctx, ask)
	title := ShortTitle(written)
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
			l.Title, l.Titled, l.Given = title, true, title
		}
	})
}

// Retitle gives a conversation a better title than the one written for it
// (what it is about has changed); one the person wrote stays.
func (s *Server) Retitle(ctx context.Context, conversation, title string) error {
	if err := agent.ValidateSessionID(conversation); err != nil {
		return err
	}
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if title = ShortTitle(title); !ok || title == "" {
		return fail(ErrInput, "no title of a few words, or no labels kept")
	}
	release, err := s.hold(conversation, holdLabel)
	if err != nil {
		return err
	}
	defer release()
	if !s.exists(ctx, conversation) {
		return fail(ErrNotFound, "no conversation "+conversation)
	}
	return ls.Label(ctx, conversation, func(l *agent.Labels) {
		if !l.Titled || (l.Given != "" && l.Title == l.Given) {
			l.Title, l.Titled, l.Given = title, true, title
		}
	})
}

// A written title's shape: a few words. Asked for 2 to 6, one more is
// let be; past these it is no title but an answer (16/12: "Ecco una
// pagina HTML di base con boilerplate HTML5", the message answered).
const (
	maxTitleWords = 7
	maxTitleRunes = 80 // long words, not many: German, Russian (audit 16/12)
)

// ShortTitle is a written title as kept: its first line, without the
// quotes, marks and final stop models put around it; "" for none, and
// for one that is no title (longer than maxTitleWords or maxTitleRunes).
// The words tell an answer from a title; the letters bound the rest.
func ShortTitle(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = trimMarks(s)
	if rest, ok := strings.CutPrefix(s, "Title:"); ok { // "**Title:** X"
		s = trimMarks(rest)
	}
	s = agent.CleanTitle(s)
	if len(strings.Fields(s)) > maxTitleWords || utf8.RuneCountInString(s) > maxTitleRunes {
		return ""
	}
	return s
}

// trimMarks is s without the spaces, quotes, Markdown and stops around it.
// A bracket that closes begins no title (24/12: "}Salvataggio foto").
// Leading dots (".gitignore") and trailing "#" ("C#") stay as part of the title.
func trimMarks(s string) string {
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`"'«»“”‘’*#_})]`+"`", r)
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
