// conversations.go: the stored conversations, as an app lists and shows them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/collation"
	"github.com/agilira/ringil-agent-sdk/internal/match"
	"github.com/agilira/ringil-agent-sdk/redact"
)

// Bounds of a page of history.
const (
	defaultHistory = 200
	maxHistory     = 1000
)

// ConversationInfo is a stored conversation, as a list of chats shows it.
type ConversationInfo struct {
	ID    string `json:"id"`
	Title string `json:"title,omitzero"`
	// Titled: its title was written, by the person or for them; until
	// then the first message's words stand in (an app shows them as such).
	Titled bool `json:"titled,omitzero"`
	Pinned bool `json:"pinned,omitzero"`
	// Archived: kept out of the list, among the archived ones.
	Archived bool `json:"archived,omitzero"`
	// Project is the project it works on, the host's name for it.
	Project string `json:"project,omitzero"`
	// Profile is the agent that answered it last.
	Profile string `json:"profile,omitzero"`
	// Mode is the person's choice of approvals for it (Labels.Mode): ""
	// the host's own.
	Mode agent.Mode `json:"mode,omitzero"`
	// Model is the model the person chose for it, provider:model
	// (Labels.Model): "" the host's choice (its list's first).
	Model string `json:"model,omitzero"`
	// Thinking is how much the person chose its text models think
	// (Labels.Thinking): "" the host's choice (its agent's level).
	Thinking string `json:"thinking,omitzero"`
	// Media are the models the person chose for its generations, by kind
	// (Labels.Media): a kind left out the host's choice.
	Media map[string]string `json:"media,omitzero"`
	// Memory is "off" where the person turned its memory off
	// (Labels.Memory): "" remembers as the host does.
	Memory string `json:"memory,omitzero"`
	// Hidden is when the person took it off the app's sidebar
	// (Labels.Hidden): back there once worked on after.
	Hidden time.Time `json:"hidden,omitzero"`
	// Opened is when the person last opened it (Labels.Opened).
	Opened time.Time `json:"opened,omitzero"`
	// HasWork and HasMedia: it made a work (a page, a document) and a
	// picture, a video, a sound; the app's sidebar shows which (16/12).
	HasWork  bool      `json:"has_work,omitzero"`
	HasMedia bool      `json:"has_media,omitzero"`
	Updated  time.Time `json:"updated"`
	// Created is when it was made, as far as the store knows.
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
	// Running: a run of it is going; its messages are read from its events
	// until it ends.
	Running bool `json:"running,omitzero"`
}

// Conversations lists the conversations the server keeps: the pinned
// first, then the others, each part the latest first; none without a
// store.
func (s *Server) Conversations(ctx context.Context) ([]ConversationInfo, error) {
	if s.cfg.Store == nil {
		return []ConversationInfo{}, nil
	}
	infos, err := s.cfg.Store.List(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(infos))
	out := make([]ConversationInfo, 0, len(infos))
	for _, i := range infos {
		seen[strings.ToLower(i.ID)] = true
		out = append(out, pendingInfo(i, s.runningJob(i.ID)))
	}
	out = append(out, s.unlistedRunning(seen)...)
	s.markMade(ctx, out)
	slices.SortStableFunc(out, func(a, b ConversationInfo) int {
		switch {
		case a.Pinned == b.Pinned:
			return b.Updated.Compare(a.Updated)
		case a.Pinned:
			return -1
		}
		return 1
	})
	return out, nil
}

// markMade marks each chat by what it made: a work, a medium.
func (s *Server) markMade(ctx context.Context, list []ConversationInfo) {
	if s.cfg.Artifacts == nil {
		return
	}
	all, err := s.cfg.Artifacts.List(ctx, "")
	if err != nil {
		return
	}
	work, media := map[string]bool{}, map[string]bool{}
	for _, a := range all {
		if artifact.Written(a) {
			work[a.Scope] = true
		} else {
			media[a.Scope] = true
		}
	}
	for i := range list {
		list[i].HasWork, list[i].HasMedia = work[list[i].ID], media[list[i].ID]
	}
}

func pendingInfo(i agent.SessionInfo, j *job) ConversationInfo {
	c := ConversationInfo{ID: i.ID, Title: i.Title, Titled: i.Titled, Pinned: i.Pinned, Archived: i.Archived, Profile: i.Profile, Project: i.Project, Mode: i.Mode, Model: i.Model, Thinking: i.Thinking, Media: i.Media, Memory: i.Memory, Hidden: i.Hidden, Opened: i.Opened, Updated: i.Updated, Created: cmp.Or(i.Created, i.Updated), Size: i.Size, Running: j != nil}
	if j != nil && !j.isOpened() {
		c.Title = cmp.Or(c.Title, j.title)
		c.Profile = cmp.Or(c.Profile, j.profile)
		c.Project = cmp.Or(c.Project, j.where())
		c.Mode = cmp.Or(c.Mode, j.mode)
		c.Model = cmp.Or(c.Model, j.model)
		c.Thinking = cmp.Or(c.Thinking, j.thinking)
		c.Memory = cmp.Or(c.Memory, j.memory)
		if c.Media == nil {
			c.Media = j.media
		}
	}
	return c
}

func (s *Server) unlistedRunning(seen map[string]bool) []ConversationInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ConversationInfo
	for _, j := range s.runs {
		if j.conversation != "" && !seen[strings.ToLower(j.conversation)] && !j.finished() && !j.isOpened() {
			seen[strings.ToLower(j.conversation)] = true
			out = append(out, ConversationInfo{ID: j.conversation, Title: j.title, Profile: j.profile, Project: j.where(), Mode: j.mode, Model: j.model, Thinking: j.thinking, Media: j.media, Memory: j.memory, Updated: j.started, Created: j.started, Running: true})
		}
	}
	return out
}

// History is a page of a conversation's messages.
type History struct {
	// From is the index of the first message given; Total how many the
	// conversation holds.
	From     int              `json:"from"`
	Total    int              `json:"total"`
	Messages []HistoryMessage `json:"messages"`
}

// HistoryMessage is one message as an app shows it: its text, the calls a
// model made, a tool's result, what was attached (named, not sent again).
// The model's reasoning and the context the host added are left out.
type HistoryMessage struct {
	Index       int            `json:"index"`
	Role        agent.Role     `json:"role"`
	Text        string         `json:"text,omitzero"`
	Calls       []wireCall     `json:"calls,omitzero"`
	Result      *HistoryResult `json:"result,omitzero"`
	Attachments []Attachment   `json:"attachments,omitzero"`
	// Work is what a user's message asked to make (Request.Work).
	Work string `json:"work,omitzero"`
	// Mentions are what a user's message named with @ (Mention).
	Mentions []Mention `json:"mentions,omitzero"`
	// Sent are where the files, the folders and the images sent with it
	// are kept: the host's to know, never told the app.
	Sent []string `json:"-"`
	// At is when it was recorded (agent.Message.At): zero for a message
	// of before.
	At time.Time `json:"at,omitzero"`
	// Model is the model that wrote an assistant message, Provider where
	// it runs, Switched the models left on the way, and why.
	Model    string              `json:"model,omitzero"`
	Provider string              `json:"provider,omitzero"`
	Switched []agent.ModelSwitch `json:"switched,omitzero"`
	// Searches are the web searches the model ran by itself, before its
	// text.
	Searches []wireSearch `json:"searches,omitzero"`
	// Cost is what the call that wrote it cost, in US dollars.
	Cost float64 `json:"cost,omitzero"`
	// Notice marks a user message that is not the person's: a background
	// task's report, a check (agent.NoticeText).
	Notice bool `json:"notice,omitzero"`
	// Recalled are the memories recalled for a user message, as the
	// model saw them.
	Recalled []wireMemory `json:"recalled,omitzero"`
	// Summarized: the older turns were summarized before this answer.
	Summarized bool `json:"summarized,omitzero"`
	// Compaction marks a compaction asked for (/compact): "asked", the
	// notice that asked it; "summary", the summary written.
	Compaction string `json:"compaction,omitzero"`
}

// HistoryResult is a tool's result in the history.
type HistoryResult struct {
	CallID  string `json:"call_id"`
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitzero"`
}

// Attachment names an image or a document of a message.
type Attachment struct {
	Type  agent.PartType `json:"type"` // image, document; file, folder or link (sent: uploads.go)
	MIME  string         `json:"mime,omitzero"`
	Bytes int64          `json:"bytes,omitzero"`
	Name  string         `json:"name,omitzero"`  // a file's or a folder's
	Files int            `json:"files,omitzero"` // a folder's
	URL   string         `json:"url,omitzero"`   // a link's
}

// History returns limit messages of a conversation from index from (from
// < 0: the last limit). While a run is going on the conversation, History
// returns the stored messages before the run plus the run's input; the
// run's new turns stream over its events until it ends.
func (s *Server) History(ctx context.Context, id string, from, limit int) (History, error) {
	if s.cfg.Store == nil {
		return History{}, fail(ErrNotFound, "the server keeps no conversations")
	}
	if err := agent.ValidateSessionID(id); err != nil {
		return History{}, err
	}
	if h, ok, err := s.runningHistory(ctx, id, from, limit); ok || err != nil {
		return h, err
	}
	return s.storedHistory(ctx, id, from, limit)
}

func (s *Server) storedHistory(ctx context.Context, id string, from, limit int) (History, error) {
	release, err := s.hold(id, holdRead)
	if err != nil {
		return History{}, err
	}
	defer release()
	if !s.exists(ctx, id) { // Open would create it
		return History{}, fail(ErrNotFound, "no conversation "+id)
	}
	sess, err := s.cfg.Store.Open(ctx, id)
	if err != nil {
		return History{}, err
	}
	defer func() { _ = sess.Close() }()
	msgs := sess.Messages()
	from, end := page(len(msgs), from, limit)
	out := History{From: from, Total: len(msgs), Messages: make([]HistoryMessage, 0, end-from)}
	for i := from; i < end; i++ {
		out.Messages = append(out.Messages, historyMessage(i, msgs[i]))
	}
	return out, nil
}

// LastInput is the person's last message in conversation, at index (the
// one the page shows, so that one changed since is not sent in its place),
// as they sent it: without the context the agent added to it, which a run
// adds afresh. Sent again, it tries that turn once more; the history keeps
// the first try, so the model knows what it already did.
func (s *Server) LastInput(ctx context.Context, id string, index int) (agent.Message, error) {
	if id == "" {
		return agent.Message{}, fail(ErrInput, "again needs the conversation")
	}
	if err := s.checkConversation(id); err != nil {
		return agent.Message{}, err
	}
	release, err := s.hold(id, holdRead)
	if err != nil {
		return agent.Message{}, err
	}
	defer release()
	if !s.exists(ctx, id) { // Open would create it
		return agent.Message{}, fail(ErrNotFound, "no conversation "+id)
	}
	sess, err := s.cfg.Store.Open(ctx, id)
	if err != nil {
		return agent.Message{}, err
	}
	defer func() { _ = sess.Close() }()
	return lastSent(sess.Messages(), index)
}

// lastSent is msgs' last user message, at index, without the context
// added to it; never an earlier one, nor a notice (not the person's).
func lastSent(msgs []agent.Message, index int) (agent.Message, error) {
	last := -1
	for i := len(msgs) - 1; i >= 0 && last < 0; i-- {
		if msgs[i].Role == agent.RoleUser {
			last = i
		}
	}
	switch {
	case last < 0:
		return agent.Message{}, fail(ErrInput, "the conversation has no message to send again")
	case last != index:
		return agent.Message{}, fail(ErrBusy, "the conversation changed: its last message is another")
	case msgs[last].Notice():
		return agent.Message{}, fail(ErrInput, "the last message is a notice, not one the person sent")
	}
	msg := msgs[last].Clone()
	msg.At = time.Time{} // sent again now: the agent stamps it anew
	msg.Parts = slices.DeleteFunc(msg.Parts, agent.Part.Added)
	if len(msg.Parts) == 0 {
		return agent.Message{}, fail(ErrInput, "the last message has nothing to send again")
	}
	return msg, nil
}

func (s *Server) runningJob(conversation string) *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.runs {
		if conversation != "" && strings.EqualFold(j.conversation, conversation) && !j.finished() {
			return j
		}
	}
	return nil
}

func (s *Server) runningHistory(ctx context.Context, id string, from, limit int) (History, bool, error) {
	j := s.runningJob(id)
	if j == nil {
		return History{}, false, nil
	}
	select {
	case <-j.ready:
	case <-ctx.Done():
		return History{}, false, ctx.Err()
	}
	j.mu.Lock()
	msgs := j.history
	active := j.ended.IsZero() && msgs != nil
	j.mu.Unlock()
	if !active {
		return History{}, false, nil
	}
	from, end := page(len(msgs), from, limit)
	return History{From: from, Total: len(msgs), Messages: slices.Clone(msgs[from:end])}, true, nil
}

// page is the range of a page of limit of total messages from from
// (from < 0: the last page).
func page(total, from, limit int) (int, int) {
	if limit <= 0 || limit > maxHistory {
		limit = defaultHistory
	}
	if from < 0 {
		from = max(total-limit, 0)
	}
	from = min(from, total)
	return from, min(from+limit, total)
}

// compactionOf is m's part in a compaction: "asked", "summary" or "".
func compactionOf(m agent.Message) string {
	switch {
	case agent.CompactAsked(m):
		return "asked"
	case agent.CompactionOf(m) != "":
		return "summary"
	}
	return ""
}

func historyMessage(i int, m agent.Message) HistoryMessage {
	h := HistoryMessage{Index: i, Role: m.Role, Text: m.Text(), Attachments: attachments(m.Parts), Work: workOf(m.Parts), Mentions: mentionsOf(m.Parts), Sent: sentPaths(m.Parts), At: m.At,
		Model: m.Model, Provider: m.Provider, Switched: m.Switched, Searches: wireSearches(m.Parts), Cost: m.Cost, Notice: m.Notice(), Recalled: wireMemories(agent.RecalledMemories(m)), Summarized: m.Summarized}
	h.Compaction = compactionOf(m)
	for _, c := range m.Calls {
		h.Calls = append(h.Calls, wireCall{ID: c.ID, Name: c.Name, Input: c.Input})
	}
	if r := m.Result; r != nil {
		h.Result = &HistoryResult{CallID: r.CallID, Content: r.Content, IsError: r.IsError}
		h.Attachments = append(h.Attachments, attachments(r.Images)...)
	}
	return h
}

func attachments(parts []agent.Part) []Attachment {
	var out []Attachment
	for _, p := range parts {
		switch {
		case p.Attached():
			out = append(out, Attachment{Type: p.Type, MIME: p.MIME, Bytes: int64(len(p.Data))})
		case isSent(p):
			out = append(out, sentAttachment(p))
		}
	}
	return out
}

// sentPaths are where the things sent in parts are kept.
func sentPaths(parts []agent.Part) []string {
	var out []string
	for _, p := range parts {
		if !isSent(p) && (p.Type != agent.PartContext || p.Source != attachedImage) {
			continue
		}
		if at := sentField(p, "Path"); at != "" {
			out = append(out, at)
		}
	}
	return out
}

// shown says a part is one of a message's attachments, in its order.
func shown(p agent.Part) bool {
	return p.Attached() || isSent(p)
}

// files are m's attachments, in their order (the message's own, then its
// tool result's).
func files(m agent.Message) []agent.Part {
	var out []agent.Part
	for _, p := range m.Parts {
		if shown(p) {
			out = append(out, p)
		}
	}
	if m.Result != nil {
		for _, p := range m.Result.Images {
			if p.Attached() {
				out = append(out, p)
			}
		}
	}
	return out
}

// ConversationChange is what an app changes of a conversation's labels:
// a field left nil stays as it is.
type ConversationChange struct {
	// Title, empty, removes it.
	Title    *string `json:"title,omitempty"`
	Pinned   *bool   `json:"pinned,omitempty"`
	Archived *bool   `json:"archived,omitempty"`
	// Project moves it to a project (the host's name), or out of one ("").
	Project *string `json:"project,omitempty"`
	// Mode sets how much its runs do without asking (Labels.Mode), ""
	// the host's own; a run going takes it from its next call.
	Mode *agent.Mode `json:"mode,omitempty"`
	// Model sets the model its runs answer with, provider:model
	// (Labels.Model), "" the host's choice; a run going keeps its own.
	Model *string `json:"model,omitempty"`
	// Thinking sets how much its text models think (Labels.Thinking), ""
	// the host's choice; a run going keeps its own.
	Thinking *string `json:"thinking,omitempty"`
	// Media sets the models of its generations by kind (Labels.Media):
	// a kind with "" goes back to the host's choice, a kind left out stays;
	// a run going keeps its own.
	Media map[string]string `json:"media,omitempty"`
	// Memory turns its memory off ("off") or back as the host has it
	// (""), Labels.Memory; a run going keeps its own.
	Memory *string `json:"memory,omitempty"`
	// Hidden takes it off the app's sidebar (true), until worked on
	// again, or puts it back (false); off it, it is pinned no more.
	Hidden *bool `json:"hidden,omitempty"`
	// Opened (true) says the person opened it now (Labels.Opened): the
	// sidebar puts it first, as it does a place opened.
	Opened bool `json:"opened,omitempty"`
	// at is when the change is made: the time a chat hidden keeps.
	at time.Time
}

// ChangeConversation changes a conversation's title, pin, project, mode,
// model, thinking, media or memory.
func (s *Server) ChangeConversation(ctx context.Context, id string, c ConversationChange) error {
	return s.changeConversationIf(ctx, id, c, s.exists)
}

// changeConversationIf is ChangeConversation, with exists saying the
// conversation is there (a batch reads the list once for all of them).
func (s *Server) changeConversationIf(ctx context.Context, id string, c ConversationChange, exists func(context.Context, string) bool) error {
	if err := agent.ValidateSessionID(id); err != nil {
		return err
	}
	if err := c.check(); err != nil {
		return err
	}
	c.at = s.now()
	if c.Project != nil {
		if err := s.checkProject(ctx, *c.Project); err != nil {
			return err
		}
	}
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if !ok {
		return fail(ErrNotFound, "the server keeps no conversation labels")
	}
	release, err := s.hold(id, holdLabel)
	if err != nil {
		return err
	}
	defer release()
	if !exists(ctx, id) {
		return fail(ErrNotFound, "no conversation "+id)
	}
	return ls.Label(ctx, id, c.apply)
}

// check: c changes something, and its project is a name.
func (c ConversationChange) check() error {
	switch {
	case c.empty():
		return fail(ErrInput, "nothing to change: give a title, pinned, archived, project, mode, model, thinking, media, memory, hidden or opened")
	case c.badChoice() != "":
		return fail(ErrInput, c.badChoice())
	case c.Project != nil && (agent.Labels{Project: *c.Project}).Check() != nil:
		return fail(ErrInput, "bad project name")
	}
	return nil
}

// badChoice says what is wrong with c's mode, model, thinking, media or
// memory, "" for nothing.
func (c ConversationChange) badChoice() string {
	switch {
	case c.Mode != nil && !agent.LabelMode(*c.Mode):
		return "bad mode: default, accept-edits, plan or none"
	case c.Model != nil && !agent.LabelModel(*c.Model):
		return "bad model: provider:model or none"
	case c.Thinking != nil && !agent.LabelThinking(*c.Thinking):
		return "bad thinking: auto, low, medium, high, extra, max or none"
	case c.Memory != nil && !agent.LabelMemory(*c.Memory):
		return "bad memory: off or none"
	}
	return c.badWork()
}

// badWork says what is wrong with c's media, "" for nothing.
func (c ConversationChange) badWork() string {
	switch {
	case !agent.LabelMedia(withoutCleared(c.Media)):
		return "bad media: image, video or audio, each provider:model or none"
	}
	return ""
}

// empty: c changes nothing.
func (c ConversationChange) empty() bool {
	return c.Title == nil && c.Pinned == nil && c.Archived == nil && c.Project == nil && c.Hidden == nil && !c.Opened && c.noChoices()
}

// noChoices: c changes none of the person's choices for the runs.
func (c ConversationChange) noChoices() bool {
	return c.Mode == nil && c.Model == nil && c.Thinking == nil && len(c.Media) == 0 && c.Memory == nil
}

// withoutCleared is media without the kinds set back to the host's choice
// (""), which are checked as kinds alone.
func withoutCleared(media map[string]string) map[string]string {
	out := map[string]string{}
	for kind, model := range media {
		switch {
		case model != "":
			out[kind] = model
		case !slices.Contains(agent.MediaKinds, kind):
			out[kind] = "-" // a kind that is none: bad
		}
	}
	return out
}

// place: pinned, a conversation is back in the list, and on the
// sidebar; archived, it leaves the top of it too: never both (one
// archived and pinned would come back pinned).
func (c ConversationChange) place(l *agent.Labels) {
	if c.Pinned != nil {
		l.Pinned = *c.Pinned
		if l.Pinned {
			l.Archived, l.Hidden = false, time.Time{}
		}
	}
	c.hide(l)
	if c.Opened {
		l.Opened = c.at
	}
	if c.Archived != nil {
		l.Archived = *c.Archived
		if l.Archived {
			l.Pinned = false
		}
	}
}

// hide takes the conversation off the sidebar, at c's time, unpinned;
// or puts it back.
func (c ConversationChange) hide(l *agent.Labels) {
	switch {
	case c.Hidden == nil:
	case *c.Hidden:
		l.Hidden, l.Pinned = c.at, false
	default:
		l.Hidden = time.Time{}
	}
}

// apply makes the change on l.
func (c ConversationChange) apply(l *agent.Labels) {
	if c.Title != nil {
		l.Title, l.Titled, l.Given = *c.Title, true, "" // the person's, even when it says the same
	}
	c.place(l)
	if c.Project != nil {
		l.Project = *c.Project
	}
	if c.Mode != nil {
		l.Mode = *c.Mode
	}
	if c.Model != nil {
		l.Model = *c.Model
	}
	if c.Thinking != nil {
		l.Thinking = *c.Thinking
	}
	if c.Memory != nil {
		l.Memory = *c.Memory
	}
	applyMedia(l, c.Media)
}

// applyMedia sets l's media from a change: "" takes a kind back to the
// host's choice.
func applyMedia(l *agent.Labels, media map[string]string) {
	for kind, model := range media {
		if model == "" {
			delete(l.Media, kind)
			continue
		}
		if l.Media == nil {
			l.Media = map[string]string{}
		}
		l.Media[kind] = model
	}
	if len(l.Media) == 0 {
		l.Media = nil
	}
}

// DeleteConversation removes a stored conversation that has no run going.
func (s *Server) DeleteConversation(ctx context.Context, id string) error {
	return s.deleteConversationIf(ctx, id, s.exists)
}

// deleteConversationIf is DeleteConversation, with exists saying the
// conversation is there.
func (s *Server) deleteConversationIf(ctx context.Context, id string, exists func(context.Context, string) bool) error {
	if err := agent.ValidateSessionID(id); err != nil {
		return err
	}
	if s.cfg.Store == nil {
		return fail(ErrNotFound, "no conversation "+id)
	}
	release, err := s.hold(id, holdExclude)
	if err != nil {
		return err
	}
	defer release()
	if !exists(ctx, id) {
		return fail(ErrNotFound, "no conversation "+id)
	}
	if err := s.cfg.Store.Delete(ctx, id); err != nil {
		return err
	}
	if s.cfg.Artifacts != nil {
		// Its artifacts leave the list (their files stay); the
		// conversation is gone whatever happens here.
		_ = s.cfg.Artifacts.RemoveScope(ctx, id)
	}
	if s.cfg.Deleted != nil {
		s.cfg.Deleted(id)
	}
	return nil
}

func (s *Server) exists(ctx context.Context, id string) bool {
	has, err := s.presence(ctx)
	return err == nil && has(ctx, id)
}

// labelRun marks a conversation with the profile of the run starting on
// it, and gives a new one its title from its first message: the words
// the user wrote, or what they attached. A new one starts with no answer
// kept (Allowed): labels a conversation of the same id left are not its.
// Only that is worth failing the run for.
func (s *Server) labelRun(ctx context.Context, id string, j *job, conv agent.Conversation, input agent.Message) error {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if !ok || id == "" {
		return nil
	}
	fresh := len(conv.Messages()) == 0
	title := ""
	if fresh {
		title = firstTitle(input)
	}
	err := ls.Label(ctx, id, func(l *agent.Labels) { runLabels(l, fresh, title, j) })
	if err != nil && fresh {
		return fail(ErrInput, "cannot start the conversation's labels: "+userMessage(err))
	}
	return nil
}

// runLabels marks l for a run: its agent, the project asked if any, out
// of the archived ones; a
// new conversation's title, mode and model, and no answer kept from
// before. A conversation going on changes its mode and model with
// ChangeConversation only.
func runLabels(l *agent.Labels, fresh bool, title string, j *job) {
	l.Profile = j.profile
	// a message to one archived brings it back to the list, as a mail's
	// answer does: never new messages in a conversation nobody sees
	l.Archived = false
	if j.project != "" {
		l.Project = j.project
	}
	if l.Title == "" {
		l.Title = title
	}
	if fresh {
		// a new conversation's title is its message's, to be written
		// short: never one a conversation of the same id left
		l.Title, l.Titled, l.Given = title, false, ""
		// labels a conversation of the same id left are not its; its mode
		// is the one asked with its first message, else the host's
		l.Allowed, l.Mode, l.Model, l.Thinking = nil, j.mode, j.askedModel, j.askedThinking
		l.Memory = j.askedMemory
		l.Media = maps.Clone(j.askedMedia)
	}
}

// projectOf is the project of a run: the one asked, which must be the
// conversation's when it has one; else the conversation's.
func (s *Server) projectOf(ctx context.Context, conversation, asked string) (string, error) {
	if err := s.checkProject(ctx, asked); err != nil {
		return "", err
	}
	if conversation == "" || s.cfg.Store == nil {
		return asked, nil
	}
	has, err := s.conversationProject(ctx, conversation)
	switch {
	case err != nil:
		return "", err
	case asked == "":
		return s.checkedProject(ctx, has)
	case has != "" && has != asked:
		return "", fail(ErrInput, "the conversation belongs to another project")
	}
	return asked, nil
}

func (s *Server) checkedProject(ctx context.Context, id string) (string, error) {
	if err := s.checkProject(ctx, id); err != nil {
		return "", err
	}
	return id, nil
}

// checkProject: a project named is a name, and the host takes it.
func (s *Server) checkProject(ctx context.Context, project string) error {
	if project == "" {
		return nil
	}
	if (agent.Labels{Project: project}).Check() != nil {
		return fail(ErrInput, "bad project name")
	}
	if s.cfg.CheckProject != nil {
		if err := s.cfg.CheckProject(ctx, project); err != nil {
			return fail(ErrInput, userMessage(err))
		}
	}
	return nil
}

// conversationProject is the project a stored conversation is on, "" for
// none, a conversation not there yet, or a store without labels.
func (s *Server) conversationProject(ctx context.Context, conversation string) (string, error) {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if !ok {
		return "", nil
	}
	l, err := ls.Labels(ctx, conversation)
	return l.Project, err
}

// memoryOf is whether a run remembers: off asked, else its
// conversation's (as the host does for a store without labels).
func (s *Server) memoryOf(ctx context.Context, conversation, asked string) (string, error) {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if asked != "" || conversation == "" || !ok {
		return asked, nil
	}
	l, err := ls.Labels(ctx, conversation)
	return l.Memory, err
}

// thinkingOf is a run's thinking level: the one asked, else its
// conversation's (none for a store without labels).
func (s *Server) thinkingOf(ctx context.Context, conversation, asked string) (string, error) {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if asked != "" || conversation == "" || !ok {
		return asked, nil
	}
	l, err := ls.Labels(ctx, conversation)
	return l.Thinking, err
}

// modelOf is the model of a run: the one asked, else its conversation's
// (none for a store without labels).
func (s *Server) modelOf(ctx context.Context, conversation, asked string) (string, error) {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if asked != "" || conversation == "" || !ok {
		return asked, nil
	}
	l, err := ls.Labels(ctx, conversation)
	return l.Model, err
}

// mediaOf are the models of a run's generations: those asked, else its
// conversation's (none for a store without labels).
func (s *Server) mediaOf(ctx context.Context, conversation string, asked map[string]string) (map[string]string, error) {
	ls, ok := s.cfg.Store.(agent.LabelStore)
	if len(asked) > 0 || conversation == "" || !ok {
		return asked, nil
	}
	l, err := ls.Labels(ctx, conversation)
	return l.Media, err
}

// firstTitle is a new conversation's title from its first message, a key
// in it as dots: a title is kept, and read in the list.
func firstTitle(input agent.Message) string { return redact.Dots(rawTitle(input)) }

func rawTitle(input agent.Message) string {
	if title := input.Text(); strings.TrimSpace(title) != "" {
		return title
	}
	switch a := attachments(input.Parts); {
	case len(a) == 0:
		return ""
	case a[0].Type == agent.PartDocument:
		return "PDF document"
	case a[0].Type == agent.PartVideo:
		return "Video"
	case a[0].Type == agent.PartAudio:
		return "Audio"
	case a[0].Type == "link":
		return a[0].URL
	case a[0].Name != "":
		return a[0].Name
	}
	return "Image"
}

// HTTP handlers.

func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	list, err := s.Conversations(r.Context())
	if err != nil {
		failure(w, status(err), err)
		return
	}
	q := r.URL.Query()
	by, err := conversationOrder(q.Get("sort"))
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	list, gone := filterConversations(list, q)
	w.Header().Set("X-Archived-Count", strconv.Itoa(gone))
	sortConversations(list, by)
	offset, limit, err := ListPage(q)
	if err != nil {
		failure(w, http.StatusBadRequest, err)
		return
	}
	// the count before the page: the app's pages are numbered from it
	w.Header().Set("X-Total-Count", strconv.Itoa(len(list)))
	respond(w, http.StatusOK, Page(list, offset, limit))
}

// filterConversations keeps the conversations of list a query names:
// the archived ones (archived=true), the others, or both (archived=any:
// the app's search), those of a project
// (project=, "" none), pinned or not (pinned=), whose title holds q's
// words; archived is how many are archived, for the app's switch to them.
func filterConversations(list []ConversationInfo, q url.Values) (kept []ConversationInfo, archived int) {
	which := q.Get("archived")
	list = keep(list, func(c ConversationInfo) bool {
		if c.Archived {
			archived++
		}
		return which == "any" || c.Archived == (which == "true")
	})
	if p, ok := q["project"]; ok { // ?project= : those of none
		list = keep(list, func(c ConversationInfo) bool { return c.Project == p[0] })
	}
	if v := q.Get("pinned"); v != "" { // the sidebar: the pinned, then the latest others
		pinned := v == "true"
		list = keep(list, func(c ConversationInfo) bool { return c.Pinned == pinned })
	}
	has := match.Finder(q.Get("q"))
	return keep(list, func(c ConversationInfo) bool { return has(cmp.Or(c.Title, c.ID)) }), archived
}

// conversationOrder reads ?sort= of the conversations: "" is "changed".
func conversationOrder(word string) (string, error) {
	switch word {
	case "", "changed":
		return "changed", nil
	case "created", "name":
		return word, nil
	}
	return "", fail(ErrInput, "sort is changed, created or name")
}

// sortConversations sorts list, the pinned first as ever: the latest
// changed first, the latest made first, or by title as a person reads it
// (case and accents aside); ties keep the latest changed first.
func sortConversations(list []ConversationInfo, by string) {
	slices.SortStableFunc(list, func(a, b ConversationInfo) int {
		if a.Archived != b.Archived { // both asked: the archived last
			if b.Archived {
				return -1
			}
			return 1
		}
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		n := 0
		switch by {
		case "created":
			n = b.Created.Compare(a.Created)
		case "name":
			n = collation.Compare(cmp.Or(a.Title, a.ID), cmp.Or(b.Title, b.ID))
		}
		if n == 0 {
			n = b.Updated.Compare(a.Updated)
		}
		return n
	})
}

// oneConversation is a conversation's line of the list, without the list:
// the app's open chat when it is not among the latest.
func (s *Server) oneConversation(w http.ResponseWriter, r *http.Request) {
	list, err := s.Conversations(r.Context())
	if err != nil {
		failure(w, status(err), err)
		return
	}
	id := r.PathValue("id")
	for _, c := range list {
		if c.ID == id {
			respond(w, http.StatusOK, c)
			return
		}
	}
	failure(w, http.StatusNotFound, fail(ErrNotFound, "no conversation "+id))
}

// maxListPage bounds a page of a list.
const maxListPage = 200

// ListPage reads a list's page from ?offset= and ?limit= (the app's
// lists: conversations, projects): limit 0 is the whole list.
func ListPage(q url.Values) (offset, limit int, err error) {
	if v := q.Get("offset"); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return 0, 0, fail(ErrInput, "offset is a number of items, from 0")
		}
	}
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxListPage {
			return 0, 0, fail(ErrInput, "limit is a number of items, from 1 to 200")
		}
	}
	return offset, limit, nil
}

// Page is list's page: limit items from offset (limit 0: all of them
// from it); an offset past the end is an empty page, never nil (JSON
// null), whose length the app reads.
func Page[T any](list []T, offset, limit int) []T {
	if list == nil {
		return []T{}
	}
	start := min(max(offset, 0), len(list))
	end := len(list)
	if limit > 0 {
		end = start + min(limit, len(list)-start) // offset+limit could overflow
	}
	return list[start:end]
}

// keep is the conversations of list that ok keeps, in its order.
func keep(list []ConversationInfo, ok func(ConversationInfo) bool) []ConversationInfo {
	kept := list[:0]
	for _, c := range list {
		if ok(c) {
			kept = append(kept, c)
		}
	}
	return kept
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	from, limit := -1, 0
	q := r.URL.Query()
	if v := q.Get("from"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			failure(w, http.StatusBadRequest, fail(ErrInput, "from is a message index, from 0"))
			return
		}
		from = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			failure(w, http.StatusBadRequest, fail(ErrInput, "limit is a number of messages, from 1"))
			return
		}
		limit = n
	}
	h, err := s.History(r.Context(), r.PathValue("id"), from, limit)
	if err != nil {
		failure(w, status(err), err)
		return
	}
	respond(w, http.StatusOK, h)
}

func (s *Server) changeConversation(w http.ResponseWriter, r *http.Request) {
	var in ConversationChange
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.ChangeConversation(r.Context(), r.PathValue("id"), in); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteConversation(w http.ResponseWriter, r *http.Request) {
	if err := s.DeleteConversation(r.Context(), r.PathValue("id")); err != nil {
		failure(w, status(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// storeStatus maps the store's errors.
func storeStatus(err error) (int, bool) {
	switch {
	case errors.HasCode(err, agent.ErrSessionBusy):
		return http.StatusConflict, true
	case errors.HasCode(err, agent.ErrSessionInput):
		return http.StatusBadRequest, true
	}
	return 0, false
}
