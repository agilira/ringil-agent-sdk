// session.go: conversations that outlive a run, and the stores that keep them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// Conversation is the history an agent reads and extends. The loop appends
// every message as soon as it exists (the user input, the model's message
// before any tool runs, each tool result after it runs), so a crash leaves a
// record of what was asked and done.
type Conversation interface {
	// Messages returns the history so far.
	Messages() []Message
	// Append records messages. An error stops the run before any further
	// effect.
	Append(ctx context.Context, msgs ...Message) error
}

// RunGuard is implemented by conversations that admit one run at a time.
// Two runs on one conversation would each take the other's in-flight calls
// for interrupted ones, so the agent refuses to start a second run on a
// conversation that implements RunGuard and is busy. Both built-in
// conversations and the file sessions implement it.
type RunGuard interface {
	// BeginRun marks the conversation busy, or fails with ErrSessionBusy.
	// The returned function ends the run.
	BeginRun() (end func(), err error)
}

// Session is a stored conversation, held exclusively until Close.
type Session interface {
	Conversation
	ID() string
	Close() error
}

// Store opens, lists and deletes sessions. Implementations live in their
// own packages (session/file, session/mem). A resumed session's history
// reaches the model as it is: the host trusts the store it reads.
type Store interface {
	// Open returns the session with id, creating it if absent. It fails
	// with ErrSessionBusy if another holder has it open.
	Open(ctx context.Context, id string) (Session, error)
	List(ctx context.Context) ([]SessionInfo, error)
	Delete(ctx context.Context, id string) error
}

// SessionInfo describes a stored session.
type SessionInfo struct {
	ID      string
	Updated time.Time
	// Created is when the session was made, as far as the store knows
	// (the file store: its file's birth, where the system keeps one);
	// Updated when it does not.
	Created time.Time
	Size    int64
	// Title, Pinned, Archived, Profile, Project, Mode, Model, Thinking,
	// Media, Memory, Hidden and Opened are the session's Labels, set by the host (LabelStore): zero
	// when none were.
	Title string
	// Titled: the title was written (Labels.Titled), not the first
	// message's words standing in.
	Titled   bool
	Pinned   bool
	Archived bool
	Profile  string
	Project  string
	Mode     Mode
	Model    string
	Thinking string
	Media    map[string]string
	Memory   string
	Hidden   time.Time
	Opened   time.Time
}

// Labels are what a host keeps of a session beside its history, for a
// list of conversations to show without reading them.
type Labels struct {
	// Title is cleaned (CleanTitle) when stored.
	Title string `json:"title,omitempty"`
	// Titled says the title was written, by the person or for them (a
	// short one after the first message), not taken from the first
	// message: a title written is never replaced by one made.
	Titled bool `json:"titled,omitempty"`
	// Given is the title last written for the person: the same as Title,
	// no title of their own is lost by writing a better one.
	Given string `json:"given,omitempty"`
	// Pinned keeps the session at the top of the list.
	Pinned bool `json:"pinned,omitempty"`
	// Archived keeps the session out of the list, in the archived ones.
	Archived bool `json:"archived,omitempty"`
	// Profile is the agent that answered last, by the host's name: 0-64
	// letters, digits, - and _.
	Profile string `json:"profile,omitempty"`
	// Project is the project it works on, by the host's name: 1-80
	// letters, digits, . _ -, from a letter or digit; "" for none.
	Project string `json:"project,omitempty"`
	// Allowed are the allow rules the person's answers kept for this
	// session ("yes, in this conversation"), by asker: "" the agent, else
	// a worker's name. They go with the session: deleted, exported and
	// imported with it.
	Allowed map[string][]string `json:"allowed,omitempty"`
	// Mode is how much runs of this session do without asking (the
	// person's choice in a chat): "" the host's own, else default
	// (Manual) or accept-edits (Auto). Never bypass: a label cannot turn
	// the approvals off.
	Mode Mode `json:"mode,omitempty"`
	// Model is the model the person chose for this session's answers, as
	// provider:model (the host's names): "" lets the host choose (its
	// router). The host decides what it does with a model it does not have.
	Model string `json:"model,omitempty"`
	// Thinking is how much the session's text models think, the person's
	// choice (one of ThinkingLevels): "" lets the host choose (its
	// agent's level).
	Thinking string `json:"thinking,omitempty"`
	// Media are the models the person chose for this session's
	// generations, by kind (MediaKinds), as provider:model: a kind left
	// out lets the host choose. The host never makes it with another in
	// the chosen one's place: their prices differ.
	Media map[string]string `json:"media,omitempty"`
	// Memory is whether the session's runs remember (the person's
	// choice): "" as the host does, MemoryOff with no memory at all, none
	// recalled nor kept.
	Memory string `json:"memory,omitempty"`
	// Hidden is when the person took the session off the app's sidebar:
	// it is back there once worked on after (16/12); zero, never taken off.
	Hidden time.Time `json:"hidden,omitzero"`
	// Opened is when the person last opened the session: the app's
	// sidebar puts it first as if worked on then (21/12, Antonio: a chat
	// in no place opened stayed down, a place opened went up).
	Opened time.Time `json:"opened,omitzero"`
}

// MemoryOff is a session's Memory without memory.
const MemoryOff = "off"

// LabelMemory: m may be a session's Memory ("" the host's way).
func LabelMemory(m string) bool { return m == "" || m == MemoryOff }

// MediaKinds are the kinds of generation a session chooses a model for.
var MediaKinds = []string{"image", "video", "audio"}

// WorkKinds are what a message may ask to make, in the order the app
// offers them: a document, a presentation, a spreadsheet, an illustration
// drawn in code, motion graphics made in HTML, a web page of any use (a
// site, a web app, an email: one kind, 24/12), a dashboard (16/12: an
// image, a video or music is asked in words).
var WorkKinds = []string{"document", "presentation", "spreadsheet", "illustration", "animation", "web", "dashboard"}

// LabelMedia: m may be a session's Media (kinds of MediaKinds, each a
// provider:model).
func LabelMedia(m map[string]string) bool {
	for kind, model := range m {
		if !slices.Contains(MediaKinds, kind) || model == "" || !LabelModel(model) {
			return false
		}
	}
	return true
}

// LabelWork: w may be what a message asks to make ("" anything).
func LabelWork(w string) bool { return w == "" || slices.Contains(WorkKinds, w) }

// ThinkingLevels are the levels of thinking, from the least: each host
// says them in its models' words.
var ThinkingLevels = []string{"low", "medium", "high", "extra", "max"}

// ThinkingAuto is a session's choice of each model's own way, over a
// level its host would give it.
const ThinkingAuto = "auto"

// LabelThinking: t may be a session's Thinking ("" the host's choice).
func LabelThinking(t string) bool {
	return t == "" || t == ThinkingAuto || slices.Contains(ThinkingLevels, t)
}

// Bounds of Labels.Allowed: at most MaxAllowedRules rules of MaxAllowedRule
// bytes for each of MaxAllowedAskers, MaxAllowedBytes in all.
const (
	MaxAllowedAskers = 16
	MaxAllowedRules  = 64
	MaxAllowedRule   = 512
	MaxAllowedBytes  = 16 << 10
)

// IsZero: no label at all (a store keeps no file for it).
func (l Labels) IsZero() bool {
	return l.Title == "" && !l.Pinned && !l.Archived && l.Profile == "" && l.Project == "" && len(l.Allowed) == 0 && l.noChoices() && l.Hidden.IsZero() && l.Opened.IsZero()
}

// noChoices: the person chose nothing for the session's runs.
func (l Labels) noChoices() bool {
	return l.Mode == "" && l.Model == "" && l.Thinking == "" && len(l.Media) == 0 && l.Memory == ""
}

// Check validates labels as a store keeps them.
func (l Labels) Check() error {
	if !validProfile.MatchString(l.Profile) {
		return inputError("a session's profile is 0-64 letters, digits, - and _")
	}
	if !validProject.MatchString(l.Project) {
		return inputError("a session's project is 1-80 letters, digits, . _ -, from a letter or digit, or none")
	}
	if !LabelMode(l.Mode) {
		return inputError("a session's mode is default, accept-edits, plan or none")
	}
	if !LabelModel(l.Model) {
		return inputError("a session's model is provider:model (a provider of 1-64 a-z, 0-9, _ -, a model of 1-256 printable characters) or none")
	}
	if !LabelThinking(l.Thinking) {
		return inputError("a session's thinking is auto, low, medium, high, extra, max or none")
	}
	if !LabelMedia(l.Media) {
		return inputError("a session's media are image, video or audio, each provider:model")
	}
	if !LabelMemory(l.Memory) {
		return inputError("a session's memory is off or none")
	}
	return checkAllowed(l.Allowed)
}

// LabelMode: m may be a session's Mode ("" the host's, default,
// accept-edits, plan: it only narrows; never bypass).
func LabelMode(m Mode) bool {
	switch m {
	case "", ModeDefault, ModeAcceptEdits, ModePlan:
		return true
	}
	return false
}

// LabelModel: m may be a session's Model ("" the host's choice, else
// provider:model).
func LabelModel(m string) bool { return utf8.ValidString(m) && validModel.MatchString(m) }

func checkAllowed(allowed map[string][]string) error {
	if len(allowed) > MaxAllowedAskers {
		return inputError("a session keeps the answers of at most 16 askers")
	}
	total := 0
	for asker, rules := range allowed {
		if !validAsker.MatchString(asker) || len(rules) > MaxAllowedRules {
			return inputError("a session's allowed rules are at most 64 for each asker, by a name of 0-64 letters, digits, spaces, _ . -")
		}
		n, err := allowedBytes(asker, rules)
		if err != nil {
			return err
		}
		if total += n; total > MaxAllowedBytes {
			return inputError("a session's allowed rules are at most 16 KiB in all")
		}
	}
	return nil
}

// allowedBytes checks an asker's rules and says how much they take.
func allowedBytes(asker string, rules []string) (int, error) {
	n := 0
	for _, r := range rules {
		if _, err := ParseRule(EffectAllow, r); err != nil || len(r) > MaxAllowedRule {
			return 0, inputError("a session's allowed rule does not parse: " + r)
		}
		n += len(asker) + len(r)
	}
	return n, nil
}

var (
	validProfile = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)
	validProject = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]{0,79})?$`)
	// a model: shown characters (no control, format, line or paragraph
	// separator), no space at its ends
	validModel = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]{0,63}:[^\p{C}\p{Zl}\p{Zp}\s]([^\p{C}\p{Zl}\p{Zp}]{0,254}[^\p{C}\p{Zl}\p{Zp}\s])?)?$`)
	validAsker = regexp.MustCompile(`^[A-Za-z0-9 _.-]{0,64}$`)
)

// LabelStore is a Store that keeps Labels for each session, beside its
// history (session/file does).
type LabelStore interface {
	Store
	// Label changes the labels of the session id: change edits the
	// current ones, and the result, cleaned and checked, is written whole.
	// The changes of one store are made one at a time.
	Label(ctx context.Context, id string, change func(*Labels)) error
	// Labels reads the labels of the session id: zero for none.
	Labels(ctx context.Context, id string) (Labels, error)
}

// MaxTitle bounds a session's title, in bytes.
const MaxTitle = 120

// CleanTitle is title as a list shows it: one line, no control
// characters, spaces folded, at most MaxTitle bytes cut at a word where
// it can.
func CleanTitle(title string) string {
	title = strings.ToValidUTF8(title, "")
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, title)
	title = strings.Join(strings.Fields(title), " ")
	if len(title) <= MaxTitle {
		return title
	}
	cut := MaxTitle - len("…")
	for cut > 0 && !utf8.RuneStart(title[cut]) {
		cut--
	}
	if sp := strings.LastIndexByte(title[:cut], ' '); sp > MaxTitle/2 {
		cut = sp
	}
	return strings.TrimSpace(title[:cut]) + "…"
}

// Session error codes.
const (
	// ErrSessionInput: the session ID is not valid.
	ErrSessionInput errors.ErrorCode = "SESSION_INPUT"
	// ErrSessionBusy: another process or run holds the session.
	ErrSessionBusy errors.ErrorCode = "SESSION_BUSY"
	// ErrSessionCorrupt: the stored session is damaged or was altered.
	ErrSessionCorrupt errors.ErrorCode = "SESSION_CORRUPT"
	// ErrSessionIncomplete: with StrictResume, the session ended in the
	// middle of tool calls.
	ErrSessionIncomplete errors.ErrorCode = "SESSION_INCOMPLETE"
	// ErrSessionIO: the store could not read or write.
	ErrSessionIO errors.ErrorCode = "SESSION_IO"
)

var sessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// inputError is a refusal of what the caller sent: its message is for
// them (an API answers it as it is).
func inputError(msg string) error { return errors.New(ErrSessionInput, msg).WithUserMessage(msg) }

// ValidateSessionID accepts 1-64 letters, digits, '_' and '-'. IDs become
// file names, so nothing that could leave the store's directory is allowed.
func ValidateSessionID(id string) error {
	if !sessionID.MatchString(id) {
		return inputError("session ID must be 1-64 letters, digits, _ or -")
	}
	return nil
}

// ValidateHistory checks the structure of a stored history: known roles,
// tool results that answer an earlier call exactly once, and unanswered
// calls only in the last assistant message (an interrupted run).
func ValidateHistory(msgs []Message) error {
	return NewHistoryChecker().Add(msgs...)
}

// HistoryChecker validates a history one batch at a time, so stores can
// refuse a bad Append before writing it instead of discovering at the next
// load that the session can no longer be read.
type HistoryChecker struct {
	open, seen map[string]bool
	count      int
}

// NewHistoryChecker returns a checker for an empty history.
func NewHistoryChecker() *HistoryChecker {
	return &HistoryChecker{open: map[string]bool{}, seen: map[string]bool{}}
}

// Add checks msgs as the continuation of what was added so far. It is all or
// nothing: on error the checker is unchanged.
func (h *HistoryChecker) Add(msgs ...Message) error {
	open := maps.Clone(h.open)
	var added []string
	for i, msg := range msgs {
		for _, call := range msg.Calls {
			if !h.seen[call.ID] {
				added = append(added, call.ID)
			}
		}
		if err := checkMessage(msg, open, h.seen); err != nil {
			for _, id := range added {
				delete(h.seen, id)
			}
			return errors.Wrap(err, ErrSessionCorrupt, "message "+strconv.Itoa(h.count+i))
		}
	}
	h.open, h.count = open, h.count+len(msgs)
	return nil
}

func checkMessage(msg Message, open, seen map[string]bool) error {
	if err := checkAnswered(msg); err != nil {
		return err
	}
	switch msg.Role {
	case RoleUser:
		return checkClosed(open, len(msg.Calls) == 0 && msg.Result == nil)
	case RoleAssistant:
		if err := checkClosed(open, msg.Result == nil); err != nil {
			return err
		}
		return openCalls(msg.Calls, open, seen)
	case RoleSystem:
		return checkClosed(open, plainText(msg))
	case RoleTool:
		return closeCall(msg, open)
	}
	return errors.New(ErrSessionCorrupt, "unknown role")
}

// checkAnswered: who answered is an assistant message's, text of bounded
// length without controls (the app and the terminal show it); a cost is
// also a tool result's (what the tool paid for itself).
func checkAnswered(msg Message) error {
	if !answered(msg) {
		return nil
	}
	if msg.Role == RoleTool && toolCost(msg) {
		return nil
	}
	if msg.Role != RoleAssistant || !shownName(msg.Model, maxModelName) || !shownName(msg.Provider, maxModelName) || !goodSwitches(msg.Switched) || !goodCost(msg.Cost) {
		return errors.New(ErrSessionCorrupt, "who answered is malformed")
	}
	return nil
}

// toolCost: a tool result says only what the tool paid for itself.
func toolCost(msg Message) bool {
	return msg.Model == "" && msg.Provider == "" && len(msg.Switched) == 0 && goodCost(msg.Cost)
}

// answered: msg says who answered, or what it cost.
func answered(msg Message) bool {
	return msg.Model != "" || msg.Provider != "" || len(msg.Switched) > 0 || msg.Cost != 0
}

// goodCost: a cost of 0 to maxCost US dollars, a number.
func goodCost(v float64) bool { return v >= 0 && v <= maxCost }

func goodSwitches(list []ModelSwitch) bool {
	if len(list) > maxSwitches {
		return false
	}
	for _, s := range list {
		if !shownName(s.From, maxModelName) || !shownName(s.To, maxModelName) || !shownName(s.Reason, maxReason) {
			return false
		}
	}
	return true
}

// shownName: s is valid UTF-8 of at most n bytes, without a control
// character.
func shownName(s string, n int) bool {
	return len(s) <= n && utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
}

// closeCall takes a tool result: it answers a call still open.
func closeCall(msg Message, open map[string]bool) error {
	if msg.Result == nil || !open[msg.Result.CallID] || len(msg.Calls) != 0 {
		return errors.New(ErrSessionCorrupt, "tool result without a matching call")
	}
	delete(open, msg.Result.CallID)
	return nil
}

// plainText: msg holds text and neither calls nor a result.
func plainText(msg Message) bool {
	return len(msg.Calls) == 0 && msg.Result == nil && strings.TrimSpace(msg.ModelText()) != ""
}

// checkClosed refuses a new turn while calls are still unanswered: only the
// end of a history may hold an interrupted turn.
func checkClosed(open map[string]bool, wellFormed bool) error {
	if len(open) > 0 || !wellFormed {
		return errors.New(ErrSessionCorrupt, "malformed message or unanswered calls before it")
	}
	return nil
}

func openCalls(calls []ToolCall, open, seen map[string]bool) error {
	for _, call := range calls {
		if call.ID == "" || seen[call.ID] {
			return errors.New(ErrSessionCorrupt, "missing or repeated call ID")
		}
		seen[call.ID], open[call.ID] = true, true
	}
	return nil
}

// pendingCalls returns the calls of the last assistant message that have no
// result: the run that made them stopped before recording what happened.
func pendingCalls(msgs []Message) []ToolCall {
	answered := map[string]bool{}
	for i := len(msgs) - 1; i >= 0; i-- {
		switch msgs[i].Role {
		case RoleTool:
			answered[msgs[i].Result.CallID] = true
		case RoleAssistant:
			var pending []ToolCall
			for _, call := range msgs[i].Calls {
				if !answered[call.ID] {
					pending = append(pending, call)
				}
			}
			return pending
		default:
			return nil
		}
	}
	return nil
}

// interruptedResult is what the model is told about a call whose outcome
// was never recorded. The call is never repeated automatically: it may have
// had its effect before the interruption.
const interruptedResult = "Interrupted before a result was recorded: the action may or may not have happened. " +
	"Check its effects before trying it again."

// NewConversation returns an in-memory conversation starting from history.
// It is safe for concurrent use.
func NewConversation(history ...Message) Conversation {
	c := &memoryConversation{checker: NewHistoryChecker()}
	for _, msg := range history {
		c.msgs = append(c.msgs, msg.Clone())
	}
	// A malformed starting history is reported by the first run; later
	// Appends are then checked against an empty history.
	if c.checker.Add(c.msgs...) != nil {
		c.checker = nil
	}
	return c
}

type memoryConversation struct {
	mu      sync.Mutex
	msgs    []Message
	checker *HistoryChecker
	running bool
}

func (c *memoryConversation) BeginRun() (func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return nil, errors.New(ErrSessionBusy, "another run is using this conversation")
	}
	c.running = true
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.running = false
	}, nil
}

func (c *memoryConversation) Messages() []Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Message, len(c.msgs))
	for i, msg := range c.msgs {
		out[i] = msg.Clone()
	}
	return out
}

func (c *memoryConversation) Append(ctx context.Context, msgs ...Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.checker != nil {
		if err := c.checker.Add(msgs...); err != nil {
			return err
		}
	}
	for _, msg := range msgs {
		c.msgs = append(c.msgs, msg.Clone())
	}
	return nil
}
