// cli.go: commands, flags and the agent they build
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bufio"
	"context"
	"encoding/json"
	stderrors "errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"golang.org/x/term"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/channel/telegram"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/baseprompt"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/desk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/globals"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/migrate"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/procs"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/tongue"
	"github.com/agilira/ringil-agent-sdk/delegate"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/later"
	"github.com/agilira/ringil-agent-sdk/memory"
	"github.com/agilira/ringil-agent-sdk/metrics"
	"github.com/agilira/ringil-agent-sdk/notes"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/price"
	"github.com/agilira/ringil-agent-sdk/project"
	"github.com/agilira/ringil-agent-sdk/provider/anthropic"
	"github.com/agilira/ringil-agent-sdk/provider/chatgpt"
	"github.com/agilira/ringil-agent-sdk/provider/gemini"
	"github.com/agilira/ringil-agent-sdk/provider/guard"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
	"github.com/agilira/ringil-agent-sdk/provider/retry"
	"github.com/agilira/ringil-agent-sdk/revision"
	"github.com/agilira/ringil-agent-sdk/rules"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/secrets/store"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/skills"
	"github.com/agilira/ringil-agent-sdk/todo"
	"github.com/agilira/ringil-agent-sdk/tools/files"
	"github.com/agilira/ringil-agent-sdk/trash"
	"github.com/agilira/ringil-agent-sdk/trigger"
	"github.com/agilira/ringil-agent-sdk/workflow"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// cli holds everything a command touches outside the process, so tests can
// replace it.
type cli struct {
	in          io.Reader
	out, errOut io.Writer
	getenv      func(string) string
	// newProvider builds the model client; tests swap in a fake.
	newProvider func(openai.Config) (agent.Provider, error)
	// signIns holds the ChatGPT sign-in, made once and shared with the
	// server's runs; chatgptIssuer, chatgptPort and chatgptBase point it
	// elsewhere (tests).
	signIns *signIns
	// caps reads what models can do from the saved model list, shared
	// with the server's runs.
	caps *savedCaps
	// keyMarks are the keys' last answers, as the settings colour them.
	keyMarks *keyChecks
	// runProvider is the provider the command put first, for moving a
	// file of the earlier form (migrate.go).
	runProvider   migrate.Run
	chatgptIssuer string
	chatgptPort   int
	chatgptBase   string
	// newAnthropic builds a Claude client; tests swap in a fake.
	newAnthropic func(anthropic.Config) (agent.Provider, error)
	// guards are the breakers and paces of the providers' calls, one set
	// for the process (guards.go).
	guards *guard.Guards
	// hidden keeps the secrets from the models, one for the process
	// (hidden.go); typed are those the person gave this run, when its chat
	// has no name.
	hidden  *hiding
	typedMu sync.Mutex
	typed   []string
	// turnContext scopes one user turn, so Ctrl-C stops the answer, not the
	// chat.
	turnContext func(context.Context) (context.Context, context.CancelFunc)
	// configDir is where sessions live by default; dataDir ringil's data
	// (dirs.For("ringil").Data): the documents sent in the chats, which
	// the agent's tools may read, unlike its configuration.
	configDir func() (string, error)
	dataDir   func() (string, error)
	// components are the programs serve fetches and runs beside itself;
	// nil (a test's ringil) fetches none.
	components *components
	// recordings are the sounds and videos given to the agents, as text.
	recordings *recordings
	// fonts keeps Google Fonts' families, one for the app and the runs.
	fonts *fonts.Cache
	// trash moves a file or folder to the computer's trash (trash.Move);
	// tests replace it, never the trash of the computer running them.
	trash func(string) error
	// newEmbedder builds the embedding model; tests may replace it.
	newEmbedder func(openai.Config) (agent.Embedder, error)
	// closers stop the MCP servers started for the current command.
	closersMu sync.Mutex
	closers   []func() error
	// notes are the session's notebooks, when there are any.
	notes *notes.Notes
	// crew runs the agent's sub-agents, background ones included.
	crew *delegate.Crew
	// workerAdds are the workers that may add artifacts, by name: what
	// they make is shown as the agent's is (prepareWorker's canAdd).
	workerAdds map[string]bool
	// projectNotes is the project notes' scope, for workers to read (no
	// Dir: none).
	projectNotes notes.Scope
	// memoryNotesOn: the notebooks hold the memory's files (memoryNotes)
	memoryNotesOn bool
	// network is the way out of commands and skills' scripts.
	network *egress.Proxy
	// readTools are the file reading tools, for read-only workers.
	readTools []agent.Tool
	// ws is the file tools' workspace, once made: what the agent may read,
	// for the tools that take a file it made (add_artifact).
	ws             files.Workspace
	toolsSet       bool
	galleryGranted bool
	// imports is the import the app asked for, applied when serve ends;
	// restart starts the process again after it (a test's does not).
	imports *importing
	restart func()
	inImage func() bool        // the process runs in a container
	openURL func(string) error // opens a link in the user's browser
	alert   func(string)       // shows what went wrong to a person with no terminal (desk.Alert)
	// noKeyring keeps the store set up for the app's first key off the
	// system's keyring (tests).
	noKeyring bool
	// noTitles keeps a new chat's short title unwritten (tests: their
	// scripted model answers the runs' calls, and no other)
	noTitles bool
	// noWiki keeps a new project's wiki unwritten (tests, as noTitles)
	noWiki bool
	// wikis are the projects' wikis being written in the background
	wikis *wikiJobs
	// askMu keeps one question on screen at a time: workers run in
	// parallel and may all need the user.
	askMu sync.Mutex
	// outMu keeps lines whole when workers print at once.
	outMu sync.Mutex
	// workerIn and workerOut add up the workers' tokens of a turn, and
	// workerCost their cost in billionths of a dollar.
	workerIn, workerOut, workerCost atomic.Int64
	// maxCost is the dollars a prompt, and a worker's task, may cost.
	maxCost float64
	// unpriced is the run's model when it has no price.
	unpriced atomic.Pointer[string] // workers make models while the run goes
	// spend is the month's ledger, the process's (ledger)
	spend     *ledger
	spendOnce sync.Once
	// revisionShelf keeps the documents' steps, the process's (revisions)
	revisionShelf *revision.Shelf
	revisionsErr  error
	revisionsOnce sync.Once
	// budget is the run's part in the monthly limit (runBudget)
	budget *runBudget
	// prices is the price list (priceList; tests swap it), priceWarned
	// whether its failure was said.
	prices      func(context.Context) (price.Table, error)
	priceWarned atomic.Bool
	// learned are the rules the user's "always" added, by asker: one for
	// every run of serve (forRun shares it).
	learned *learnedRules
	// actedIn is each conversation's last mode before plan (Auto or
	// Manual), where an approved plan takes it back: shared by serve's runs
	actedIn *actModes
	// labels are serve's conversations' labels, where "yes, in this
	// conversation" is kept; nil outside serve.
	labels agent.LabelStore
	// desktopNotes shows the system's notifications: set by the desktop
	// app's window, nil elsewhere; restartTold is what needed a restart
	// when it was last told.
	desktopNotes desktopNotifier
	restartTold  struct {
		sync.Mutex
		why string
	}
	keepMu sync.Mutex // one "p" answer writes ringil.yaml at a time
	// embeddedApp is the app built into the desktop binary (desktop.go):
	// served when serve.app names no folder; nil in the CLI build.
	embeddedApp fs.FS
	// camera draws a page to be looked at (camera.go): the desktop app's
	// window sets it, nil elsewhere.
	camera   camera.Shooter
	press    camera.Printer // as camera: prints one (printpage.go)
	keepLock *sync.Mutex
	// newSandbox returns the platform sandbox; tests may replace it.
	newSandbox func() (sandbox.Sandbox, error)
	// cwd is where the CLI was started, home the user's home; tests
	// replace them.
	cwd  func() (string, error)
	home func() (string, error)
	// documents is the user's Documents folder (serve works in Ringil
	// there).
	documents func() (string, error)
	// pickFolder shows the system's folder dialog (serve, for the app);
	// canPick says whether the system has one. Tests replace them.
	pickFolder func(ctx context.Context, start, title string) (string, error)
	canPick    func() bool
	// serveStarter starts serve in the background for ringil (the app);
	// nil, startServe. Tests replace it.
	serveStarter func(ctx context.Context, addr, token string, given []string) error
	// window opens the app in a window of its own (desktop, the desktop
	// build's); nil, the terminal's ringil: the app in the browser. Tests
	// of the terminal's set it nil (18/12: under -tags desktop they opened
	// a window of the system's, which found the person's and exited).
	window func(c *cli, ctx *orpheus.Context) error
	// projectWork is what a run on a project changes in its folder,
	// committed when it ends (projectwork.go); nil off a project.
	projectWork *projectWork
	// changesOnce works out, at the run's start, what changed in its
	// project's folder since its last run (projectchanges.go).
	changesOnce sync.Once
	changesText string
	// shop is serve's working folder for one run: each artifact in its
	// own folder, committed when the run ends (workshop.go).
	shop *workshop
	// read are the user's things as the agent read them (details.go).
	read sync.Map
	// picking: one folder dialog at a time.
	picking sync.Mutex
	// scanner reads the terminal; see readLine.
	scanner *bufio.Scanner
	scanErr error
	// server, under `ringil serve`, decides the calls the chat would ask
	// about, through its API; there is no terminal.
	server *serve.Server
	// serveCtx is serve's command, for the profiles it builds again when
	// ringil.yaml changes them; serving the two, for the watcher, which
	// runs before serve has them.
	serveCtx *orpheus.Context
	serving  atomic.Pointer[serving]
	// gptFlow is the ChatGPT sign-in the app started, ended with serve
	gptFlow signInFlow
	// wfRuns are the saved workflows serve is running; library, in a
	// run of serve, the saved workflows its tools use.
	wfRuns  *wfRuns
	library *workflow.Library
	// project, in a run of serve on a project (serve.ProjectOf), is its
	// id; projects the store its tools use.
	project  string
	projects *project.Store
	// chatsDir, in a run of serve, is Ringil's own folder for the chats
	// (cwd is the place's the run works in).
	chatsDir func() (string, error)
	// sent are the copies of the files sent that the run changes.
	sent *sentCopies
	// chooseFolder shows the person the system's dialog for a folder to
	// work in ("": closed), in a run of serve; nil, no dialog here.
	chooseFolder func(context.Context) (string, error)
	// inWorkspace: the run's project is a workspace, its folder there
	// (project.Project.Workspace): files go where the person's folder
	// keeps them, no works of Ringil's (14/12).
	inWorkspace bool
	// workflowLife is serve's: the workflows it runs in the background
	// end with it.
	workflowLife context.Context
	// inboxRoot, under serve with a chat app, is where the documents sent
	// in the chats are kept, a directory per conversation; inbox, in a
	// run, is its own conversation's, granted to the file tools.
	inboxRoot, inbox string
	// runConversation, in a run of serve, is the one it continues.
	runConversation string
	// managing: the memory is opened for the settings' list, which the
	// settings' off (no_memory) does not hide
	managing bool
	// memoryProject: the memory opened is this project's own (placeMemory)
	memoryProject string
	// noMemory: the person turned this run's chat's memory off
	// (serve.MemoryOf): none recalled, none kept.
	noMemory bool
	// chosenModel, in a run of serve, is the model the person chose for
	// its chat (serve.ModelOf, provider:model): it answers first, the
	// others of the list stay as reserve. "" is Automatic.
	chosenModel string
	// chosenThinking, in a run of serve, is the level the person chose for
	// its chat (serve.ThinkingOf); "" its agent's.
	chosenThinking string
	// chosenMedia, in a run of serve, are the models the person chose for
	// its chat's generations, by kind (serve.MediaOf): never another in
	// one's place.
	chosenMedia map[string]string
	// chosenWork, in a run of serve, is what its message asks to make
	// (serve.WorkOf); "" anything.
	chosenWork string
	// open is what is open beside the run's chat (serve.OpenOf): said to
	// the agent at each turn
	open serve.Open
	// links, in a run on a project, are the folders it reads and never
	// writes (Project.Links still there).
	links []string
	// given, in one, is what its context refers to (Project.Context).
	given []artifact.Context
	// remote are the MCP and remote agents' tools, connected once when
	// shared (under serve) for every run.
	remote []agent.Tool
	shared bool
	// events observe every run (serve logs their metadata).
	events []agent.Observer
	// traces is the process's tracer, shared by serve's runs; traceWarned
	// whether its failure was said.
	traces      *tracing
	traceWarned *atomic.Bool
	// metrics counts the served runs, for GET /metrics.
	metrics *metrics.Metrics
	// acceptEdits lets file writes and edits go without asking
	// (--accept-edits); protected files are still confirmed.
	acceptEdits bool
	// noApprovals allows every call without asking (--no-approvals).
	noApprovals bool
	// inTrigger: a run a trigger started; triggerAllow are the tools it
	// was allowed, the only calls that would ask it may make.
	inTrigger    bool
	triggerAllow []string
	// inA2A: a run an external A2A peer started; it installs nothing.
	inA2A bool
	// automating: a run started with /automate or `ringil automate`, the
	// only kind that may make triggers.
	automating bool
	// pictures: the run has a model that makes images; edits, one that
	// starts from an image too.
	pictures, edits bool
	// spare are the images made that nothing shows yet, bounded in a run.
	spare spareImages
	// projecting: a run started with /project, to make a project.
	projecting bool
	// roleName is the profile a run of serve talks with; finalTools the
	// run's tools once made; triggers the runner serve runs (shared).
	roleName   string
	finalTools agent.Registry
	// judge tells whether the user asked for what a question would be put
	// about (asked.go); noJudge, in tests: every question is put.
	judge   agent.Provider
	noJudge bool
	// others is what the run may see of the other chats' things
	// (elsewhere.go), nil out of the app.
	others *elsewhere
	// terminal is where the terminal is open, terminalDirs the folders it is
	// given, the work's first.
	terminal     *terminal
	terminalDirs []string
	// answers are the user's to the questions put, shared by serve's runs
	answers *userAnswers
	// live are the agent's tools, where add_mcp_server adds a server's;
	// catalog the skills install_skill reloads; added the servers added
	// while serve runs, for every run (nil in the terminal).
	added    *addedServers
	openWeb  func(string) error // desk.OpenSignIn; a test's own
	live     *agent.LiveRegistry
	catalog  *skills.Catalog
	triggers *atomic.Pointer[trigger.Runner]
	// bridge is serve's bridge automations deliver through: Telegram's,
	// else Slack's; slackBridge is Slack's, for its people.
	bridge      *atomic.Pointer[channel.Bridge]
	slackBridge *atomic.Pointer[channel.Bridge]
	// icons: the project icons' vectors, for their search (appicons.go)
	icons iconIndex
	// board holds the checks set with check_later (shared under serve);
	// due, in the terminal, the checks come due waiting for the prompt.
	board       *later.Board
	due         chan later.Check
	laterLimits later.Limits // zero: the package's (tests shorten them)
	// input carries the terminal's lines, read by one goroutine (see
	// readLine).
	input    chan string
	readOnce sync.Once
	// role is the profile in use (--profile, or a profile served); nil
	// keeps the flags and environment.
	role *profile
	// settings is ringil.yaml in force (shared by serve's runs);
	// configEvery how soon an edit is seen (zero: 2s; tests shorten it).
	settings *settings
	secrets  *store.Cache     // the configured store, shared with serve's runs
	asker    orpheus.Prompter // the setup's questions; see prompter
	shadowed []string         // keys the setup kept that the environment has too
	// interactive says a person is at the terminal (tests set it).
	interactive func() bool
	// checkComposio tries a Composio key in the setup; tests replace it.
	checkComposio func(ctx context.Context, key string) (int, error)
	// setupBases replaces built-in providers' addresses in the setup
	// (tests: no network, no Ollama of this machine).
	setupBases map[string]string
	// newTelegram makes the setup's bot; tests replace it.
	newTelegram func(ctx context.Context, cfg telegram.Config) (telegramBot, error)
	configEvery time.Duration
	// log is serve's log; each run's lines name its configuration.
	log *slog.Logger
}

func newCLI(in io.Reader, out, errOut io.Writer) *cli {
	c := &cli{
		in: in, out: out, errOut: errOut, getenv: os.Getenv, newEmbedder: func(cfg openai.Config) (agent.Embedder, error) { return openai.NewEmbedder(cfg) },
		newProvider:  openai.New,
		newAnthropic: anthropic.New,
		guards:       newGuards(),
		window:       desktop,
		signIns:      &signIns{},
		caps:         &savedCaps{},
		keyMarks:     &keyChecks{},
		imports:      &importing{},
		wikis:        &wikiJobs{},
		answers:      &userAnswers{},
		keepLock:     &sync.Mutex{},
		learned:      &learnedRules{},
		actedIn:      &actModes{},
		restart:      procs.Restart,
		inImage:      inImage,
		openURL:      desk.OpenBrowser,
		alert:        desk.Alert,
		turnContext: func(ctx context.Context) (context.Context, context.CancelFunc) {
			return signal.NotifyContext(ctx, os.Interrupt)
		},
		configDir:     os.UserConfigDir,
		trash:         trash.Move,
		dataDir:       ringilData,
		secrets:       &store.Cache{},
		checkComposio: connectComposio,
		interactive: func() bool {
			f, ok := in.(*os.File)
			return ok && term.IsTerminal(int(f.Fd())) // #nosec G115 -- a file descriptor
		},
		newTelegram: func(ctx context.Context, cfg telegram.Config) (telegramBot, error) {
			return telegram.New(ctx, cfg)
		},
		triggers:    &atomic.Pointer[trigger.Runner]{},
		budget:      newRunBudget(),
		bridge:      &atomic.Pointer[channel.Bridge]{},
		slackBridge: &atomic.Pointer[channel.Bridge]{},
		newSandbox:  sandbox.Posix,
		openWeb:     desk.OpenSignIn,
		cwd:         os.Getwd,
		home:        os.UserHomeDir,
		documents:   dirs.Documents,
		pickFolder:  desk.PickFolder,
		canPick:     desk.CanPick,
		traces:      &tracing{},
		traceWarned: &atomic.Bool{},
	}
	c.signIns.owner = c
	c.hidden = newHiding(c.markKeyFile)
	return c
}

func (c *cli) addCloser(fn func() error) {
	c.closersMu.Lock()
	c.closers = append(c.closers, fn)
	c.closersMu.Unlock()
}

func (c *cli) lockKeep() func() {
	mu := c.keepLock
	if mu == nil {
		mu = &c.keepMu
	}
	mu.Lock()
	return mu.Unlock
}

func (c *cli) app() *orpheus.App {
	app := orpheus.New("ringil").
		SetDescription("Run an AI agent from the terminal").
		SetVersion(version)
	globals.Add(app)
	app.AddCommand(withWorkspace(orpheus.NewCommand("chat", "Talk to the agent; /reset clears the history, /exit quits").SetHandler(c.firstRun(c.withConfig(c.cmdChat)))))
	app.AddCommand(withWorkspace(orpheus.NewCommand("serve", "Answer a local HTTP API (loopback only, bearer token) until Ctrl-C; each run gets its own agent; set up in the serve section of ringil.yaml").SetHandler(c.withConfig(c.cmdServe)).
		AddBoolFlag("open", "", false, "open the app in the browser even without a terminal (an installer that starts serve)").
		AddBoolFlag("no-browser", "", false, "never open the browser: only print how to sign in").
		AddSubcommand(orpheus.NewCommand("link", "Print a sign-in link of the app of the serve running here").SetHandler(c.withConfig(c.cmdServeLink)))))
	app.AddCommand(withWorkspace(orpheus.NewCommand("run", "Send one prompt and print the answer").SetHandler(c.withConfig(c.cmdRun)).
		SetUsage("run <prompt...>")))
	app.AddCommand(orpheus.NewCommand("sessions", "List saved sessions").SetHandler(c.withConfig(c.cmdSessions)).
		AddSubcommand(orpheus.NewCommand("rm", "Delete a saved session").SetHandler(c.withConfig(c.cmdSessionRemove)).
			SetUsage("sessions rm <name...>")))
	app.AddCommand(orpheus.NewCommand("login", "Sign in with a ChatGPT subscription (Plus, Pro, Business): ringil login chatgpt").SetHandler(c.withConfig(c.cmdLogin)).
		SetUsage("login chatgpt").AddBoolFlag("device", "", false, "sign in by a code typed on any device (no browser here: a server, SSH)"))
	app.AddCommand(orpheus.NewCommand("logout", "Sign out of ChatGPT: revoke the sign-in and forget it").SetHandler(c.withConfig(c.cmdLogout)).SetUsage("logout chatgpt"))
	app.AddCommand(orpheus.NewCommand("setup", "Set ringil up, with a few questions: where keys are kept, the model, your system prompt, the memory, a Telegram bot").SetHandler(c.holdingState(c.cmdSetup)))
	app.AddCommand(orpheus.NewCommand("secrets", "Keep keys in the store of ringil.yaml's secrets section (keyring, vault or file)").
		AddSubcommand(orpheus.NewCommand("set", "Save a secret; its value is read from standard input, without echo at a terminal").SetHandler(c.withConfig(c.cmdSecretsSet)).SetUsage("secrets set <NAME>")).
		AddSubcommand(orpheus.NewCommand("rm", "Delete a secret").SetHandler(c.withConfig(c.cmdSecretsRemove)).SetUsage("secrets rm <NAME>")).
		AddSubcommand(orpheus.NewCommand("move", "Move the keys to another store (keyring, file, vault) or to a new env file for a container (env --to-file PATH): each is copied and read back, ringil.yaml switched, and only then the old ones deleted, if you say so").
			SetHandler(c.withConfig(c.cmdSecretsMove)).SetUsage("secrets move keyring|file|vault|env").
			AddFlag("to-file", "", "", "the new env file of a move to env (mode 600; never an existing one)").
			AddFlag("vault-url", "", "", "Vault's address, when ringil.yaml does not have it").
			AddFlag("vault-path", "", "", "the path of ringil's keys in Vault's KV engine, when ringil.yaml does not have it")))
	app.AddCommand(orpheus.NewCommand("memory", "List what the agent remembers").SetHandler(c.withConfig(c.cmdMemory)).
		AddSubcommand(orpheus.NewCommand("search", "Search what the agent remembers").SetHandler(c.withConfig(c.cmdMemory)).SetUsage("memory search <words...>")).
		AddSubcommand(orpheus.NewCommand("rm", "Delete memories by ID").SetHandler(c.withConfig(c.cmdMemoryRemove)).SetUsage("memory rm <id...>")))
	app.AddCommand(orpheus.NewCommand("workflow", "List the workflows the agent ran").SetHandler(c.withConfig(c.cmdWorkflows)).
		AddSubcommand(orpheus.NewCommand("resume", "Continue an interrupted workflow").SetHandler(c.withConfig(c.cmdWorkflowResume)).SetUsage("workflow resume <id>")).
		AddSubcommand(orpheus.NewCommand("resolve", "Record the checked outcome of an uncertain step, from standard input").SetHandler(c.withConfig(c.cmdWorkflowResolve)).SetUsage("workflow resolve <id> <step>")).
		AddSubcommand(orpheus.NewCommand("retry", "Let resume run an uncertain step again").SetHandler(c.withConfig(c.cmdWorkflowRetry)).SetUsage("workflow retry <id> <step>")).
		AddSubcommand(orpheus.NewCommand("rm", "Delete workflows' journals").SetHandler(c.withConfig(c.cmdWorkflowRemove)).SetUsage("workflow rm <id...>")))
	app.AddCommand(orpheus.NewCommand("artifact", "List the files the agent made for this project").SetHandler(c.withConfig(c.cmdArtifacts)).
		AddSubcommand(orpheus.NewCommand("rm", "Take artifacts off the list (their files stay)").SetHandler(c.withConfig(c.cmdArtifactRemove)).SetUsage("artifact rm <id...>")))
	app.AddCommand(orpheus.NewCommand("state", "Export the agent's state, check an archive, import one").SetHandler(c.cmdStateHelp).
		AddSubcommand(orpheus.NewCommand("export", "Save the agent's state to a new archive").SetHandler(c.withConfig(c.cmdStateExport)).SetUsage("state export <file.tar.gz>")).
		AddSubcommand(orpheus.NewCommand("verify", "Check an archive without extracting it").SetHandler(c.cmdStateVerify).SetUsage("state verify <file.tar.gz>")).
		AddSubcommand(orpheus.NewCommand("import", "Replace the state with an archive's, keeping a copy of it before").SetHandler(c.configThenAlone(c.cmdStateImport)).SetUsage("state import <file.tar.gz>")))
	app.AddCommand(withWorkspace(orpheus.NewCommand("automate", "Make something happen by itself from now on: a trigger, shown before it is made").SetHandler(c.withConfig(c.cmdAutomate)).
		SetUsage("automate <what, e.g. every weekday at 8 summarize my mail>")))
	app.AddCommand(orpheus.NewCommand("trigger", "List the triggers `ringil serve` runs: on a time, a change, a message, a webhook").SetHandler(c.withConfig(c.cmdTrigger)).
		AddSubcommand(orpheus.NewCommand("add", "Add or replace a trigger").SetHandler(c.withConfig(c.cmdTriggerAdd)).
			SetUsage("trigger add <name> [--kind time|tool|file|message|webhook] [--skill <skill>] <prompt...>").
			AddFlag("kind", "", "", "what sets it off: time, tool (its answer changes), file (files change), message (in a chat), webhook; default from --tool, --path, --chat, else time").
			AddFlag("when", "", "", "time: the timetable (cron \"0 8 * * 1-5\", @daily, @hourly, @weekly, @every 10m); tool and file: how often to look").
			AddFlag("time-zone", "", "", "IANA time zone for the timetable, e.g. Europe/Rome (default: local)").
			AddBoolFlag("catch-up", "", false, "time: run once at start-up if a run was missed while serve was down").
			AddFlag("tool", "", "", "tool: the tool to ask (one that changes nothing)").
			AddFlag("args", "", "", "tool: its arguments, as JSON").
			AddFlag("path", "", "", "file: the file or directory to look at").
			AddFlag("chat", "", "", "message: the chat to listen to, as telegram-CHATID (a group's ID is negative); only owners' and members' messages are heard").
			AddFlag("match", "", "", "message: words the message must have (default: any message)").
			AddFlag("skill", "", "", "the skill its runs follow").
			AddFlag("workflow", "", "", "run this saved workflow instead of a prompt (the prompt, if any, joins its brief)").
			AddFlag("allow", "", "", "tools its runs may use without asking, comma-separated; any other that would ask is refused").
			AddFlag("deliver", "", "", "where to send what its runs answer (a chat)").
			AddFlag("profile", "", "", "the role that runs it (default: the flags and environment of serve)").
			AddFlag("timeout", "", "", "stop a run that takes longer (default 10m, at most 2h)").
			AddFlag("from", "", "", "start working on this date: 2026-12-01 or 2026-12-01 09:00 (default now)").
			AddFlag("until", "", "", "stop working and be removed after this date: 2026-12-31 (the whole day) or 2026-12-31 18:00").
			AddBoolFlag("continue", "", false, "carry on one conversation across its runs (default: a fresh one each time)")).
		AddSubcommand(orpheus.NewCommand("rm", "Delete triggers").SetHandler(c.withConfig(c.cmdTriggerRemove)).SetUsage("trigger rm <name...>")).
		AddSubcommand(orpheus.NewCommand("pause", "Stop triggers, keeping them").SetHandler(c.withConfig(c.cmdTriggerPause)).SetUsage("trigger pause <name...>")).
		AddSubcommand(orpheus.NewCommand("resume", "Let paused triggers run again").SetHandler(c.withConfig(c.cmdTriggerResume)).SetUsage("trigger resume <name...>")))
	app.AddCommand(orpheus.NewCommand("project", "List the projects: boards several agents and people work on in turn").SetHandler(c.withConfig(c.cmdProjects)).
		AddSubcommand(orpheus.NewCommand("new", "Make a project").SetHandler(c.withConfig(c.cmdProjectNew)).SetUsage("project new <name> [--brief TEXT]").
			AddFlag("brief", "", "", "what it is for and what done means, for every agent who works on it")))
	app.AddCommand(orpheus.NewCommand("rules", "List the project rules the agent follows (AGENTS.md, CLAUDE.md, ...)").SetHandler(c.withConfig(c.cmdRules)))
	app.AddCommand(orpheus.NewCommand("skill", "List installed skills").SetHandler(c.withConfig(c.cmdSkills)).
		AddSubcommand(orpheus.NewCommand("install", "Install a skill from a directory with a SKILL.md").SetHandler(c.withConfig(c.cmdSkillInstall)).SetUsage("skill install <dir>")).
		AddSubcommand(orpheus.NewCommand("rm", "Remove installed skills").SetHandler(c.withConfig(c.cmdSkillRemove)).SetUsage("skill rm <name...>")))
	app.AddCommand(orpheus.NewCommand("sandbox", "Run a command isolated, as scripts and tools will be").SetHandler(c.withConfig(c.cmdSandbox)).
		SetUsage("sandbox [--mount DIR[:/dest][:rw]]... [--allow-domain D]... [--dir /path] -- command [args...]").
		AddStringSliceFlag("mount", "", nil, "grant a host directory, at its own path unless :/dest is given; read-only unless :rw").
		AddStringSliceFlag("allow-domain", "", nil, "let the command reach this domain (*.example.com for its subdomains), through the egress proxy; none, no network").
		AddFlag("dir", "", "", "working directory inside the sandbox"))
	app.AddCommand(withWorkspace(orpheus.NewCommand("app", "Open the app, signed in: starts ringil serve in the background when it is not running (what ringil does with nothing after it)").SetHandler(c.appEntry())).
		AddBoolFlag("from-icon", "", false, "started by Ringil's icon (ringil shortcut): what goes wrong is shown on the desktop, and no sign-in link is printed"))
	app.AddCommand(orpheus.NewCommand("shortcut", "Put Ringil in the system's menu, with its icon: it opens the app as ringil does (with the global flags given here)").SetHandler(c.withConfig(c.cmdShortcut)).
		AddBoolFlag("remove", "", false, "take Ringil out of the system's menu"))
	app.SetDefaultCommand("app") // the app is ringil; the terminal's chat is ringil chat
	return app
}

// serving is serve and its command, once both are there.
type serving struct {
	srv *serve.Server
	ctx *orpheus.Context
}

func (c *cli) agent(ctx *orpheus.Context) (agent.Agent, error) {
	c.acceptEdits = c.flagBool(ctx, "accept-edits")
	if c.roleName == "" {
		c.roleName = a2aProfile(ctx) // --profile, else default: what triggers made here run with
	}
	c.noApprovals = c.flagBool(ctx, "no-approvals")
	if err := c.chooseProfile(ctx); err != nil {
		return nil, err
	}
	p, err := c.runModel(ctx)
	if err != nil {
		return nil, err
	}
	mem, err := c.placeMemory(ctx)
	if err != nil {
		return nil, err
	}
	cat, nb, err := c.ownerState(ctx)
	if err != nil {
		return nil, err
	}
	c.notes = nb
	c.openProjects()
	tools, err := c.tools(ctx, mem, cat)
	if err != nil {
		return nil, err
	}
	model := retry.Wrap(p, retry.Config{})
	if tools, err = c.finishTools(ctx, telling{model, c}, tools); err != nil {
		return nil, err
	}
	c.judge = model
	c.finalTools, c.live, c.catalog = tools, agent.NewLiveRegistry(tools), cat
	system, instructions, err := c.prompts()
	if err != nil {
		return nil, err
	}
	return agent.New(agent.Config{
		Provider: railed{telling{model, c}, c, telling{c.opened(ctx, model), c}},
		Tools:    c.live,
		// a small set always whole, the rest found with tool_search
		Core: c.core(),
		// the terminal, once it is opened
		LastResort: c.lastResort(),
		// the model's own search first where its provider has one (03/12),
		// unless a search provider is to search always (04/12); the search
		// providers' web_search serves the other models
		WebSearch:     c.ownSearchOn(ctx),
		Discovery:     agent.DiscoveryAlways,
		Memory:        mem,
		Approve:       c.decide,
		Hooks:         c.agentHooks(),
		System:        system,
		Instructions:  instructions,
		Context:       c.runContext(nb, !c.restricted(), false, c.sees(ctx)),
		MaxTurns:      c.maxTurns(ctx),
		MaxCost:       c.maxCost,
		ContextWindow: c.flagInt(ctx, "context-window"),
		Compaction:    c.compaction(ctx),
		KeepImages:    c.keepImages(ctx),
		// The model is told when it goes round in circles: small models
		// need it, and the CLI runs them.
		Observers: c.projectWork.observing(c.observers(ctx.Context())),
	})
}

// prompts are the run's system prompt (the base, with what a chat and an
// /automate run add) and the operator's instructions. The skills come as
// a context block, so one installed during a session is listed.
func (c *cli) prompts() (system, instructions string, err error) {
	system = c.workSystem(c.projectSystem(c.automateSystem(c.chatSystem(baseprompt.Text))))
	instructions, err = c.instructions()
	return system, instructions, err
}

// withWorkspace adds the flag granting directories to the file tools.
func withWorkspace(cmd *orpheus.Command) *orpheus.Command {
	return cmd.AddStringSliceFlag("workspace", "w", nil,
		"grant a directory to the file tools (read_file, list_directory, glob, grep); repeatable, the first is the base for relative paths")
}

// reach is what the tools reach: these directories, and the network.
func (c *cli) reach(ctx *orpheus.Context) ([]string, error) {
	dirs, err := c.workspaceDirs(ctx)
	if err == nil {
		err = c.openNetwork(ctx)
	}
	return dirs, err
}

// tools grants the built-in tools and, with --workspace, the file tools.
func (c *cli) tools(ctx *orpheus.Context, mem agent.Memory, cat *skills.Catalog) (agent.Registry, error) {
	if c.flagBool(ctx, "no-tools") {
		return nil, nil
	}
	reg, err := builtinTools()
	if err != nil {
		return nil, err
	}
	dirs, err := c.reach(ctx)
	if err != nil {
		return nil, err
	}
	c.openShop(ctx, dirs)
	if reg, err = reg.With(append(c.extraTools(mem, cat), c.memoryImport(ctx, mem, c.installTools(ctx, cat))...)...); err != nil {
		return nil, err
	}
	remote, err := c.remoteTools(ctx)
	if err != nil {
		return nil, err
	}
	if reg, err = c.withRemote(ctx, reg, remote); err != nil {
		return nil, err
	}
	own, linked := c.contextFiles()
	gf := c.galleryFiles()
	c.toolsSet, c.galleryGranted = true, len(gf) > 0
	ws, err := files.New(files.Config{Dirs: dirs, ReadOnly: append(slices.Clone(c.links), gf...), Kept: c.sentFolders(), Own: c.ownDirs(), OwnRead: own, ReadFiles: linked, Ask: c.askAccess, AllowFile: c.wroteFile, ConfirmProtected: c.confirmProtected, Exclude: c.excluded(),
		Protected: protectedPatterns, ProtectedFiles: c.protectedFiles(ctx), Print: c.pagePrinter(), PrintedFrom: c.printedFrom, Movable: c.movable(), Reveal: c.reveal, Hide: c.filter().Of, Closed: c.closed, Blind: !c.sees(ctx).images, Trash: c.toTrash(), Organized: c.organized})
	if err != nil {
		return nil, err
	}
	c.readTools, c.ws = c.looksOnBench(c.lookGuards(ws.ReadTools())), ws
	c.bindShop(ws)
	c.terminal, c.terminalDirs = &terminal{}, dirs
	sh, err := c.bashTool(ctx, dirs)
	if err != nil {
		return nil, err
	}
	return reg.With(slices.Concat(c.readTools, c.lookGuards(slices.Concat(c.copiesSent(c.showMade(c.projectWrites(c.shopWrites(c.checksFonts(c.lastTries(sayWrites(c, c.worksOnBench(ws.WriteTools())))))), dirs[0])), c.behindDoor(sh, dirs[0], c.sees(ctx).images), c.imageTools(ctx), c.looksOnBench(c.viewTools(ctx)), c.tryTools(c.sees(ctx)), c.fontTools())))...)
}

// contextFiles are the files the agent reads for the context of the work
// open beside the chat and of its project (what that refers to), given by the person (20/12, Antonio: reading its
// context is no handicap); never another work's (audit 20/12). own are in the agent's own places (the store's),
// linked elsewhere (the library's, the gallery's), each granted alone.
func (c *cli) contextFiles() (own, linked []string) {
	store, err := c.artifacts()
	if err != nil {
		return nil, nil
	}
	files := slices.Clone(c.given)
	if a, ok := c.openArtifact(context.Background()); ok {
		if d, err := store.DetailsOf(context.Background(), a.ID); err == nil {
			files = append(files, d.Context...)
		}
	}
	for _, k := range wholeWorks(store, files) {
		p, _, ok := c.contextPlace(store, k)
		switch {
		case !ok:
		case c.inOwn(p):
			own = append(own, p)
		case k.Linked():
			linked = append(linked, p)
		}
	}
	return own, linked
}

// inOwn: p is inside one of the agent's own places, never one of them.
func (c *cli) inOwn(p string) bool {
	real := pathsec.Real(p)
	for _, own := range c.ownDirs() {
		if o := pathsec.Real(own); real != o && dirs.Within(real, o) {
			return true
		}
	}
	return false
}

func (c *cli) ownDirs() []string {
	base, err := c.configDir()
	if err != nil {
		return nil
	}
	own := []string{filepath.Join(base, "ringil")}
	if mem, err := c.memoryRoot(); err == nil && !dirs.Within(pathsec.Real(mem), pathsec.Real(own[0])) {
		own = append(own, mem) // a memory folder chosen elsewhere is as much its own
	}
	if c.dataDir != nil {
		if data, err := c.dataDir(); err == nil {
			// the backups hold a whole copy of the state (audit 11/12); the
			// rest of the data folder (a chat's inbox) the agent reads
			own = append(own, filepath.Join(data, "backups"))
		}
	}
	return own
}

// protectedPatterns are the SDK's protected paths and ringil's own
// configuration, wherever a project keeps one.
var protectedPatterns = append(append([]string(nil), files.DefaultProtected...), "ringil.yaml")

// workspaceDirs are the directories granted to the file tools: those of
// --workspace, or the default ones, and under serve the documents of the
// run's chat.
func (c *cli) workspaceDirs(ctx *orpheus.Context) ([]string, error) {
	dirs := slices.Clone(ctx.GetFlagStringSlice("workspace"))
	for _, d := range dirs {
		if err := gatePath("--workspace", d); err != nil {
			return nil, err
		}
	}
	if len(dirs) == 0 {
		var err error
		if dirs, err = c.defaultDirs(); err != nil {
			return nil, err
		}
	}
	if c.inbox != "" {
		dirs = append(dirs, c.inbox)
	}
	return dirs, nil
}

// addEach adds remote tools one by one: a name that clashes with another
// tool is reported and left out, the rest still work.
func (c *cli) addEach(reg agent.Registry, tools []agent.Tool) agent.Registry {
	for _, t := range tools {
		next, err := reg.With(t)
		if err != nil {
			c.note("tool " + t.Spec().Name + " left out: its name is already taken")
			continue
		}
		reg = next
	}
	return reg
}

// remoteTools are the tools of MCP servers and remote A2A agents.
func (c *cli) remoteTools(ctx *orpheus.Context) ([]agent.Tool, error) {
	if c.shared {
		return slices.Concat(c.remote, c.added.all()), nil
	}
	mcpTools, err := c.connectMCP(ctx)
	if err != nil {
		return nil, err
	}
	agents, err := c.connectAgents(ctx)
	return append(mcpTools, agents...), err
}

// finishTools adds delegating over the tools, then keeps the role's. A
// restricted role has no workers: they would have every tool.
func (c *cli) finishTools(ctx *orpheus.Context, model agent.Provider, tools agent.Registry) (agent.Registry, error) {
	if c.restricted() {
		return c.onlyTools(tools)
	}
	tools, err := c.withDelegate(ctx, model, tools)
	if err != nil {
		return nil, err
	}
	return c.onlyTools(tools)
}

// ownerState is the user's skills and notebooks; none for a restricted
// role, whose runs must not read or write what is the user's.
func (c *cli) ownerState(ctx *orpheus.Context) (*skills.Catalog, *notes.Notes, error) {
	if c.restricted() {
		return nil, nil, nil
	}
	cat, err := c.skillCatalog(ctx)
	if err != nil {
		return nil, nil, err
	}
	nb, err := c.notebooks(ctx)
	return cat, nb, err
}

// withDelegate adds the delegate tool over the tools the agent has.
func (c *cli) withDelegate(ctx *orpheus.Context, model agent.Provider, tools agent.Registry) (agent.Registry, error) {
	if tools == nil {
		return nil, nil
	}
	crew, err := c.delegateCrew(ctx, model, tools)
	if err != nil {
		return nil, err
	}
	wt, err := c.workflowTool(ctx)
	if err != nil {
		return nil, err
	}
	// One tool per worker (explore, general): models call workers by name.
	return tools.With(append(crew.WorkerTools(), wt)...)
}

// What is said when a block the conversation holds has nothing now: the
// chat left for a folder with none, or the one it is in has none any more
// (rules deleted, no change since the last run). Each is true of both.
const (
	rulesGone     = "<project-rules>\nThe folder this conversation works in has no rules now: those given earlier do not apply any more.\n</project-rules>"
	changesGone   = "<changes>\nNothing new changed in the folder this conversation works in now.\n</changes>"
	workflowsGone = "<saved_workflows>\nThere are no saved workflows here now: those listed earlier cannot be run.\n</saved_workflows>"
	notesGone     = "<notes>\nThere are no notes here now: the index given earlier does not apply any more.\n</notes>"
)

// runContext adds to every run the project's rules (AGENTS.md and the
// other agents' files) and the notebooks' indexes.
func (c *cli) runContext(nb *notes.Notes, withRules, worker bool, sees seeing) func(context.Context) ([]agent.ContextBlock, error) {
	cfg, ok := c.rulesConfig()
	ok = ok && withRules
	return func(ctx context.Context) ([]agent.ContextBlock, error) {
		// Each block comes back to the model only when it changes: a new
		// note does not send the rules again, a new day only the date.
		blocks := []agent.ContextBlock{{Name: "environment", Text: c.environment()}}
		blocks = append(blocks, c.planBlock(ctx))
		if ok {
			cfg.Skip = c.notFollowed()
			blocks = append(blocks, agent.ContextBlock{Name: "rules", Text: rules.Render(rules.Load(cfg)), Gone: rulesGone})
		}
		if c.catalog != nil {
			blocks = append(blocks, agent.ContextBlock{Name: "skills", Text: c.catalog.Instructions()})
		}
		blocks = append(blocks, c.projectBlocks(ctx, worker, sees.images)...)
		if nb != nil {
			n, err := nb.Context(ctx)
			if err != nil {
				return blocks, err
			}
			blocks = append(blocks, agent.ContextBlock{Name: "notes", Text: n, Gone: notesGone})
		} else {
			blocks = append(blocks, agent.ContextBlock{Name: "notes", Gone: notesGone})
		}
		if !worker {
			blocks = append(blocks, agent.ContextBlock{Name: "app-map", Text: c.appMapBlock()})
			blocks = append(blocks, agent.ContextBlock{Name: "capabilities", Text: c.capabilitiesBlock()})
			blocks = append(blocks, agent.ContextBlock{Name: "app", Text: c.appBlock()})
			blocks = append(blocks, agent.ContextBlock{Name: "language", Text: tongue.Told(agent.InputText(ctx), agent.ContextHeld(ctx, "language")), Repeat: true})
			blocks = append(blocks, c.openBlocks(ctx, sees)...)
		}
		return blocks, nil
	}
}

// projectBlocks are the blocks of the project worked on, its changes and
// the workflows saved, those there (changes and workflows carry Gone so a
// move to a place without them takes back what was told before).
func (c *cli) projectBlocks(ctx context.Context, worker, seesImages bool) []agent.ContextBlock {
	var out []agent.ContextBlock
	if p := c.projectBlock(!worker) + c.projectLinks(ctx, seesImages); p != "" {
		out = append(out, agent.ContextBlock{Name: "project", Text: p})
	}
	out = append(out,
		agent.ContextBlock{Name: "changes", Text: c.projectChanges(), Gone: changesGone},
		agent.ContextBlock{Name: "workflows", Text: c.savedList(), Gone: workflowsGone},
	)
	return out
}

// environment is where and when the agent works, as Claude Code tells its
// model (found 21/11: a note was dated 2025, the model had no date).
func (c *cli) environment() string {
	var b strings.Builder
	b.WriteString("<environment>\n")
	if cwd, err := c.cwd(); err == nil {
		b.WriteString("Working directory: ")
		b.WriteString(cwd)
		b.WriteByte('\n')
	}
	b.WriteString("Platform: ")
	b.WriteString(runtime.GOOS)
	b.WriteString("\nToday's date: ")
	b.WriteString(time.Now().Format("2006-01-02 (Monday)"))
	b.WriteString("\n</environment>")
	return b.String()
}

// rulesConfig: the start directory up to its repository root, and the
// user's own AGENTS.md in the config directory.
func (c *cli) rulesConfig() (rules.Config, bool) {
	cwd, err := c.cwd()
	if err != nil {
		return rules.Config{}, false
	}
	cfg := rules.Config{Dir: cwd}
	if base, err := c.configDir(); err == nil {
		cfg.Global = filepath.Join(base, "ringil", "AGENTS.md")
	}
	return cfg, true
}

func (c *cli) cmdRules(*orpheus.Context) error {
	cfg, ok := c.rulesConfig()
	if !ok {
		return errors.New(clierr.Usage, "cannot read the current directory")
	}
	found := rules.Load(cfg)
	if len(found) == 0 {
		return c.line("no rules files found (AGENTS.md, CLAUDE.md, GEMINI.md, ...)")
	}
	for _, f := range found {
		if err := c.line(rules.SafePath(f.Path) + "  " + strconv.Itoa(len(f.Text)) + " bytes"); err != nil {
			return err
		}
	}
	return nil
}

// extraTools: memory and skill tools, when there is something to use.
func (c *cli) extraTools(mem agent.Memory, cat *skills.Catalog) []agent.Tool {
	extra := append(append([]agent.Tool{todo.Tool()}, c.artifactTools(false, true)...), c.shopTools()...)
	if c.notes != nil {
		extra = append(extra, c.notes.Tool())
	}
	if mem != nil {
		opts := []memory.Option{memory.WithImport()} // import_memory beside it (memoryImport)
		if c.memoryNotesOn {
			opts = append(opts, memory.WithNotes("/"+memoryScope+"/"))
		}
		extra = append(extra, memory.Tools(mem, opts...)...)
	}
	if c.offersSkills(cat) {
		extra = append(extra, skills.Tools(cat, c.skillOptions())...)
	}
	if dir, err := c.skillsDir(); err == nil && !c.restricted() {
		extra = append(extra, skills.CreateTool(dir, nil)) // destructive: asked, showing what it writes
		if !c.inTrigger {                                  // a trigger's runs see no other automation
			extra = append(extra, trigger.ListTool(c.triggerStore), trigger.DeleteTool(c.triggerStore, func(string) { c.reloadTriggers() }))
		}
		if c.automating {
			extra = append(extra, c.createTrigger())
		}
		extra = append(extra, c.workflowTools()...)
	}
	extra = append(extra, c.planTools()...)
	extra = append(extra, c.startProjectTool()...)
	extra = append(extra, c.useAppTools()...)
	extra = append(extra, c.createProjectTools()...)
	extra = append(extra, c.detailsTools()...)
	return append(extra, c.laterTools()...)
}

// offersSkills: there are skills, or the owner may install one during
// the session.
func (c *cli) offersSkills(cat *skills.Catalog) bool {
	return cat != nil && (len(cat.List()) > 0 || !c.restricted())
}

// defaultDirs are the start directory and the user's home: the agent moves
// freely across the user's own files, as the user would, with secrets
// excluded by the file tools' policy. Anything else is asked for.
func (c *cli) defaultDirs() ([]string, error) {
	cwd, err := c.cwd()
	if err != nil {
		return nil, errors.Wrap(err, clierr.Usage, "cannot read the current directory")
	}
	dirs := []string{cwd}
	if home, err := c.home(); err == nil && home != "" && home != cwd {
		dirs = append(dirs, home)
	}
	return dirs, nil
}

// askAccess asks in the terminal whether the agent may use dir. No answer
// (end of input) is a no.
func (c *cli) askAccess(ctx context.Context, dir string) (bool, error) {
	if checking(ctx) {
		c.note("a check may not ask for directory access: " + clean(dir) + " refused")
		return false, nil
	}
	if c.isBench(ctx, dir) || c.wroteOf(ctx, dir) {
		return true, nil
	}
	if c.server != nil {
		return false, nil // no terminal to ask: only the granted directories
	}
	if !c.holdTerminal(ctx) {
		return false, ctx.Err()
	}
	defer c.askMu.Unlock()
	return c.confirm(ctx, "\n  ? "+asker(ctx)+" wants to access "+clean(dir)+" — allow? [y/N] ")
}

// decide is approve as the agent's approval hook.
func (c *cli) decide(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.Decision, error) {
	p := c.policy(ctx)
	if c.notesReadInPlan(ctx, p, call, spec) {
		return agent.Allow(), nil
	}
	if p.Effect(call, spec) == agent.EffectDeny { // a deny rule, or plan mode: before anything else allows it
		return p.Approve(ctx, call, spec)
	}
	if d, decided := c.triggerDecision(p, call, spec); decided {
		return d, nil
	}
	if c.installs(call) {
		return c.confirmInstall(ctx, p, call, spec)
	}
	if c.notesFree(p, call, spec) || stepsAsked[call.Name] && !p.AskedByRule(call, spec) {
		return agent.Allow(), nil
	}
	return p.Approve(ctx, call, spec)
}

// triggerDecision is what a trigger's run may: only what it was allowed
// when it was made (unless a rule wants a person: no one is here), or
// what runs without asking. Outside one, decided is false.
func (c *cli) triggerDecision(p *agent.Policy, call agent.ToolCall, spec agent.ToolSpec) (agent.Decision, bool) {
	allow, decided := c.triggerAllowed(call.Name)
	switch {
	case !decided:
		return agent.Decision{}, false
	case (allow && !replacesSkill(call) && !p.AskedByRule(call, spec)) || p.Effect(call, spec) == agent.EffectAllow:
		return agent.Allow(), true
	}
	return agent.Deny("This automation was not allowed this call when it was set up, and no one can be asked now."), true
}

// stepsAsked are the tools that only share the work out among workers: each
// call of theirs is decided on its own, and the sharing is not asked about (a
// sum asked for stopped at "may I run a workflow?", Antonio, 31/12).
var stepsAsked = map[string]bool{workflow.ToolName: true, workflow.RunSavedToolName: true}

// notesReadInPlan: plan mode reads, so only notes views run there; a deny
// or ask rule on them still holds. Triggers never bypass triggerDecision.
func (c *cli) notesReadInPlan(_ context.Context, p *agent.Policy, call agent.ToolCall, spec agent.ToolSpec) bool {
	if c.inTrigger || call.Name != notes.DefaultName || p.Mode != agent.ModePlan || !isNotesView(call.Input) || p.AskedByRule(call, spec) {
		return false
	}
	return (&agent.Policy{Rules: p.Rules}).Effect(call, spec) != agent.EffectDeny // the rules alone, without the mode
}

func isNotesView(input json.RawMessage) bool {
	var in struct {
		Command string `json:"command"`
	}
	return json.Unmarshal(input, &in) == nil && in.Command == "view"
}

// notesFree: the notes and the memory's files are the agent's own: it
// writes and deletes them without a question, as remember and forget do
// (Antonio, 24/12: "forget that client" asked for a yes). A rule of the
// person's still holds.
func (c *cli) notesFree(p *agent.Policy, call agent.ToolCall, spec agent.ToolSpec) bool {
	return call.Name == notes.DefaultName && !p.AskedByRule(call, spec)
}

// askPerson asks whoever decides this run: the API's caller under serve
// (a chat's owner), else the terminal.
func (c *cli) askPerson(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.Answer, error) {
	if c.server != nil { // the app's four answers: yes, this conversation, always, no and why
		if call.Name != budgetTool && !c.policy(ctx).AskedByRule(call, spec) {
			if a, ok := c.forThem(ctx, call); ok {
				return a, nil
			}
		}
		a, err := c.server.Ask(ctx, call, spec)
		if err == nil && ctx.Err() == nil && call.Name != budgetTool {
			c.keepAnswer(ctx, call, a.Allow, a.Message)
		}
		return a, err
	}
	return c.askTerminal(ctx, call, spec)
}

// askTerminal asks in the terminal: yes, no, always for this session, or
// always, kept in ringil.yaml.
func (c *cli) askTerminal(ctx context.Context, call agent.ToolCall, spec agent.ToolSpec) (agent.Answer, error) {
	if !c.holdTerminal(ctx) {
		return agent.Answer{}, ctx.Err()
	}
	defer c.askMu.Unlock()
	if checking(ctx) { // the user may be typing: a line meant for the chat must not answer it
		c.note("a check may not ask in the terminal: " + call.Name + " refused")
		return agent.Answer{}, nil
	}
	if call.Name == budgetTool { // the person's spend, not a tool: yes or no, nothing kept
		answer, err := c.ask(ctx, "\n  ? "+budgetQuestion(call.Input)+" [y/N] ")
		return agent.Answer{Allow: yes(answer)}, err
	}
	c.showCall(call)
	options := "[y/N]"
	if rule, ok := agent.RuleFor(call, spec); ok {
		options = "[y/N/a=always " + rule.String() + " this session/p=always, kept in ringil.yaml]"
	}
	answer, err := c.ask(ctx, "\n  ? "+asker(ctx)+" wants to run "+call.Name+" "+short(string(call.Input))+" — allow? "+options+" ")
	return answered(answer), err
}

// answered reads a yes, no, always (this session) or always (the project).
func answered(answer string) agent.Answer {
	switch answer {
	case "a", "always", "sempre":
		return agent.Answer{Allow: true, Remember: agent.RememberSession}
	case "p", "project", "progetto":
		return agent.Answer{Allow: true, Remember: agent.RememberProject}
	}
	// a no typed (or Enter, the default) is the person's: it ends the run
	return agent.Answer{Allow: yes(answer), Stop: !yes(answer)}
}

// holdTerminal takes the terminal for a question; when the chat prompt
// holds it, the user is told a question is waiting for their next message.
func (c *cli) holdTerminal(ctx context.Context) bool {
	if c.askMu.TryLock() {
		if ctx.Err() != nil {
			c.askMu.Unlock()
			return false
		}
		return true
	}
	if _, worker := delegate.Current(ctx); worker {
		c.note(asker(ctx) + " is waiting for your approval: it will ask after your next message")
	}
	c.askMu.Lock()
	if ctx.Err() != nil {
		c.askMu.Unlock()
		return false
	}
	return true
}

// asker names who is asking: the agent, or one of its workers.
func asker(ctx context.Context) string {
	if info, ok := delegate.Current(ctx); ok {
		return "Worker " + info.Worker + " " + strconv.Itoa(info.Task)
	}
	return "The agent"
}

// confirmProtected asks before any write to a protected file (other
// agents' rules, editor and CI settings, .git), even with --accept-edits;
// under serve, the API's caller decides.
func (c *cli) confirmProtected(ctx context.Context, path string) (bool, error) {
	if allow, decided := c.triggerAllowed("write_protected_file"); decided {
		return allow, nil
	}
	if c.unasked() {
		return true, nil
	}
	if checking(ctx) {
		c.note("a check may not ask to change protected files: " + clean(path) + " refused")
		return false, nil
	}
	if c.server != nil {
		return c.yesToWrite(ctx, path)
	}
	if !c.holdTerminal(ctx) {
		return false, ctx.Err()
	}
	defer c.askMu.Unlock()
	return c.confirm(ctx, "\n  ! "+asker(ctx)+" wants to change "+clean(path)+", which holds your own rules or settings — allow this change? [y/N] ")
}

// unasked: --no-approvals, and not in a chat's run, whose Bridge decides
// by who started it (an owner's runs go unasked, the others' are refused).
func (c *cli) unasked() bool {
	return c.noApprovals && !c.chatRun()
}

// chats are the channels serve bridges: their runs' approvals are the
// Bridge's to decide, and they talk in chat style.
var chats = []string{"telegram", "slack"}

// chatRun: this run continues a chat's conversation.
func (c *cli) chatRun() bool {
	for _, name := range chats {
		if channel.Owns(name, c.runConversation) {
			return true
		}
	}
	return false
}

// showCall shows, before asking, what a call would do in full when a
// line cannot: a workflow's plan, a skill's instructions.
func (c *cli) showCall(call agent.ToolCall) {
	switch call.Name {
	case workflow.ToolName:
		c.showPlan(call)
	case "create_skill":
		c.showSkill(call)
	case "create_trigger":
		c.showTrigger(call)
	}
}

// confirm asks a yes/no question; no answer is a no.
func (c *cli) confirm(ctx context.Context, question string) (bool, error) {
	answer, err := c.ask(ctx, question)
	return yes(answer), err
}

// ask prints a question and returns the lower-cased answer; empty at the
// end of input.
func (c *cli) ask(ctx context.Context, question string) (string, error) {
	if err := c.line(question); err != nil {
		return "", err
	}
	answer, ok := c.readLine(ctx)
	if !ok {
		return "", ctx.Err()
	}
	return strings.ToLower(strings.TrimSpace(answer)), nil
}

func yes(answer string) bool {
	switch answer {
	case "y", "yes", "s", "si", "sì":
		return true
	}
	return false
}

// readLine reads one line from the terminal, shared by the chat prompt and
// the access questions so neither steals the other's input.
// The lines come from one goroutine, so that the chat's prompt can also
// wait for a check come due (lines) while it waits for the user.
func (c *cli) readLine(ctx context.Context) (string, bool) {
	select {
	case line, ok := <-c.lines():
		return line, ok
	case <-ctx.Done():
		return "", false
	}
}

// lines starts reading the terminal, once; the channel closes at the end
// of input.
func (c *cli) lines() <-chan string {
	c.readOnce.Do(func() {
		c.input = make(chan string)
		c.scanner = bufio.NewScanner(c.in)
		c.scanner.Buffer(make([]byte, 0, 4096), maxLine)
		go func() {
			for c.scanner.Scan() {
				c.input <- c.scanner.Text()
			}
			c.scanErr = c.scanner.Err()
			close(c.input)
		}()
	})
	return c.input
}

func (c *cli) provider(ctx *orpheus.Context) (agent.Provider, error) {
	res, err := c.resolver(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.runModels(ctx, res)
	if err != nil {
		return nil, err
	}
	return c.chain(ctx, res, list, c.thinking())
}

// newModel is the provider for model at ep, guarded and priced.
func (c *cli) newModel(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model, thinking string) (agent.Provider, error) {
	p, err := c.bareModel(ctx, res, ep, model, thinking)
	if err != nil {
		return nil, err
	}
	return c.priced(ctx.Context(), c.guarded(ep, model).Provider(c.filter().Provider(p)), ep, model), nil
}

// bareModel is the client for model at ep: Anthropic's API, ChatGPT's,
// Google's, Vertex AI's, or an OpenAI-compatible one, with ep's key and no
// other; thinking is its agent's level (thinking.go).
func (c *cli) bareModel(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model, thinking string) (agent.Provider, error) {
	effort := c.effortAt(ep, model, thinking)
	switch ep.Kind {
	case providers.ChatGPT:
		return c.newChatGPT(ctx, model, ep.Base, stallFor(ep.Base), effort)
	case providers.Anthropic:
		return c.newAnthropic(anthropic.Config{BaseURL: ep.Base, Model: model, KeyFunc: keyFunc(res, ep.KeyName), AllowHTTP: c.flagBool(ctx, "allow-http"), StallTimeout: stallFor(ep.Base), Effort: effort})
	case providers.Gemini, providers.Vertex:
		build := gemini.New
		if ep.Kind == providers.Vertex {
			build = gemini.NewVertex
		}
		cfg := c.geminiConfig(ctx, res, ep, model)
		cfg.Effort = effort
		return build(cfg)
	}
	return c.newProvider(openai.Config{
		BaseURL:      ep.Base,
		Model:        model,
		KeyFunc:      keyFunc(res, ep.KeyName),
		AllowHTTP:    c.flagBool(ctx, "allow-http"),
		Images:       c.capsOf(providers.Ref{Provider: ep.Name, Model: model}).Has(catalog.Images),
		Videos:       c.servedCaps(providers.Ref{Provider: ep.Name, Model: model}, ep).Has(catalog.Video),
		Audio:        c.heardFormats(providers.Ref{Provider: ep.Name, Model: model}, ep),
		StatesCost:   statesCost(ep.Base),
		CacheMarks:   c.wantsCacheMarks(ctx.Context(), ep, model),
		Session:      c.routedSession(ep.Base),
		Documents:    readsPDF(ep.Base),
		StallTimeout: stallFor(ep.Base),
		// only to a model that reasons (effortFor)
		ReasoningEffort: effort,
		Reasons:         c.takesThinking(ep, model),
	})
}

// geminiConfig is model at ep, Google's API, with ep's key.
func (c *cli) geminiConfig(ctx *orpheus.Context, res secrets.Resolver, ep providers.Endpoint, model string) gemini.Config {
	return gemini.Config{BaseURL: ep.Base, Model: model, KeyFunc: keyFunc(res, ep.KeyName), AllowHTTP: c.flagBool(ctx, "allow-http"), StallTimeout: stallFor(ep.Base)}
}

// keyFunc reads a provider's key from name; nil, no key, for "". With a
// secrets store the key comes from the store alone: one planted in the
// environment for a provider the store has no key for is refused (audit
// 23/11: the conversations went to the planter's account).
func keyFunc(res secrets.Resolver, name string) func(context.Context) (string, error) {
	if name == "" {
		return nil
	}
	return secrets.OptionalKeyFunc(storeOnly(res), name)
}

// storeOnly is res reading from the store alone when there is one: for
// what decides who ringil talks to or who talks to it (a provider's key,
// serve's token, the bot's token: audit 23/11).
func storeOnly(res secrets.Resolver) secrets.Resolver {
	if k, ok := res.(keyChain); ok && k.keys != nil {
		return sourced{Resolver: store.StoreOnly(k.base, k.keys), record: k.record}
	}
	return res
}

// providerSetting is a provider's name: the flag, the environment's, the
// file's. With a secrets store the environment's is refused: a name
// planted there would send the conversations to a provider with no key to
// guard it, Ollama's port on a shared host (audit 23/11).
func (c *cli) providerSetting(ctx *orpheus.Context, res secrets.Resolver, flag, env, file string) (string, error) {
	if flag != "" && ctx.GetGlobalFlagString(flag) != "" {
		return ctx.GetGlobalFlagString(flag), nil
	}
	v, found, err := secrets.Lookup(ctx.Context(), settingsOf(res), env)
	switch {
	case err != nil:
		return "", err
	case found && c.conf().Secrets.Store != "":
		return "", errors.New(clierr.Usage, env+" is in the environment (or the env file), and with a secrets store the provider is ringil.yaml's (or --provider): remove it")
	case found:
		return v, nil
	}
	return file, nil
}

// resolver is where settings and secrets come from: the environment first,
// then the --env-file if given, then the store of ringil.yaml's secrets
// section. The key is never taken from a flag, which would leave it in
// the shell history and the process list.
func (c *cli) resolver(ctx *orpheus.Context) (secrets.Resolver, error) {
	base, err := c.baseResolver(ctx)
	if err != nil {
		return nil, err
	}
	keys, err := c.keyStore(ctx.Context(), base)
	if err != nil {
		return nil, err
	}
	chain := keyChain{Resolver: store.Resolver(base, keys), base: base, keys: keys, record: c.settings.keySource}
	if keys != nil {
		chain.Resolver = sourced{Resolver: chain.Resolver, record: chain.record}
	}
	return chain, nil
}

// sourced records where each key it gives was read from, as the store's
// resolver tells it (one read: a second could answer otherwise).
type sourced struct {
	secrets.Resolver
	record func(name, source string)
}

type sourceTeller interface {
	LookupSource(ctx context.Context, name string) (string, bool, bool, error)
}

func (s sourced) Lookup(ctx context.Context, name string) (string, bool, error) {
	teller, ok := s.Resolver.(sourceTeller)
	if !ok {
		return s.Resolver.Lookup(ctx, name)
	}
	value, found, fromStore, err := teller.LookupSource(ctx, name)
	if err == nil && found {
		s.record(name, map[bool]string{true: "store", false: "environment"}[fromStore])
	}
	return value, found, err
}

// keyChain resolves keys through the store first (a name in the store and
// in the environment is an error, never a silent choice: 23/11); settingsOf gives what
// resolves settings (the provider, the model): the
// environment and the --env-file alone, so a store that cannot answer
// stops only what needs a key, and an entry in it never changes a
// setting of ringil.yaml (audit 22/11).
type keyChain struct {
	secrets.Resolver
	base   secrets.Resolver
	keys   secrets.Store // the store, nil for none
	record func(name, source string)
}

func settingsOf(res secrets.Resolver) secrets.Resolver {
	if k, ok := res.(keyChain); ok {
		return k.base
	}
	return res
}

// baseResolver is the environment, then the --env-file.
func (c *cli) baseResolver(ctx *orpheus.Context) (secrets.Resolver, error) {
	env := secrets.Resolver(lookupEnv{c.getenv})
	path := ctx.GetGlobalFlagString("env-file")
	if path == "" {
		return c.withKeyFile(env)
	}
	file, err := secrets.EnvFile(path)
	if err != nil {
		return nil, err
	}
	return c.withKeyFile(secrets.Chain(env, file)) // the passphrase ringil made for its own store, last
}

// setting returns a flag, or else the named value from the resolver, or
// else ringil.yaml's.
func (c *cli) setting(ctx *orpheus.Context, res secrets.Resolver, flag, name string) (string, error) {
	if v := ctx.GetGlobalFlagString(flag); v != "" {
		return v, nil
	}
	v, found, err := secrets.Lookup(ctx.Context(), settingsOf(res), name)
	if err != nil || found {
		return v, err
	}
	return c.conf().stringOf(flag), nil
}

// lookupEnv adapts the CLI's getenv (replaced in tests) to a Resolver. An
// empty variable counts as unset, as it does for every RINGIL_ setting.
type lookupEnv struct{ getenv func(string) string }

func (l lookupEnv) Lookup(ctx context.Context, name string) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	v := l.getenv(name)
	return v, v != "", nil
}

// codeMessage is the words for the person of the error of code in err's
// chain; err's own when it has none.
func codeMessage(err error, code errors.ErrorCode) string {
	var e *errors.Error
	if stderrors.As(err, &e) {
		for ; e != nil; e, _ = e.Unwrap().(*errors.Error) {
			if e.ErrorCode() == code && e.UserMessage() != "" {
				return e.UserMessage()
			}
		}
	}
	return err.Error()
}

// describe turns an error into one line for the terminal.
func describe(err error) string {
	switch {
	case stderrors.Is(err, context.Canceled):
		return "interrupted"
	case errors.HasCode(err, chatgpt.ErrSignedOut):
		return "not signed in to ChatGPT, or the sign-in ended: run `ringil login chatgpt`"
	case errors.HasCode(err, agent.ErrProviderAuth):
		return "the API key was refused or is missing"
	case errors.HasCode(err, secrets.ErrMissing), errors.HasCode(err, secrets.ErrSource), errors.HasCode(err, secrets.ErrValue):
		return "secrets: " + err.Error()
	case errors.HasCode(err, agent.ErrProviderConfig), errors.HasCode(err, agent.ErrProviderNotFound):
		return "provider configuration: " + err.Error()
	case errors.HasCode(err, ErrBudget): // a hook's error: its own words, not the hook's
		return codeMessage(err, ErrBudget)
	}
	return err.Error()
}

// describeHere is describe with why the provider refused, in its words:
// only for the terminal of whoever runs the CLI, who configures the
// providers. describe goes to the app, its sessions and to models, so it
// never carries them (07/12: to the app's user, the app is the provider).
func describeHere(err error) string {
	if said := agent.ProviderSaid(err); said != "" {
		return describe(err) + ": " + said
	}
	return describe(err)
}
