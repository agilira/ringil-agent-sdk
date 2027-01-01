// serve.go: agents behind a local HTTP API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package serve runs agents for other programs: a local HTTP API that
// starts runs on named profiles, streams their events (Server-Sent
// Events, resumable), asks the caller to approve risky tool calls, lets
// it cancel a run, and keeps finished runs for a while.
//
// The API listens on loopback only (in a container on its own network,
// with Config.Container) and wants a bearer token on every request; requests from a browser (an Origin header, a Host other than
// the loopback) are refused, so a web page cannot drive the agent.
//
//	srv, _ := serve.New(serve.Config{Token: token, Profiles: []serve.Profile{{Name: "default", New: serve.Fixed(a)}}})
//	defer srv.Close()
//	srv.Serve(ctx, listener)
//
// To have tool calls approved through the API, build the profile's agent
// with Approve: srv.Approve (or a policy that calls it for the calls it
// wants confirmed).
package serve

import (
	"cmp"
	"context"
	"crypto/rand"
	"image"
	"io/fs"
	"maps"
	"net/http"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/gallery"
	"github.com/agilira/ringil-agent-sdk/revision"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// Error codes.
const (
	ErrConfig   errors.ErrorCode = "SERVE_CONFIG"
	ErrInput    errors.ErrorCode = "SERVE_INPUT"
	ErrNotFound errors.ErrorCode = "SERVE_NOT_FOUND"
	ErrBusy     errors.ErrorCode = "SERVE_BUSY"
	// ErrSignedOut: the app's own page, without a live session.
	ErrSignedOut errors.ErrorCode = "SERVE_SIGNED_OUT"
	ErrClosed    errors.ErrorCode = "SERVE_CLOSED"
	// ErrNoTrash: a file to delete cannot go to the trash (a disk without
	// one): the app asks to delete it for good (?forever=true).
	ErrNoTrash errors.ErrorCode = "SERVE_NO_TRASH"
	// ErrCancelled: the person said no in the system's own dialog; the
	// file stays, and nothing is to say.
	ErrCancelled errors.ErrorCode = "SERVE_CANCELLED"
	// ErrTaken: a rename's name is another file's or folder's in the
	// same folder: nothing renamed, the app says it by the name's field
	// (19/12, Antonio: never a « 2» unasked).
	ErrTaken errors.ErrorCode = "SERVE_TAKEN"
	// ErrUnreadable: a file given is damaged, or not of the kind its name
	// says; the message starts with its name.
	ErrUnreadable errors.ErrorCode = "SERVE_UNREADABLE"
)

// taken is the refusal of a name taken in its folder.
func taken() error {
	return fail(ErrTaken, "the name is taken in its folder: choose another")
}

// Profile is an agent the API can run: a role, its provider, its tools,
// as the host builds it.
type Profile struct {
	// Name is how requests choose it: 1-64 letters, digits, - and _.
	Name string
	// Title is the name people read, free text; empty, Name.
	Title       string
	Description string
	// Models, when set, are the only models the agent answers with
	// (provider:model, in order); Model the one a chat starts with: the
	// app shows them in its picker, and moves a chat to Model when the
	// agent is chosen.
	Models []string
	Model  string
	// Thinking is how much its text models think (agent.ThinkingLevels):
	// the level a chat starts with; "" each model's own.
	Thinking string
	// Images, when set, says whether the agent's model reads images: the
	// app warns before an image goes to one that does not (asked anew at
	// each listing: the settings may have changed).
	Images func() bool
	// New makes the agent for one run. A run gets its own: its workers,
	// their background tasks and anything else with state are never
	// shared with another run. Fixed serves one agent to every run.
	New func(ctx context.Context) (Instance, error)
}

// Instance is the agent of one run.
type Instance struct {
	Agent agent.Agent
	// Crew, when the agent delegates, is its workers: the run waits for
	// the tasks it started in the background and gives each report to the
	// agent before it ends. The server closes it at the end of the run.
	Crew *delegate.Crew
	// Close, when set, releases what New made, at the end of the run.
	Close func()
}

// Fixed serves a every run: for an agent without state of its own (a
// delegating agent needs a crew per run: build it in New).
func Fixed(a agent.Agent) func(context.Context) (Instance, error) {
	return func(context.Context) (Instance, error) { return Instance{Agent: a}, nil }
}

// Config sets up a Server.
type Config struct {
	Profiles []Profile
	// Token must be sent as "Authorization: Bearer <token>"; at least 32
	// characters.
	Token string
	// Store keeps conversations: a run that names one continues it. Nil
	// keeps them in files in the program's state (dirs.Program().State,
	// "sessions"), as coding agents keep theirs.
	Store agent.Store
	// NoStore keeps no conversations: every run starts fresh and naming
	// a conversation is refused.
	NoStore bool
	// MaxRuns bounds the runs going at once; default 4.
	MaxRuns int
	// Keep is how long a finished run stays readable; default 1 hour.
	Keep time.Duration
	// MaxLog bounds the bytes of events kept per run; past it the oldest
	// go, and a reader is told how many it missed. Default 16 MiB.
	MaxLog int
	// ApprovalTimeout is how long a call waits for a decision before it is
	// refused; default 10 minutes.
	ApprovalTimeout time.Duration
	// App, when set, is a browser app served at "/" (its index.html and
	// files, such as a build of the community app). A browser signs in
	// with a link of SignInPath and then calls the API with its session
	// cookie, from the app's own pages only; other pages stay refused.
	App fs.FS
	// CheckProject, when set, is asked of the project a run is started on
	// or a conversation is moved to: an error refuses it at once (a
	// project that is not there, or archived), as a bad request.
	CheckProject func(ctx context.Context, project string) error
	// Sessions, when set, is a file where the app's sessions are kept (by
	// their hashes, private to the user), so that a restart of the server
	// does not sign the browser out; "" keeps them in memory.
	Sessions string
	// SignedIn, when set, is called once a sign-in link has made a session,
	// with its code (spent): where the link was handed over, it can go. It
	// runs on its own, never holding up the sign-in.
	SignedIn func(code string)
	// Notice, when set, is told what the person may want to know of a run
	// as it happens: a call of it waits for their decision, is decided, the
	// run ended. It is told in order, on a goroutine of its own, never
	// holding up a run (the desktop app's notifications).
	Notice func(RunNotice)
	// Voice gives the app speech to text and text to speech; zero, the
	// voice routes say it is off.
	Voice Voice
	// Title, when set, writes a new conversation a short title from its
	// first message, while the first answer is written: the title from
	// the message's words stays until it comes, and a title the person
	// wrote is never replaced. "" or an error keeps the words.
	Title func(ctx context.Context, ask TitleAsk) (string, error)
	// Artifacts is where the profiles' artifact tools keep the files they
	// made for the user (artifact.Tools, on this same store): each run adds
	// them to its conversation, its workers too (a run without one adds
	// none), each one added is an "artifact" event, and the app lists them
	// under /v1/artifacts. A store of its own: every scope in it is a
	// conversation's.
	Artifacts artifact.Store
	// Deleted is told of a conversation deleted, for what the host keeps
	// of it apart; nil, no one.
	Deleted func(id string)
	// Revisions keeps the steps of the documents (markdown artifacts):
	// with it, the app writes a document's text (PUT content) and walks
	// its steps back and forward; nil, documents are read only.
	Revisions *revision.Shelf
	// Fonts keeps Google Fonts' families on the computer for the
	// documents (GET /v1/fonts/css, /v1/fonts/file); nil, the picker
	// lists the computer's typefaces only. Its Route is set by New.
	Fonts *fonts.Cache
	// Office is the folder of the library Word, Excel and PowerPoint files
	// are shown with, "" while it is not installed. Nil, none are shown.
	Office func() string
	// Draw takes the picture of a file a browser draws (Draws), whole or
	// its top, as wide as a computer's screen: its card on the Artifacts
	// page, kept in the folder Previews (it can be emptied: they are drawn
	// again). Nil, the cards have none.
	Draw     func(ctx context.Context, file ToDraw) (image.Image, error)
	Previews string
	// Gallery keeps a person's media, copies of their own (/v1/gallery):
	// every media a run makes, kept as it is made, and those sent to it;
	// nil, the server keeps none.
	Gallery gallery.Store
	// Open opens an artifact's file with the computer's own program, or
	// its folder: set it on one's own computer (the app then opens files
	// instead of downloading them), never in a container.
	Open func(path string, folder bool) error
	// Delete takes an artifact's file away when the artifact is deleted
	// (DELETE /v1/artifacts/{id}): to the computer's trash on one's own
	// (trash.Move), for good in a container (os.Remove). Nil, the file
	// stays and only the list forgets it. A file edited since is the
	// artifact still, and goes; one gone, or reached through a link, is
	// never touched.
	Delete func(path string) error
	// Erase deletes an artifact's file for good, when the person asks
	// it (?forever=true) after Delete could not take it to the trash
	// (trash.ErrNoTrash: answered as ErrNoTrash). Nil, never asked.
	Erase func(path string) error
	// Moved is told that an artifact's file, or a work's folder, is now at
	// to: the host's own links to it follow (a project's). Nil, none told.
	Moved func(from, to string)
	// ReadDocument is the text of a document given to a work's context
	// (T3b, «Edit details»): a Word file's, a sheet's, a PDF's, by its
	// name's extension; ok false for a kind it does not read. The host
	// gives it (document.Read): the server keeps no reader of its own.
	// Nil, a context takes text files alone.
	ReadDocument func(name string, data []byte) (text string, ok bool, err error)
	// Notes reads and writes the notes on the pages of a PDF
	// (/v1/artifacts/{id}/notes). Nil, none are read.
	Notes *Notes
	// Workdir is the folder, absolute and real, the chats work in: a
	// folder in it an agent writes texts in is a work, one artifact
	// (Projects/<project>/<work> too); a file anywhere else (the
	// person's Downloads, a repository) is an artifact alone, never
	// renamed or deleted with its neighbours (audit 13/12). Empty, none.
	Workdir string
	// ProjectFolders are the projects' folders, by project, archived ones
	// too: a work in one is that project's (13/12), never moved; a work
	// of Workdir itself moves into one of Workdir/Projects not archived
	// (POST /v1/artifacts/{id}/move). Nil, none.
	ProjectFolders func(ctx context.Context) (map[string]ProjectFolder, error)
	// Uploads is the folder, absolute, where the files and folders sent
	// with a message are kept (POST /v1/uploads): in the working directory,
	// where the agent's tools reach them. Empty, none are taken.
	Uploads string
	// Recorded, when set, is told where a sound or a video given to an
	// agent is kept, as it arrives (sent with a message, added to a work's
	// context): the host has it transcribed. It returns at once.
	Recorded func(path string)
	// Words, when set, is what the agent is told of the recording at path
	// sent with a message: its text within room bytes, or how to read it;
	// "" for nothing. It returns at once.
	Words func(ctx context.Context, path string, room int) string
	// Container says the server runs in a container, whose network is its
	// own: it may listen on every interface, as the container's port must
	// be reached from the host. Then a request is answered only from the
	// loopback or from Peers (the host, through the container's gateway),
	// refusing other containers on the bridge and direct LAN peers before
	// the token is looked at. Still publish the port on the host's loopback
	// only (docker run -p 127.0.0.1:8765:8765): Docker's userland proxy and
	// Docker Desktop masquerade LAN connections behind the gateway address.
	Container bool
	// Peers are the networks a server in a container answers besides the
	// loopback: the host's address as the container sees it (its default
	// gateway). Empty, only the loopback.
	Peers []netip.Prefix
}

// Server runs the profiles' agents for the API.
type Server struct {
	cfg       Config
	pageFonts *PageFonts
	office    *OfficeFiles
	profileMu sync.RWMutex
	profiles  map[string]Profile
	ctx       context.Context
	stop      context.CancelFunc
	mu        sync.Mutex
	runs      map[string]*job
	held      map[string]int // conversations read or changed outside a run, by lower-case ID: readers, or -1 for one that deletes
	reading   queues         // who reads a stored conversation, by the same ID
	active    int
	paused    int // Pause holds: no run starts while one is held
	mounts    map[string]http.Handler
	wg        sync.WaitGroup
	now       func() time.Time
	app       *appAuth
	uploads   chan struct{} // large bodies read at once: MaxRuns
	warmTrans atomic.Bool   // a transcriber warm-up going (warmVoice)
	warmSpeak atomic.Bool   // a synthesizer warm-up going (warmVoice)
	shapes    shapeCache    // the media artifacts' (listedArtifact)
	looks     lookCache     // the documents' (allArtifacts: its page only)
	links     linkCache     // the pages' links, for a work's main page
	previews  *previews     // the cards' pictures; nil without Config.Draw
	takes     takesCache    // the files each HTML page's view takes in (pageVersion)
	notices   *noticeQueue  // to Config.Notice, in order; nil without one
	// places: a file made or renamed in a folder, a folder moved or
	// renamed, one at a time (T2 #10: never a document made in a folder
	// moving away)
	places sync.Mutex
	// turns is who writes a PDF, without Config.Revisions, that tells it to
	// the agents too
	turns revision.Shelf
}

// fail is an error whose message the API's caller sees.
func fail(code errors.ErrorCode, message string) error {
	return errors.New(code, message).WithUserMessage(message)
}

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// New checks cfg and returns a Server.
func New(cfg Config) (*Server, error) {
	if len(cfg.Token) < 32 {
		return nil, fail(ErrConfig, "the token must be at least 32 characters")
	}
	if cfg.MaxRuns < 0 || cfg.Keep < 0 || cfg.MaxLog < 0 || cfg.ApprovalTimeout < 0 {
		return nil, fail(ErrConfig, "limits cannot be negative")
	}
	profiles, err := byName(cfg.Profiles)
	if err != nil {
		return nil, err
	}
	if cfg, err = withStore(cfg); err != nil {
		return nil, err
	}
	cfg.Peers = slices.Clone(cfg.Peers)
	cfg.Fonts = routed(cfg.Fonts)
	ctx, stop := context.WithCancel(context.Background())
	s := &Server{cfg: cfg, pageFonts: NewPageFonts(cfg.Fonts, pageFontsPath(cfg.Token)), office: NewOfficeFiles(cfg.Office, officePath(cfg.Token)), profiles: profiles, ctx: ctx, stop: stop, runs: map[string]*job{}, held: map[string]int{}, now: time.Now}
	s.app = newAppAuth(cfg.Sessions, func() time.Time { return s.now() })
	if cfg.Notice != nil {
		s.notices = &noticeQueue{wake: make(chan struct{}, 1)}
		go s.notices.run(ctx, cfg.Notice)
	}
	s.uploads = make(chan struct{}, s.maxRuns())
	s.startPreviews()
	return s, nil
}

// withStore gives cfg the default store, unless it has one or wants none.
func withStore(cfg Config) (Config, error) {
	if cfg.NoStore {
		cfg.Store = nil
		return cfg, nil
	}
	if cfg.Store != nil {
		return cfg, nil
	}
	d, err := dirs.Program()
	if err != nil {
		return cfg, errors.Wrap(err, ErrConfig, "no place for the conversations: set Store, or NoStore")
	}
	store, err := file.New(filepath.Join(d.State, "sessions"))
	if err != nil {
		return cfg, errors.Wrap(err, ErrConfig, "cannot open the conversations' store")
	}
	cfg.Store = store
	return cfg, nil
}

func byName(list []Profile) (map[string]Profile, error) {
	profiles := map[string]Profile{}
	for _, p := range list {
		if _, dup := profiles[p.Name]; !validName.MatchString(p.Name) || p.New == nil || dup {
			return nil, fail(ErrConfig, "every profile needs a distinct name (1-64 letters, digits, - _) and New")
		}
		profiles[p.Name] = p
	}
	if len(profiles) == 0 {
		return nil, fail(ErrConfig, "at least one profile is required")
	}
	return profiles, nil
}

func (s *Server) maxRuns() int        { return positive(s.cfg.MaxRuns, 4) }
func (s *Server) keep() time.Duration { return positiveDur(s.cfg.Keep, time.Hour) }
func (s *Server) maxLog() int         { return positive(s.cfg.MaxLog, 16<<20) }
func (s *Server) approvalTimeout() time.Duration {
	return positiveDur(s.cfg.ApprovalTimeout, 10*time.Minute)
}

func positive(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

func positiveDur(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

// ProfileInfo describes a profile to the API.
type ProfileInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title,omitzero"`
	Description string `json:"description,omitzero"`
	// Models, Model: as Profile's.
	Models   []string `json:"models,omitempty"`
	Model    string   `json:"model,omitzero"`
	Thinking string   `json:"thinking,omitzero"`
	// Images: its model reads images; nil when the host does not say
	Images *bool `json:"images,omitempty"`
}

// profilesForApp are the profiles with whether each reads images (asked
// of the host outside the lock: it may read the settings and keys).
func (s *Server) profilesForApp() []ProfileInfo {
	s.profileMu.RLock()
	out := make([]ProfileInfo, 0, len(s.profiles))
	asks := make([]func() bool, 0, len(s.profiles))
	for _, p := range s.profiles { // one listing: names and asks together
		out = append(out, ProfileInfo{Name: p.Name, Title: p.Title, Description: p.Description, Models: p.Models, Model: p.Model, Thinking: p.Thinking})
		asks = append(asks, p.Images)
	}
	s.profileMu.RUnlock()
	for i, ask := range asks {
		if ask != nil {
			reads := ask()
			out[i].Images = &reads
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SetProfiles replaces the profiles, checked as New checks them: the
// next runs choose among these; the runs going keep theirs.
func (s *Server) SetProfiles(list []Profile) error {
	profiles, err := byName(list)
	if err != nil {
		return err
	}
	s.profileMu.Lock()
	s.profiles = profiles
	s.profileMu.Unlock()
	return nil
}

// profile is the profile name, if there is one.
func (s *Server) profile(name string) (Profile, bool) {
	s.profileMu.RLock()
	defer s.profileMu.RUnlock()
	p, ok := s.profiles[name]
	return p, ok
}

// Profiles lists the profiles by name.
func (s *Server) Profiles() []ProfileInfo {
	s.profileMu.RLock()
	defer s.profileMu.RUnlock()
	out := make([]ProfileInfo, 0, len(s.profiles))
	for _, p := range s.profiles {
		out = append(out, ProfileInfo{Name: p.Name, Title: p.Title, Description: p.Description, Models: p.Models, Model: p.Model, Thinking: p.Thinking})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Start begins a run of profile on input, continuing conversation when
// it is not empty. It fails at once when the server is full or the
// conversation is in use: there is no queue.
func (s *Server) Start(profile, conversation, input string) (Snapshot, error) {
	return s.StartMessage(profile, conversation, agent.UserText(input))
}

// StartMessage is Start with a user message that may hold images.
func (s *Server) StartMessage(profile, conversation string, input agent.Message) (Snapshot, error) {
	return s.StartFrom(Request{Profile: profile, Conversation: conversation, Input: input})
}

// SourceA2A is the Source of a run another agent started, over A2A: a
// chat, as the app's, but not its person's.
const SourceA2A = "a2a"

// Request is a run the host starts (StartFrom).
type Request struct {
	// Source labels what started it (SourceOf): a trigger, a chat. The
	// API never labels a run.
	Source       string
	Profile      string
	Conversation string
	// Project is the project the run works on (ProjectOf), the host's
	// name for it; the conversation keeps it (Labels.Project). Empty: the
	// conversation's, if it has one.
	Project string
	// Mode is the approvals the person chose for a new conversation
	// (Labels.Mode: default, accept-edits or plan), kept with it before the run's
	// first call; a conversation going on keeps its own (change it with
	// ChangeConversation).
	Mode agent.Mode
	// Model is the model the run answers with, provider:model (the host's
	// names, ModelOf); "" the conversation's choice, else the host's. A new
	// conversation keeps it (Labels.Model); one going on changes it with
	// ChangeConversation.
	Model string
	// Thinking is how much its text models think (agent.ThinkingLevels,
	// ThinkingOf); "" the conversation's choice, else the host's. Kept as
	// Model is.
	Thinking string
	// Media are the models of its generations by kind (agent.MediaKinds,
	// MediaOf); nil the conversation's choice, else the host's. Kept as
	// Model is.
	Media map[string]string
	// Memory is "off" for a run without memory (MemoryOf); "" the
	// conversation's choice, else the host's. Kept as Model is.
	Memory string
	// Work is what the run's message asks to make (agent.WorkKinds,
	// WorkOf); "" anything. It goes with the message, kept in the history
	// (HistoryMessage.Work: the model finds it there, written, not
	// guessed), never with the conversation.
	Work string
	// Open is what is open beside the chat (OpenOf): the agent is told
	// it at each turn.
	Open  Open
	Input agent.Message
	// Compact, set, makes the run a compaction of the conversation
	// (agent.Compacter), keeping in particular what it says; Input is
	// then not sent.
	Compact *string
}

// StartFrom is StartMessage with all a run can be told: labelled with
// what started it (SourceOf), and the project it works on (ProjectOf).
// The profile's New reads them and may set the run up for them (the tools
// a trigger was allowed, the project's context).
func (s *Server) StartFrom(r Request) (Snapshot, error) {
	// what the message asks to make: asked now, or said in it already (a
	// message sent again, as kept)
	// (workOf says only a kind there is; checkRequest checks the asked)
	work := cmp.Or(r.Work, workOf(r.Input.Parts))
	source, profile, conversation, input := r.Source, r.Profile, r.Conversation, withWork(r.Input, work)
	p, ok := s.profile(profile)
	if !ok {
		return Snapshot{}, fail(ErrNotFound, "no such profile")
	}
	if err := s.checkRequest(r); err != nil {
		return Snapshot{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	if err := s.admit(conversation); err != nil {
		return Snapshot{}, err
	}
	// Under the lock, once no other run has the conversation: the project
	// it keeps cannot change before this run labels it (audit 27/11).
	project, err := s.projectOf(context.Background(), conversation, r.Project)
	if err != nil {
		return Snapshot{}, err
	}
	model, err := s.modelOf(context.Background(), conversation, r.Model)
	if err != nil {
		return Snapshot{}, err
	}
	j := newJob(rand.Text()[:20], p.Name, conversation, s)
	title := firstTitle(input)
	if r.Compact != nil {
		title = ""
	}
	j.source, j.project, j.mode, j.model, j.title = source, project, r.Mode, model, title
	j.askedModel, j.work, j.compact, j.open = r.Model, work, r.Compact, r.Open
	if err := s.runChoices(j, conversation, r); err != nil {
		return Snapshot{}, err
	}
	// The run's context exists before Start returns: a Cancel right away
	// reaches it.
	ctx, cancel := context.WithCancel(context.WithValue(s.ctx, jobKey{}, j))
	j.cancel = cancel
	s.runs[j.id] = j
	s.active++
	s.wg.Add(1)
	go s.execute(ctx, cancel, j, p, input.Clone())
	return j.snapshot(), nil
}

// runChoices gives j the thinking, memory and media of its run: asked in r,
// else its conversation's, kept as asked for a new one.
func (s *Server) runChoices(j *job, conversation string, r Request) error {
	ctx := context.Background()
	var err error
	if j.thinking, err = s.thinkingOf(ctx, conversation, r.Thinking); err != nil {
		return err
	}
	if j.memory, err = s.memoryOf(ctx, conversation, r.Memory); err != nil {
		return err
	}
	asked := maps.Clone(r.Media) // the request's: the caller may change its map
	if len(asked) == 0 {
		asked = nil
	}
	if j.media, err = s.mediaOf(ctx, conversation, asked); err != nil {
		return err
	}
	j.askedThinking, j.askedMemory, j.askedMedia = r.Thinking, r.Memory, asked
	return nil
}

// checkRequest: r's input, its mode and its conversation can be taken.
func (s *Server) checkRequest(r Request) error {
	if r.Compact != nil {
		switch {
		case r.Conversation == "":
			return fail(ErrInput, "compact sums up a conversation: give one")
		case len(*r.Compact) > maxCompactFocus:
			return fail(ErrInput, "what compact keeps is at most 2000 bytes")
		}
	} else if err := checkInput(r.Input); err != nil {
		return err
	}
	switch {
	case !agent.LabelMode(r.Mode):
		return fail(ErrInput, "bad mode: default, accept-edits, plan or none")
	case r.Mode != "" && r.Conversation == "":
		return fail(ErrInput, "a mode is kept with a conversation: give one")
	}
	if bad := badChoices(r); bad != "" {
		return fail(ErrInput, bad)
	}
	return cmp.Or(s.checkOpen(r.Open), s.checkConversation(r.Conversation))
}

// badChoices says what is wrong with r's model, thinking, media, memory
// or work, "" for nothing.
func badChoices(r Request) string {
	switch {
	case !agent.LabelModel(r.Model):
		return "bad model: provider:model or none"
	case !agent.LabelThinking(r.Thinking):
		return "bad thinking: auto, low, medium, high, extra, max or none"
	case !agent.LabelMedia(r.Media):
		return "bad media: image, video or audio, each provider:model"
	case !agent.LabelMemory(r.Memory):
		return "bad memory: off or none"
	case !agent.LabelWork(r.Work):
		return "bad work: " + strings.Join(agent.WorkKinds, ", ") + " or none"
	}
	return ""
}

// checkConversation: a conversation named can be kept here.
func (s *Server) checkConversation(id string) error {
	switch {
	case id != "" && s.cfg.Store == nil:
		return fail(ErrInput, "this server keeps no conversations")
	case id != "" && agent.ValidateSessionID(id) != nil:
		return fail(ErrInput, "bad conversation ID")
	}
	return nil
}

// checkInput accepts a user message with text, images, PDFs, videos, sounds or
// what was sent (files, folders, links), its
// attachments as the model APIs would take them.
func checkInput(input agent.Message) error {
	switch {
	case input.Role != agent.RoleUser || len(input.Calls) > 0 || input.Result != nil:
		return fail(ErrInput, "the input must be a user message")
	case input.Text() == "" && input.Images() == 0 && !slices.ContainsFunc(input.Parts, isSent):
		return fail(ErrInput, "the input is empty")
	}
	return checkAttachments(input)
}

// checkAttachments checks the input's attachments as the model APIs would.
func checkAttachments(m agent.Message) error {
	for _, p := range m.Parts {
		if c, ok := attachmentChecks[p.Type]; ok && c.check(p.MIME, p.Data) != nil {
			return fail(ErrInput, c.refusal)
		}
	}
	return nil
}

// attachmentChecks are each attachment's check, and what its refusal says.
var attachmentChecks = map[agent.PartType]struct {
	check   func(mime string, data []byte) error
	refusal string
}{
	agent.PartImage:    {agent.CheckImage, "an image is too large or not JPEG, PNG, GIF or WebP"},
	agent.PartDocument: {agent.CheckDocument, "a document must be a PDF up to 20 MiB"},
	agent.PartVideo:    {agent.CheckVideo, "a video must be MP4, QuickTime or WebM up to 13 MiB"},
	agent.PartAudio:    {agent.CheckAudio, "a sound must be WAV, MP3, AIFF, AAC, Ogg, FLAC or M4A up to 13 MiB"},
}

func (s *Server) admit(conversation string) error {
	if s.ctx.Err() != nil {
		return fail(ErrClosed, "the server is closing")
	}
	if s.paused > 0 {
		return fail(ErrBusy, "the server is pausing its runs (an export or an import): try again in a moment")
	}
	if s.active >= s.maxRuns() {
		return fail(ErrBusy, "too many runs going")
	}
	if conversation != "" && s.held[strings.ToLower(conversation)] != 0 {
		return fail(ErrBusy, "the conversation is being read or changed: try again")
	}
	if s.runningLocked(conversation) {
		return fail(ErrBusy, "the conversation has a run going")
	}
	return nil
}

// runningLocked: a run of conversation is going. Compared without case:
// a store on a case-insensitive file system holds "abc" and "ABC" in one
// file. The caller holds mu.
func (s *Server) runningLocked(conversation string) bool {
	for _, j := range s.runs {
		if conversation != "" && strings.EqualFold(j.conversation, conversation) && !j.finished() {
			return true
		}
	}
	return false
}

// Kinds of hold on a conversation outside a run.
type holdKind int

const (
	holdRead    holdKind = iota // its history: shared with other reads
	holdLabel                   // its labels, beside the history: shared with reads and with a run
	holdExclude                 // deleting it: alone
)

// hold keeps runs off conversation while the caller reads or changes it
// outside a run: reads and labels share it, a delete has it alone. The
// caller calls release.
func (s *Server) hold(conversation string, kind holdKind) (release func(), err error) {
	key := strings.ToLower(conversation)
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.held[key]
	running := s.runningLocked(conversation)
	switch {
	// a chat with a run going may be labelled still (GoOnIn moves its
	// own): the pause waits for that run
	case s.paused > 0 && !(running && kind == holdLabel):
		return nil, fail(ErrBusy, "the server is pausing its runs (an export or an import): try again in a moment")
	case n < 0 || (kind == holdExclude && n > 0):
		return nil, fail(ErrBusy, "the conversation is being read or changed: try again")
	case kind != holdLabel && running:
		return nil, fail(ErrBusy, "the conversation has a run going")
	}
	s.holdLocked(key, kind)
	return func() { s.releaseHold(key) }, nil
}

// holdLocked counts a hold of kind on key: a delete's is alone.
func (s *Server) holdLocked(key string, kind holdKind) {
	if kind == holdExclude {
		s.held[key] = -1
		return
	}
	s.held[key]++
}

func (s *Server) releaseHold(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held[key] < 0 {
		delete(s.held, key)
	} else if s.held[key]--; s.held[key] <= 0 {
		delete(s.held, key)
	}
}

// execute runs one job to its end.
func (s *Server) execute(ctx context.Context, cancel context.CancelFunc, j *job, p Profile, input agent.Message) {
	defer s.wg.Done()
	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
		s.previews.again()
	}()
	defer cancel()
	err := s.work(ctx, j, p, input)
	s.renameAtEnd(ctx, j)
	j.end(err)
}

// work makes the run's agent and runs it, then on each background
// report.
func (s *Server) work(ctx context.Context, j *job, p Profile, input agent.Message) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fail(ErrConfig, "the profile's agent panicked")
		}
	}()
	ctx = artifact.WithPublished(artifact.WithScope(ctx, j.conversation), func(a artifact.Artifact) {
		j.artifact(a)
		s.keepMadeLater(ctx, a) // in the gallery, as it is made (15/12)
	}) // no conversation, no artifacts
	ctx = delegate.Watch(ctx, j.addWorker) // the app shows who works on what
	inst, err := j.instance(ctx, p)
	defer func() { release(inst) }() // whatever New made, even with an error
	if err != nil {
		return err
	}
	conv, closeConv, err := s.open(ctx, j.conversation)
	if err != nil {
		return err
	}
	defer closeConv()
	if j.compact != nil {
		j.setHistory(conv.Messages(), agent.CompactNotice(*j.compact))
		return compactTurn(ctx, j, inst.Agent, conv, *j.compact)
	}
	from, untitled := s.untitled(ctx, j.conversation, conv.Messages(), input)
	if err := s.labelRun(ctx, j.conversation, j, conv, input); err != nil {
		return err
	}
	if untitled {
		defer s.nameConversation(j, from)()
	}
	j.setHistory(conv.Messages(), input)
	return s.parts(ctx, j, p, &inst, conv, input)
}

// parts runs inst's agent on input and, when it asked to go on in another
// place (GoOnIn), the agent made there on what is left: inst is then that
// one, for the caller to release.
func (s *Server) parts(ctx context.Context, j *job, p Profile, inst *Instance, conv agent.Conversation, input agent.Message) error {
	if err := turns(ctx, j, *inst, conv, input); err != nil {
		return err
	}
	to := j.takeOnward(input.Text())
	if to == nil {
		return nil
	}
	// its workers may still write here: they end first, and their reports
	// go to the agent of the new place
	reports := lastReports(ctx, inst.Crew)
	// the agent of the place left is let go before the one of the new
	// place is made: never two at once on the run's own state
	left := *inst
	*inst = Instance{}
	release(left)
	j.mu.Lock()
	j.crew = nil
	j.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err // stopped before it moved: the chat is where it was
	}
	notice := s.goOn(ctx, j, *to, reports)
	if err := ctx.Err(); err != nil {
		return err // stopped as it moved: it is there, nothing more is done
	}
	next, err := j.instance(ctx, p)
	*inst = next
	if err != nil {
		return err
	}
	return turns(ctx, j, next, conv, notice)
}

// instance makes j's agent, where j works now.
func (j *job) instance(ctx context.Context, p Profile) (Instance, error) {
	inst, err := p.New(ctx)
	if err == nil && inst.Agent == nil {
		err = fail(ErrConfig, "the profile made no agent")
	}
	if err != nil {
		return inst, err
	}
	j.mu.Lock()
	j.crew = inst.Crew
	j.mu.Unlock()
	return inst, nil
}

// compactTurn sums up conv (a run asked to compact it): its cost the
// run's, as a summary's.
func compactTurn(ctx context.Context, j *job, a agent.Agent, conv agent.Conversation, focus string) error {
	c, ok := a.(agent.Compacter)
	if !ok {
		return fail(ErrConfig, "this profile's agent cannot compact a conversation")
	}
	out, err := c.Compact(ctx, conv, focus)
	if err != nil {
		return err
	}
	j.add(agent.Event{Kind: agent.EventCompacted, Text: strconv.Itoa(out.Messages) + " earlier messages summarized", Usage: out.Usage, Model: out.Model, Provider: out.Provider})
	j.add(agent.Event{Kind: agent.EventDone, Result: &agent.Result{Usage: out.Usage}})
	return nil
}

// lastReports waits for crew's workers and gives their reports, one after
// the other.
func lastReports(ctx context.Context, crew *delegate.Crew) string {
	var b strings.Builder
	for crew != nil {
		f, ok := crew.Next(ctx)
		if !ok {
			break
		}
		b.WriteByte('\n')
		b.WriteString(delegate.Notice(f).Text())
	}
	return b.String()
}

// turns runs the agent on input, then on each report of its workers, until
// it goes on elsewhere (GoOnIn).
func turns(ctx context.Context, j *job, inst Instance, conv agent.Conversation, input agent.Message) error {
	err := turn(ctx, j, inst.Agent, conv, input)
	for err == nil && inst.Crew != nil && !j.leaving() {
		f, ok := inst.Crew.Next(ctx)
		if !ok {
			break
		}
		err = turn(ctx, j, inst.Agent, conv, delegate.Notice(f))
	}
	if err == nil {
		err = ctx.Err()
	}
	return err
}

// turn runs the agent once, logging its events.
func turn(ctx context.Context, j *job, a agent.Agent, conv agent.Conversation, msg agent.Message) error {
	var last error
	for ev, err := range a.Stream(ctx, conv, msg) {
		if err != nil {
			last = err
		}
		j.add(ev)
	}
	return last
}

func release(inst Instance) {
	if inst.Crew != nil {
		inst.Crew.Close()
	}
	if inst.Close != nil {
		inst.Close()
	}
}

// open returns the run's conversation: a stored one, or one in memory
// for its turns.
func (s *Server) open(ctx context.Context, id string) (agent.Conversation, func(), error) {
	if id == "" {
		return agent.NewConversation(), func() {}, nil
	}
	sess, err := s.cfg.Store.Open(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return sess, func() { _ = sess.Close() }, nil
}

// Get returns a run's snapshot.
func (s *Server) Get(id string) (Snapshot, error) {
	j, err := s.job(id)
	if err != nil {
		return Snapshot{}, err
	}
	return j.snapshot(), nil
}

// List returns every run kept, newest first.
func (s *Server) List() []Snapshot {
	s.mu.Lock()
	s.prune()
	out := make([]Snapshot, 0, len(s.runs))
	for _, j := range s.runs {
		out = append(out, j.snapshot())
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out
}

// Wait blocks until the run ends, or ctx does, and returns its snapshot.
func (s *Server) Wait(ctx context.Context, id string) (Snapshot, error) {
	j, err := s.job(id)
	if err != nil {
		return Snapshot{}, err
	}
	for {
		_, changed, _, over := j.since(1 << 62)
		if over {
			return j.snapshot(), nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return j.snapshot(), ctx.Err()
		}
	}
}

// Watch calls see with the run's snapshot now and after its changes,
// until the run ends or ctx does. Changes close together may come as one
// snapshot; the last call of a run that ended sees its end. It returns
// ctx's error when ctx ends first.
func (s *Server) Watch(ctx context.Context, id string, see func(Snapshot)) error {
	j, err := s.job(id)
	if err != nil {
		return err
	}
	for {
		_, changed, _, over := j.since(1 << 62)
		see(j.snapshot())
		if over {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Cancel stops a run; it ends as cancelled once its tools return.
func (s *Server) Cancel(id string) error {
	j, err := s.job(id)
	if err != nil {
		return err
	}
	j.cancelRun()
	return nil
}

// StopTask stops one worker of a run, by its task's number: the person
// ends it, the agent and the other workers go on, and the agent is told.
func (s *Server) StopTask(id string, task int) error {
	j, err := s.job(id)
	if err != nil {
		return err
	}
	j.mu.Lock()
	crew := j.crew
	j.mu.Unlock()
	if crew == nil || !crew.Stop(task) {
		return fail(ErrNotFound, "no such task running")
	}
	return nil
}

// Forget removes a finished run.
func (s *Server) Forget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.runs[id]
	switch {
	case !ok:
		return fail(ErrNotFound, "no such run")
	case !j.finished():
		return fail(ErrBusy, "the run is still going; cancel it first")
	}
	delete(s.runs, id)
	return nil
}

func (s *Server) job(id string) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	j, ok := s.runs[id]
	if !ok {
		return nil, fail(ErrNotFound, "no such run")
	}
	return j, nil
}

// maxKept bounds the finished runs kept, each up to MaxLog of events.
const maxKept = 256

// prune drops finished runs older than Keep, and the oldest finished ones
// past maxKept; s.mu held.
func (s *Server) prune() {
	cut := s.now().Add(-s.keep())
	var done []*job
	for id, j := range s.runs {
		f := j.finishedAt()
		switch {
		case f.IsZero():
		case f.Before(cut):
			delete(s.runs, id)
		default:
			done = append(done, j)
		}
	}
	if extra := len(done) - maxKept; extra > 0 {
		sort.Slice(done, func(a, b int) bool { return done[a].finishedAt().Before(done[b].finishedAt()) })
		for _, j := range done[:extra] {
			delete(s.runs, j.id)
		}
	}
}

// Mount adds h under pattern (an http.ServeMux pattern) to what Serve
// answers, behind the same guard: for an A2A endpoint next to the API.
// Call it before Serve. /health is the server's own: a mount there is
// never reached.
func (s *Server) Mount(pattern string, h http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mounts == nil {
		s.mounts = map[string]http.Handler{}
	}
	s.mounts[pattern] = h
}

// Close cancels every run and waits for them to end.
func (s *Server) Close() {
	s.mu.Lock()
	s.stop() // under the lock: no Start passes admission after this
	s.mu.Unlock()
	s.wg.Wait()
}

// Pause stops new runs and waits up to wait for those going (and any
// conversation reads or changes) to end: a host exports or imports the
// state while nothing touches it. resume lets runs start again; calling it
// more than once is safe. With an error nothing is held.
func (s *Server) Pause(ctx context.Context, wait time.Duration) (resume func(), err error) {
	s.mu.Lock()
	s.paused++
	s.mu.Unlock()
	var once sync.Once
	resume = func() {
		once.Do(func() {
			s.mu.Lock()
			s.paused--
			s.mu.Unlock()
		})
	}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		s.mu.Lock()
		going := s.active + len(s.held)
		s.mu.Unlock()
		if going == 0 {
			return resume, nil
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			resume()
			return nil, fail(ErrBusy, strconv.Itoa(going)+" runs or active requests are still going: wait for them, or cancel them, and try again")
		case <-ctx.Done():
			resume()
			return nil, ctx.Err()
		}
	}
}
