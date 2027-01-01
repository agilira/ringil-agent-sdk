// serve.go: the agent behind a local HTTP API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	stderrors "errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"golang.org/x/term"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/a2a"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/desk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/document"
	"github.com/agilira/ringil-agent-sdk/eventlog"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
	"github.com/agilira/ringil-agent-sdk/metrics"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// tokenFile holds the API's token, private to the user.
const tokenFile = "serve-token"

// cmdServe answers the HTTP API on a loopback address until Ctrl-C. Each
// run gets an agent of its own, built like the one of `ringil run`; the
// MCP servers and remote agents are connected once and shared. Calls the
// chat would confirm wait for a decision through the API.
func (c *cli) cmdServe(ctx *orpheus.Context) error {
	defer c.shutdown()
	l, err := c.serveListener()
	if err != nil {
		return err
	}
	defer closeQuietly(l) // a start that fails after it leaves no port taken; Serve closes it too
	return c.serveOn(ctx, ctx.Context(), l, func(srv *serve.Server, addr string) { c.appLink(ctx, srv, addr) })
}

// serveOn serves on l until parent ends or Ctrl-C; ready hears the server
// and its address once it answers (the link to the app: printed, opened
// in the browser, or the desktop window's page).
func (c *cli) serveOn(ctx *orpheus.Context, parent context.Context, l net.Listener, ready func(*serve.Server, string)) error {
	c.serveBoard()
	c.clearKeptScratch()
	work, err := c.serveWork(ctx)
	if err != nil {
		return err
	}
	c.cwd = func() (string, error) { return work, nil }
	srv, where, err := c.newServer(ctx)
	if err != nil {
		return err
	}
	c.server, c.serveCtx = srv, ctx
	c.serving.Store(&serving{srv: srv, ctx: ctx})
	c.serveProfiles(c.conf()) // a revision applied while serve was being made
	c.nameUntitled()          // the artifacts of before, named once
	defer srv.Close()
	c.gptFlow.open()
	defer c.gptFlow.stop() // a sign-in under way ends with serve, first
	if c.conf().Serve.A2A {
		if err := c.exposeA2A(srv, a2aProfile(ctx), l.Addr().String()); err != nil {
			return err
		}
	}
	run, stop := signal.NotifyContext(parent, os.Interrupt)
	defer stop()
	c.imports.stop = stop // an import from the app stops serve, which then imports and starts again
	stopAll, err := c.startBackground(ctx, run, srv)
	if err != nil {
		return err
	}
	defer stopAll()
	// the PDF engine compiled while the app opens: the first PDF does not wait
	document.Prepare()
	c.note("serving on http://" + l.Addr().String() + "/v1/ ; bearer token " + where)
	if c.inContainer() {
		c.note("  * in a container: listening on every interface of its network, answering the loopback and the host (" + c.peersText() + ") only")
	}
	c.note("working in " + work)
	ready(srv, l.Addr().String())
	return srv.Serve(run, l)
}

// serveWork is where serve works: the first --workspace when given on the
// command line (every one checked), else workspace().
func (c *cli) serveWork(ctx *orpheus.Context) (string, error) {
	ws := ctx.GetFlagStringSlice("workspace")
	if len(ws) == 0 {
		return c.workspace()
	}
	var first string
	for i, raw := range ws {
		if err := gatePath("--workspace", raw); err != nil {
			return "", err
		}
		dir, err := filepath.Abs(raw)
		if err != nil {
			return "", errors.Wrap(err, clierr.Usage, "cannot read --workspace "+raw)
		}
		if err := c.notOwn(dir, "--workspace"); err != nil {
			return "", err
		}
		if i == 0 {
			first = dir
		}
	}
	return first, nil
}

// workspace is where serve's chats work and leave their files, made when
// missing, so an install and every update find it and keep it: Ringil in
// the user's Documents (the files people open and send, never in the
// program's or the agent's own places). In a container, the directory
// serve started in, which the container mounts.
func (c *cli) workspace() (string, error) {
	if c.inContainer() {
		return c.cwd()
	}
	dir, what, err := c.workdir()
	if err != nil {
		return "", err
	}
	if err := c.notOwn(dir, what); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.Wrap(err, clierr.Usage, "cannot make serve's working directory "+dir)
	}
	return dir, nil
}

// isDir: p is a folder there now.
func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// workdir is Ringil in the user's Documents, and how to name it in an
// error.
func (c *cli) workdir() (dir, what string, err error) {
	docs, err := c.documents()
	if err != nil {
		return "", "", errors.Wrap(err, clierr.Usage, "no Documents folder for serve's work: pass --workspace")
	}
	dir = filepath.Join(docs, "Ringil")
	return dir, "serve's working directory " + dir, nil
}

// notOwn: dir neither holds nor is inside ringil's own directories, its
// configuration and its data, by their real paths (a link into them is
// no way round).
func (c *cli) notOwn(dir, what string) error {
	own := c.ownDirs()
	if data, err := c.dataDir(); err == nil {
		own = append(own, data)
	}
	for _, o := range own {
		d, r := pathsec.Real(dir), pathsec.Real(o)
		if dirs.Within(d, r) || dirs.Within(r, d) {
			return errors.New(clierr.Usage, what+" cannot hold or be inside ringil's own directory "+o+": pass --workspace elsewhere")
		}
	}
	return nil
}

// startBackground starts what works beside the API: the triggers (unless
// serve.no_triggers) and the chat apps. The function returned stops
// them.
func (c *cli) startBackground(ctx *orpheus.Context, run context.Context, srv *serve.Server) (func(), error) {
	stopChannels, err := c.startChannels(ctx, run, srv)
	if err != nil {
		return nil, err
	}
	stopTriggers := func() {}
	if !c.conf().Serve.NoTriggers {
		if stopTriggers, err = c.startTriggers(ctx, run, srv); err != nil {
			stopChannels()
			return nil, err
		}
	}
	// the media made before the gallery kept them all, into it, once
	// (15/12): beside serve, which answers meanwhile
	stopKeeping := c.keepMadeOnce(run, srv.KeepMade)
	stopComponents := c.components.start(run, c.log)
	stopHouse := keepHouse(run)
	return func() {
		stopTriggers()
		stopChannels()
		stopKeeping()
		stopComponents()
		stopHouse()
		c.recordings.Close()
	}, nil
}

// newServer builds the server: its token, the shared remote tools, the
// session store and the profiles. It returns where the token is.
func (c *cli) newServer(ctx *orpheus.Context) (*serve.Server, string, error) {
	token, where, err := c.serveToken(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := c.shareRemote(ctx); err != nil {
		return nil, "", err
	}
	store, err := c.store(ctx)
	if err != nil {
		return nil, "", err
	}
	c.wfRuns = &wfRuns{}
	c.log = slog.New(slog.NewTextHandler(errLines{c}, nil)) // whole lines among the notes: one lock for both
	c.events = []agent.Observer{eventlog.Slog(c.log)}
	c.metrics = metrics.New()
	if err := c.checkProfileFlag(ctx); err != nil {
		return nil, "", err
	}
	profiles := c.profilesFor(ctx, c.conf())
	app, err := c.openApp(c.conf().Serve.App)
	if err != nil {
		return nil, "", err
	}
	arts, gal, err := c.appKept()
	if err != nil {
		return nil, "", err
	}
	peers, err := c.servePeers()
	if err != nil {
		return nil, "", err
	}
	voice := c.voice(ctx)
	c.recordings, c.fonts = c.newRecordings(ctx, voice), c.appFonts()
	draw, previews := c.cardPictures()
	srv, err := serve.New(serve.Config{Token: token, Store: store, MaxRuns: c.conf().Serve.maxRuns(), Profiles: profiles, App: app, Voice: voice, Recorded: func(path string) { c.recordings.Start(path) }, Words: c.sentWords, Artifacts: arts, Gallery: gal, Open: c.fileOpener(), Notes: c.pdfNotes(ctx), Delete: c.fileDeleter(), Erase: c.fileEraser(), ReadDocument: readDocument, Moved: c.projectsFollow, Deleted: c.dropSteps, Uploads: c.uploads(), Workdir: c.realWorkdir(), Container: c.inContainer(), Peers: peers,
		Sessions: c.appSessionsFile(), SignedIn: c.forgetSignInPage, CheckProject: c.checkProjectFor, ProjectFolders: c.projectFolders, Title: c.titler(ctx), Notice: c.runNotice(store), Revisions: c.appRevisions(), Fonts: c.fonts, Draw: draw, Previews: previews, Office: c.officeFolder})
	c.labels, _ = store.(agent.LabelStore) // the answers "yes, in this conversation" are kept with it
	if err != nil {
		return nil, "", err
	}
	c.mountApp(ctx, srv)
	return srv, where, nil
}

// mountApp adds the app's routes to serve's own.
func (c *cli) mountApp(ctx *orpheus.Context, srv *serve.Server) {
	srv.Mount("GET /metrics", c.metrics.Handler()) // behind the token: the counts tell what the agents do
	c.mountSettings(ctx, srv)
	c.mountProfiles(ctx, srv)
	c.mountChatMode(ctx, srv)
	c.mountWorkdir(srv)
	c.mountScratchpads(srv)
	c.mountNotifications(srv)
	c.mountComponents(srv)
	c.mountTriggers(ctx, srv)
	c.mountWorkflows(ctx, srv)
	c.mountMore(ctx, srv)
	c.mountProjects(srv)
	if c.embeddedApp != nil { // the desktop window's serve
		c.mountLocal(srv)
	}
	c.mountState(ctx, srv)
	c.mountSetup(ctx, srv)
}

// checkProfileFlag: --profile names default or a profile of the file.
func (c *cli) checkProfileFlag(ctx *orpheus.Context) error {
	if p := ctx.GetGlobalFlagString("profile"); p != "" && p != "default" {
		if _, ok := c.conf().Profiles[p]; !ok {
			return errors.New(clierr.Usage, "no profile "+p+" in "+c.configName())
		}
	}
	return nil
}

// profilesFor are the agents serve runs for f: "default" (the flags and
// environment) and every profile.
func (c *cli) profilesFor(ctx *orpheus.Context, f *config) []serve.Profile {
	out := []serve.Profile{{Name: "default", Title: mainTitle, Description: "Ringil's own agent",
		Model: f.Agent.Model, Thinking: f.Agent.Thinking,
		New: c.runInstance(ctx, "default"), Images: c.readsImages(ctx, "default")}}
	for _, name := range names(f.Profiles) {
		p := f.Profiles[name]
		out = append(out, serve.Profile{Name: name, Title: p.Title, Description: p.Description, Models: p.Models, Model: p.Model, Thinking: p.Thinking, New: c.runInstance(ctx, name),
			Images: c.readsImages(ctx, name)})
	}
	return out
}

// readsImages says whether one of agent name's models reads images, on
// the settings of the moment (its capabilities, providers.go). No model
// is no.
func (c *cli) readsImages(ctx *orpheus.Context, name string) func() bool {
	return func() bool {
		r := c.forRun()
		r.settings = c.settings.pinned()
		role, err := r.servedRole(name)
		if err != nil {
			return false
		}
		r.role = role
		return r.sees(ctx).images
	}
}

// sees is what one of the run's models at least takes beside text, as
// ringil serves it (the router sends an image, a video, a sound, to one
// that takes it).
func (c *cli) sees(ctx *orpheus.Context) seeing {
	var list []providers.Ref
	if res, err := c.resolver(ctx); err == nil {
		list, _ = c.runModels(ctx, res)
	} else {
		list = c.capModels(catalog.Text)
	}
	var out seeing
	for _, m := range list {
		ep, err := c.conf().Providers.At(m.Provider)
		if err != nil {
			continue
		}
		caps := c.servedCaps(m, ep)
		out.images = out.images || caps.Has(catalog.Images)
		out.videos = out.videos || caps.Has(catalog.Video)
		out.audio = out.audio || caps.Has(catalog.Audio)
	}
	return out
}

// seeing is what a run's models take beside text: images, videos, sounds.
type seeing struct{ images, videos, audio bool }

// servedCaps are m's capabilities as ringil serves it at ep: video and
// audio only where its API takes them sent inline (takesVideo,
// takesAudio).
func (c *cli) servedCaps(m providers.Ref, ep providers.Endpoint) catalog.Set {
	caps := c.capsOf(m)
	if !takesVideo(ep) {
		caps &^= catalog.SetOf(catalog.Video)
	}
	if !takesAudio(ep) {
		caps &^= catalog.SetOf(catalog.Audio)
	}
	return caps
}

// heardFormats are the formats of the sounds m is sent at ep, as
// input_audio: none to a model that does not hear.
func (c *cli) heardFormats(m providers.Ref, ep providers.Endpoint) []string {
	if !c.servedCaps(m, ep).Has(catalog.Audio) {
		return nil
	}
	return audioFormats(ep)
}

// serveProfiles gives serve the agents of a revision just applied: a new
// one answers at once, one removed takes no new run.
func (c *cli) serveProfiles(next *config) {
	s := c.serving.Load()
	if s == nil {
		return
	}
	if err := s.srv.SetProfiles(c.profilesFor(s.ctx, next)); err != nil {
		c.note("the agents were not updated: " + err.Error())
	}
}

// servedRole is profile name as ringil.yaml has it now; nil for default.
func (c *cli) servedRole(name string) (*profile, error) {
	if name == "default" {
		return nil, nil
	}
	p, ok := c.conf().Profiles[name]
	if !ok {
		return nil, errors.New(clierr.Usage, "profile "+name+" is no longer in "+c.configName())
	}
	return &p, nil
}

func a2aProfile(ctx *orpheus.Context) string {
	if p := ctx.GetGlobalFlagString("profile"); p != "" {
		return p
	}
	return "default"
}

// runInstance builds a run's agent: a CLI of its own, so that its crew,
// notebooks, task list and approvals are the run's alone. The role is
// read from ringil.yaml as it is now, so that an edit applies to the
// next run.
func (c *cli) runInstance(ctx *orpheus.Context, name string) func(context.Context) (serve.Instance, error) {
	return func(run context.Context) (serve.Instance, error) {
		r := c.forRun()
		r.settings = c.settings.pinned() // the whole run on one revision
		role, err := r.servedRole(name)
		if err != nil {
			return serve.Instance{}, err
		}
		if c.log != nil {
			r.events = []agent.Observer{eventlog.Slog(c.log.With("config", r.conf().shortDigest()))}
		}
		if c.metrics != nil { // a slice of its own: c.events is every run's
			r.events = slices.Concat(r.events, []agent.Observer{c.metrics.Observer(name)})
		}
		r.runConversation, r.project = serve.ConversationOf(run), serve.ProjectOf(run)
		r.chosenModel, r.chosenThinking = serve.ModelOf(run), serve.ThinkingOf(run)
		r.chosenMedia, r.chosenWork, r.open = serve.MediaOf(run), serve.WorkOf(run), serve.OpenOf(run)
		r.noMemory = serve.MemoryOf(run) == agent.MemoryOff
		if err := r.checkRunProject(); err != nil {
			return serve.Instance{}, err
		}
		if r.projectWork != nil {
			r.projectWork.turn.bring(serve.BroughtOf(run))
		}
		r.setUpTrigger(serve.SourceOf(run))
		r.automating = serve.SourceOf(run) == channel.Automate
		r.projecting = serve.SourceOf(run) == channel.Project
		r.inA2A = serve.SourceOf(run) == serve.SourceA2A
		r.inbox = c.inboxOf(r.runConversation)
		r.role, r.roleName = role, name
		a, err := r.agent(ctx)
		if err != nil {
			r.shutdown()
			return serve.Instance{}, err
		}
		return serve.Instance{Agent: a, Crew: r.crew, Close: r.shutdown}, nil
	}
}

// forRun is a CLI for one run of the server: the same settings and shared
// connections, nothing of another run, no terminal.
func (c *cli) forRun() *cli {
	shelf, _ := c.revisions() // none: each run says so again, and writes without steps
	return &cli{others: &elsewhere{}, chatsDir: c.cwd, chooseFolder: c.folderChooser(), revisionShelf: shelf, in: strings.NewReader(""), out: io.Discard, errOut: io.Discard, log: c.log, getenv: c.getenv,
		newProvider: c.newProvider, newAnthropic: c.newAnthropic, guards: c.guards, hidden: c.hidden, turnContext: c.turnContext, configDir: c.configDir, dataDir: c.dataDir, newEmbedder: c.newEmbedder,
		newSandbox: c.newSandbox, cwd: c.cwd, home: c.home, documents: c.documents, server: c.server, remote: c.remote, added: c.added, openWeb: c.openWeb, inImage: c.inImage, shared: true, events: c.events,
		triggers: c.triggers, bridge: c.bridge, slackBridge: c.slackBridge, board: c.board, settings: c.settings, secrets: c.secrets,
		signIns: c.signIns, caps: c.caps, chatgptIssuer: c.chatgptIssuer, chatgptBase: c.chatgptBase, prices: c.prices,
		components: c.components, recordings: c.recordings, fonts: c.fonts, camera: c.camera, press: c.press, traces: c.traces, traceWarned: c.traceWarned, wfRuns: c.wfRuns, serveCtx: c.serveCtx, workflowLife: c.workflowLife, wikis: c.wikis, noWiki: c.noWiki, noJudge: c.noJudge, answers: c.answers, noTitles: c.noTitles,
		keepLock: c.keepLock, learned: &learnedRules{}, actedIn: c.actedIn, labels: c.labels, spend: c.ledger(), budget: newRunBudget()} // a run's own answers: an "always" lasts in ringil.yaml, revoked by editing it
}

// exposeA2A offers a profile (--profile, else default) to other agents, at /a2a on the
// same listener, with the same token.
func (c *cli) exposeA2A(srv *serve.Server, profile, addr string) error {
	h, err := a2a.Expose(srv, profile, a2a.Card{Name: "ringil", Description: "A general agent: answers, reads files, uses its tools.", Version: version, URL: "http://" + addr + a2a.Path})
	if err != nil {
		return err
	}
	srv.Mount(a2a.Path, h)
	srv.Mount("/.well-known/", h)
	c.note("A2A agent at http://" + addr + a2a.Path)
	return nil
}

// shareRemote connects the MCP servers and remote agents once, for every
// run.
func (c *cli) shareRemote(ctx *orpheus.Context) error {
	remote, err := c.remoteTools(ctx)
	if err != nil {
		return err
	}
	c.remote, c.shared, c.added = remote, true, &addedServers{}
	c.addCloser(c.added.close)
	return nil
}

// serveTokenName is the secret that sets serve's bearer token.
const serveTokenName = "RINGIL_SERVE_TOKEN" // #nosec G101 -- the secret's name, not its value

// serveToken is RINGIL_SERVE_TOKEN (the store's, or the environment's), or
// the token kept in the config directory, made the first time.
func (c *cli) serveToken(ctx *orpheus.Context) (token, where string, err error) {
	// From the store alone when there is one: a planted token would be
	// known to whoever planted it (audit 23/11).
	res, err := c.resolver(ctx)
	if err != nil {
		return "", "", err
	}
	if t, found, err := secrets.Lookup(ctx.Context(), storeOnly(res), serveTokenName); err != nil || found && t != "" {
		return t, "from " + serveTokenName, err
	}
	return c.keptServeToken()
}

// keptServeToken is the token kept in the config directory, made the first
// time.
func (c *cli) keptServeToken() (token, where string, err error) {
	base, err := c.configDir()
	if err != nil {
		return "", "", errors.Wrap(err, clierr.Usage, "no user config directory; set RINGIL_SERVE_TOKEN")
	}
	dir := filepath.Join(base, "ringil")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", errors.Wrap(err, clierr.Usage, "cannot create "+dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", "", errors.Wrap(err, clierr.Usage, "cannot open "+dir)
	}
	defer closeQuietly(root)
	path := filepath.Join(dir, tokenFile)
	if info, err := root.Lstat(tokenFile); err == nil {
		t, err := keptToken(root, info, path)
		return t, "in " + path, err
	}
	token, err = newToken(root)
	if stderrors.Is(err, fs.ErrExist) {
		// Another serve made it a moment ago: read theirs once written.
		return awaitToken(root, path)
	}
	if err != nil {
		return "", "", errors.Wrap(err, clierr.Usage, "cannot create "+path)
	}
	return token, "in " + path + " (new)", nil
}

// awaitToken reads a token file another process is writing.
func awaitToken(root *os.Root, path string) (string, string, error) {
	var err error
	for range 20 {
		var info os.FileInfo
		if info, err = root.Lstat(tokenFile); err == nil {
			var t string
			if t, err = keptToken(root, info, path); err == nil {
				return t, "in " + path, nil
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "", "", err
}

// keptToken reads the token file: regular, the user's, readable by no one
// else, 32 characters or more.
func keptToken(root *os.Root, info os.FileInfo, path string) (string, error) {
	bad := errors.New(clierr.Usage, path+" is not a private file with a token of 32 characters or more; remove it to make a new one")
	if !info.Mode().IsRegular() || lockfile.CheckPrivate(info) != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
		return "", bad
	}
	data, err := root.ReadFile(tokenFile)
	if t := strings.TrimSpace(string(data)); err == nil && len(t) >= 32 {
		return t, nil
	}
	return "", bad
}

// newToken makes a token and publishes it whole: written to a file of
// its own, then linked at its name, which fails if another serve
// published one first. A reader never sees it half written.
func newToken(root *os.Root) (string, error) {
	token := rand.Text() + rand.Text()
	tmp := "." + tokenFile + "." + strings.ToLower(rand.Text()[:8]) + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Remove(tmp) }()
	_, err = f.WriteString(token + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	return token, root.Link(tmp, tokenFile)
}

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		return
	}
}

// fileOpener is serve's Config.Open: on one's own computer the app opens
// an artifact's file; in a container it downloads it.
func (c *cli) fileOpener() func(string, bool) error {
	if c.inContainer() {
		return nil
	}
	return desk.OpenFile
}

// fileDeleter is serve's Config.Delete: a deleted artifact's file goes
// to the computer's trash, where the person takes it back; in a
// container, which has no trash, it is deleted (the app says so first).
func (c *cli) fileDeleter() func(string) error {
	if c.inContainer() {
		return os.Remove
	}
	return c.trash
}

// fileEraser is serve's Config.Erase: on one's own computer, a file the
// trash could not take is deleted for good when the person says so; in a
// container Delete deletes for good already.
func (c *cli) fileEraser() func(string) error {
	if c.inContainer() {
		return nil
	}
	return os.Remove
}

// openApp is the app serve.app names, else the one built into the
// desktop binary (nil in the CLI's).
func (c *cli) openApp(dir string) (fs.FS, error) {
	if dir == "" {
		return c.embeddedApp, nil
	}
	app, root, err := appFiles(dir)
	if root != nil {
		c.addCloser(root.Close)
	}
	return app, err
}

// appFiles is the app's folder, when serve.app names one: it must hold
// the app's index.html. The Root stays open until closed.
func appFiles(dir string) (fs.FS, io.Closer, error) {
	if dir == "" {
		return nil, nil, nil
	}
	// through a Root, the check as the serving: a link in the app's
	// folder never serves a file out of it. Open while serve runs.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, errors.Wrap(err, clierr.Usage, "serve.app: cannot open "+dir)
	}
	if info, err := root.Stat("index.html"); err != nil || !info.Mode().IsRegular() {
		_ = root.Close()
		return nil, nil, errors.New(clierr.Usage, "serve.app: "+dir+" holds no index.html of its own (the app's build)")
	}
	return root.FS(), root, nil
}

// voice is the app's speech to text and text to speech: the models of
// transcribe: and speech: as they are when it asks, cached while the
// resolved model list is unchanged so fallback cooldowns survive across
// requests.
func (c *cli) voice(ctx *orpheus.Context) serve.Voice {
	var tr builtVoice[agent.Transcriber]
	var sy builtVoice[agent.Synthesizer]
	return serve.Voice{
		Transcriber: func(reqCtx context.Context) (agent.Transcriber, error) {
			models, err := c.voiceModels(reqCtx, ctx, catalog.Transcribe)
			if err != nil {
				return nil, err
			}
			return tr.of(models, func(m []audioModel) (agent.Transcriber, error) { return buildTranscriber(m, c.switched) })
		},
		Synthesizer: func(reqCtx context.Context) (agent.Synthesizer, error) {
			models, err := c.voiceModels(reqCtx, ctx, catalog.Speech)
			if err != nil {
				return nil, err
			}
			return sy.of(models, func(m []audioModel) (agent.Synthesizer, error) { return buildSynthesizer(m, c.switched) })
		},
	}
}

// voiceModels are the models set for cap, as the settings say now.
func (c *cli) voiceModels(reqCtx context.Context, ctx *orpheus.Context, cap catalog.Capability) ([]audioModel, error) {
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	return c.audioConfigsIn(reqCtx, ctx, res, cap), nil
}

// builtVoice keeps a voice model made, made again only when the models
// set change; none set, none (the zero T).
type builtVoice[T any] struct {
	mu  sync.Mutex
	sig string
	v   T
	set bool
}

// of is the model for models, made by build when they changed.
func (b *builtVoice[T]) of(models []audioModel, build func([]audioModel) (T, error)) (T, error) {
	var none T
	sig := audioModelsSig(models)
	b.mu.Lock()
	if len(models) == 0 {
		b.sig, b.v, b.set = "", none, false
	}
	if len(models) == 0 || (b.set && b.sig == sig) {
		v := b.v
		b.mu.Unlock()
		return v, nil
	}
	b.mu.Unlock()
	built, err := build(models)
	if err != nil {
		return none, err
	}
	b.mu.Lock()
	b.sig, b.v, b.set = sig, built, true
	b.mu.Unlock()
	return built, nil
}

func audioModelsSig(models []audioModel) string {
	var b strings.Builder
	for _, m := range models {
		b.WriteString(m.name)
		b.WriteByte(0)
		b.WriteString(m.cfg.BaseURL)
		b.WriteByte(0)
		b.WriteString(m.cfg.Model)
		b.WriteByte(0)
		if m.cfg.AllowHTTP {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
		b.WriteByte(0)
		if m.gemini {
			b.WriteByte('g')
		} else {
			b.WriteByte('o')
		}
		b.WriteByte(0)
		b.WriteString(m.voice)
		b.WriteByte('\n')
	}
	return b.String()
}

// appLink tells how to open the app: its sign-in link in a terminal; in a
// log (systemd's journal, a file) the link would be readable by others
// for its ten minutes, so there only how to ask one with the token.
func (c *cli) appLink(ctx *orpheus.Context, srv *serve.Server, addr string) {
	if c.conf().Serve.App == "" {
		return
	}
	terminal := c.logIsTerminal()
	base := "http://" + loopbackOf(addr)
	link := base + srv.SignInPath()
	opened := c.wantsBrowser(ctx, terminal) && c.openSignInHere(link) == nil
	switch {
	case opened && terminal:
		c.note("app: opened in the browser; if it did not appear: " + link + " (once, within 10 minutes)")
	case opened: // a log keeps no code
		c.note("app: opened in the browser")
	case terminal:
		c.note("app: " + link + " (opens it once, within 10 minutes)")
	default:
		c.note("app: http://" + loopbackOf(addr) + "/ ; its sign-in link: ringil serve link (in a container: docker exec <name> ringil serve link)")
	}
}

// openSignInHere opens link through the sign-in page in serve's working
// directory; in a container, never (no browser there).
func (c *cli) openSignInHere(link string) error {
	if c.inContainer() {
		return errors.New(clierr.Usage, "no browser in a container")
	}
	dir, err := c.cwd()
	if err != nil {
		return err
	}
	return c.openSignIn(link, dir)
}

// serveListener listens where serve does: on loopback, or anywhere in a
// container. Serve checks it again; here before anything starts (a job).
func (c *cli) serveListener() (net.Listener, error) {
	listen := c.serveListen()
	l, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, errors.Wrap(err, clierr.Usage, "cannot listen on "+listen)
	}
	if addr, ok := l.Addr().(*net.TCPAddr); !ok || (!addr.IP.IsLoopback() && !c.inContainer()) {
		closeQuietly(l)
		return nil, errors.New(clierr.Usage, "serve listens on loopback only (127.0.0.1 or ::1), not "+listen+"; in a container set serve.container (or RINGIL_CONTAINER=1)")
	}
	return l, nil
}

// inContainer: serve runs in a container: serve.container, or
// RINGIL_CONTAINER=1 (as the image sets) inside one, never on a desktop
// whose environment happens to carry it.
func (c *cli) inContainer() bool {
	v := strings.TrimSpace(c.getenv("RINGIL_CONTAINER"))
	return c.conf().Serve.Container || ((v == "1" || strings.EqualFold(v, "true")) && c.inImage != nil && c.inImage())
}

// inImage says whether the process runs in a container, by the marks
// Docker and Podman leave.
func inImage() bool {
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return false
}

// servePeers are the networks serve answers in a container: serve.peers,
// else the container's default gateway (the host).
func (c *cli) servePeers() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, p := range c.conf().Serve.Peers {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(p))
		if err != nil {
			return nil, errors.New(clierr.Usage, "serve.peers: "+p+" is not a network such as 172.17.0.1/32")
		}
		out = append(out, prefix)
	}
	if len(out) == 0 {
		if gw, ok := defaultGateway(); ok {
			out = append(out, netip.PrefixFrom(gw, gw.BitLen()))
		}
	}
	return out, nil
}

// defaultGateway is the IPv4 default gateway from /proc/net/route (a
// Linux container), which is how the host reaches the container.
func defaultGateway() (netip.Addr, bool) {
	data, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return netip.Addr{}, false
	}
	return gatewayOf(string(data))
}

// gatewayOf reads the route table's default route: destination 0, its
// gateway in little-endian hex.
func gatewayOf(table string) (netip.Addr, bool) {
	for _, line := range strings.Split(table, "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		raw, err := hex.DecodeString(f[2])
		if err != nil || len(raw) != 4 || (raw[0]|raw[1]|raw[2]|raw[3]) == 0 {
			continue
		}
		return netip.AddrFrom4([4]byte{raw[3], raw[2], raw[1], raw[0]}), true // little-endian
	}
	return netip.Addr{}, false
}

// serveListen is where serve listens: ringil.yaml's, else the default of
// where it runs.
func (c *cli) serveListen() string {
	if c.conf().Serve.Listen == "" && c.inContainer() {
		return containerListen
	}
	return c.conf().Serve.listen()
}

// cmdServeLink asks the serve running here for a sign-in link of its app
// and prints it: for a serve whose log is not a terminal (a service, a
// container: docker exec ringil ringil serve link).
func (c *cli) cmdServeLink(ctx *orpheus.Context) error {
	link, err := c.signInLink(ctx)
	if err != nil {
		return err
	}
	return c.line(link + "  (opens the app once, within 10 minutes)")
}

// signInLink asks the serve running on this machine for a sign-in link to
// the app, once and within 10 minutes; serve's token proves who asks.
func (c *cli) signInLink(ctx *orpheus.Context) (string, error) {
	token, _, err := c.serveToken(ctx)
	if err != nil {
		return "", err
	}
	addr := localOf(c.serveListen())                              // always this machine's loopback: the token goes nowhere else
	switch state := ourServe(ctx.Context(), addr, token); state { // the token goes only to the serve that proved it holds it
	case serveNone, serveStarting:
		return "", errors.New(clierr.Usage, "no serve answers on "+addr+": start it with ringil serve")
	case serveOther, serveOld:
		return "", portTaken(addr, state)
	}
	req, err := http.NewRequestWithContext(ctx.Context(), http.MethodPost, "http://"+addr+"/v1/signin-links", nil)
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "bad serve address "+addr)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := localHTTP.Do(req) // #nosec G704 -- serve on this machine's loopback
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "no serve answers on "+addr+": start it with ringil serve")
	}
	defer closeQuietly(resp.Body)
	var out struct {
		Path string `json:"path"`
	}
	if resp.StatusCode != http.StatusCreated || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out) != nil || !strings.HasPrefix(out.Path, "/signin?") {
		return "", errors.New(clierr.Usage, "serve gave no sign-in link (status "+strconv.Itoa(resp.StatusCode)+"): is serve.app set?")
	}
	return "http://" + addr + out.Path, nil
}

// localOf is serve's port on this machine's loopback, whatever host
// listen names: its own when a loopback one (::1 too), else ::1 for an
// IPv6 host, else 127.0.0.1.
func localOf(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		host, port = "", "8765"
	}
	ip, _ := netip.ParseAddr(host)
	switch {
	case ip.IsLoopback():
		host = ip.Unmap().String()
	case ip.Is6() && !ip.Is4In6():
		host = "::1"
	default:
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// loopbackOf is listen as this machine reaches it: an address on every
// interface is reached on 127.0.0.1.
func loopbackOf(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func (c *cli) peersText() string {
	peers, _ := c.servePeers()
	if len(peers) == 0 {
		return "no gateway found: the loopback only"
	}
	out := make([]string, len(peers))
	for i, p := range peers {
		out[i] = p.String()
	}
	return strings.Join(out, ", ")
}

// logIsTerminal: serve's log is a terminal, which a person reads.
func (c *cli) logIsTerminal() bool {
	f, ok := c.errOut.(*os.File)
	return ok && term.IsTerminal(int(f.Fd())) // #nosec G115 -- a file descriptor
}

// wantsBrowser: serve opens the app in the browser: started from a
// terminal, or with --open (an installer); never in a container or with
// --no-browser.
func (c *cli) wantsBrowser(ctx *orpheus.Context, terminal bool) bool {
	return !c.inContainer() && !ctx.GetFlagBool("no-browser") && (terminal || ctx.GetFlagBool("open"))
}

// uploads is where the files sent from the app are kept: attachments in
// serve's working directory, where the agents' tools reach them.
// realWorkdir is the folder the chats work in, by its real path (the
// artifacts' paths are real); "" unknown.
func (c *cli) realWorkdir() string {
	work, err := c.cwd()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(work); err == nil {
		return real
	}
	return work
}

func (c *cli) uploads() string {
	work, err := c.cwd()
	if err != nil {
		return ""
	}
	return filepath.Join(work, "attachments")
}
