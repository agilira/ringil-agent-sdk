// bash.go: the bash tool
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package bash is the agent's shell: one tool, bash, that runs a command
// line in the working directory and returns its output and exit status.
//
// Commands run in the sandbox and need no one's yes there. The sandbox
// lets a command read the system, the working directory and what the host
// grants (a toolchain, the user's git settings), and write only the
// working directory and a private temporary directory and home, both gone
// when the command ends. Inside the working directory the file tools'
// secrets stay hidden and the files they protect (agents' rules, editor
// settings, a repository's hooks and configuration) stay read-only:
// changing those goes through edit_file, which asks. The network is off,
// or, with allowed domains or a way to ask, reaches only those domains
// through an egress proxy (package egress).
//
// Two things need the user's yes, through Config.Confirm (none refuses):
//   - a command run outside the sandbox, which the model asks for when a
//     command cannot work inside it, and every command where there is no
//     sandbox;
//   - a dangerous command, sandbox or not: deleting a tree, discarding
//     uncommitted work, rewriting history, pushing (see Dangerous).
//
// The shell is bash; on Windows it is the system's PowerShell 5.1, under
// the same tool's name, so that a host's rules and profiles hold on both.
// The sandbox there has no network, and a folder it cannot grant (a whole
// disk, the home) leaves every command to the user's yes.
//
// Git has no tool of its own: it is a command like any other. Reading the
// repository and committing work in the sandbox; pushing asks.
package bash

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/egress"
	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// Error codes.
const (
	// ErrConfig: the configuration is invalid.
	ErrConfig errors.ErrorCode = "BASH_CONFIG"
	// ErrRefused: the user, or the absence of a way to ask, refused the
	// command.
	ErrRefused errors.ErrorCode = "BASH_REFUSED"
	// ErrInput: the model's arguments are unusable.
	ErrInput errors.ErrorCode = "BASH_INPUT"
	// ErrRun: the command could not be started.
	ErrRun errors.ErrorCode = "BASH_RUN"
)

// Defaults.
const (
	DefaultTimeout = 2 * time.Minute
	MaxTimeout     = 10 * time.Minute
	// DefaultMaxOutput bounds the output returned to the model, in bytes:
	// the start and the end are kept.
	DefaultMaxOutput = 30000
)

// Reason says why a command needs the user's yes.
type Reason string

const (
	// Unsandboxed: the command runs outside the sandbox, with the user's
	// rights.
	Unsandboxed Reason = "unsandboxed"
	// Destructive: the command is dangerous (Request.Why says how).
	Destructive Reason = "dangerous"
)

// Request is what the user is asked to allow.
type Request struct {
	Command string
	Dir     string
	Reason  Reason
	// Why lists what makes the command dangerous, when it is.
	Why []string
	// Explanation is the model's reason for running outside the sandbox.
	Explanation string
}

// Config configures the tool.
type Config struct {
	// Dir is the working directory: commands start there, and it is the
	// only host directory a sandboxed command can write.
	Dir string
	// Start, when set, is where commands start instead, a directory in
	// Dir: the work a host has the agent on, moving (files' SetStart);
	// one outside Dir is not used. The description then names no folder.
	Start func() string
	// Sandbox runs sandboxed commands; nil uses this system's. Where there
	// is none, or on Windows it cannot take Dir, every command needs the
	// user's yes.
	Sandbox sandbox.Sandbox
	// Exclude are the secrets hidden in Dir and the Read directories:
	// files.DefaultExclude when nil.
	Exclude []string
	// Protected are the paths kept read-only in Dir: files.DefaultProtected
	// when nil. A repository stays usable: of .git only the hooks, the
	// configuration and info/ are read-only, so committing works.
	Protected []string
	// Kept are folders in Dir, by their paths, that the command about to run
	// on ctx may read and not write; nil, none.
	Kept func(ctx context.Context) []string
	// Parts are folders of which the command about to run sees some paths
	// alone, wherever they show (Dir itself, a Read directory above them);
	// asked before each command. Nil, none.
	Parts func() []Part
	// Read are host files and directories a sandboxed command may read,
	// at their own paths: toolchains, ~/.gitconfig, the home. The secrets
	// where they lie in them are hidden (files.Anchored: their top, and
	// the paths like .config/gh), without walking them; Dir, which
	// commands write, has all its secrets hidden. ReadDefaults suggests
	// the usual ones.
	Read []string
	// Home is HOME inside the sandbox, a private empty directory where Read
	// paths below it appear; default the user's home path. It is not used
	// when Dir is the home or above it.
	Home string
	// Path is PATH inside the sandbox; default the host's PATH entries the
	// sandbox can see.
	Path []string
	// First are directories whose programs come before those of Path: each
	// one in Dir or a Read directory, or it is left out.
	First []string
	// Env are extra variables for sandboxed commands.
	Env map[string]string
	// Proxy is the egress proxy sandboxed commands reach the network
	// through: the domains it allows, or asks the user about. Nil, no
	// network.
	Proxy *egress.Proxy
	// Confirm asks the user to allow a command; nil refuses every command
	// that needs it.
	Confirm func(ctx context.Context, req Request) (bool, error)
	// Never are host paths no sandbox may be granted: the agent's own
	// settings and sessions. Empty, the program's own places
	// (dirs.Program().Own()); NoNever grants them like any other path.
	Never   []string
	NoNever bool
	// Limits are the sandbox's per-process limits; zero values take the
	// tool's defaults (more processes and CPU time than the sandbox's own,
	// for builds and test runs).
	Limits    sandbox.Limits
	MaxOutput int
	// Timeout is a command's when the model sets none (DefaultTimeout);
	// MaxTimeout is the most it may set (MaxTimeout).
	Timeout, MaxTimeout time.Duration
	// BackgroundTimeout stops a background command that runs this long
	// (DefaultBackgroundTimeout).
	BackgroundTimeout time.Duration
	// Description replaces the tool's own description, which assumes the
	// file tools are there: a host with other tools says what fits.
	Description string
}

// Part is a folder of which a command sees some paths alone.
type Part struct {
	Dir  string
	Show []string // absolute, in Dir
}

type tool struct {
	cfg       Config
	box       sandbox.Sandbox
	noBox     error // why there is no sandbox
	home      string
	homeShown string
	path      []string

	runMu sync.Mutex // one sandboxed command starts at a time
	jobs  jobs

	liveMu sync.Mutex
	live   map[*capture]liveRun // sandboxed commands running, by output
}

// liveRun is a sandboxed command running: when it started and the
// repositories as they were then.
type liveRun struct {
	at    time.Time
	repos repoState
}

type input struct {
	Command     string `json:"command" desc:"The command line, run in the working directory by the shell the tool's description names."`
	Timeout     int    `json:"timeout,omitempty" desc:"Seconds before the command is stopped (the tool's description says the default and the most)." min:"1"`
	Background  bool   `json:"background,omitempty" desc:"Run in the background (a server, a watcher, a long build): the tool returns at once with a job ID; read the output with bash_output, stop it with bash_kill."`
	Unsandboxed bool   `json:"unsandboxed,omitempty" desc:"Run outside the sandbox, with the user's rights. Only for what the sandbox stops: a command that failed because of it (no network to a domain, a path it cannot write), or the system's installer for a program the user asked for. The user must approve."`
	Reason      string `json:"reason,omitempty" desc:"With unsandboxed: why the sandbox is not enough, shown to the user."`
}

// Shell is a bash tool with its background commands.
type Shell struct{ t *tool }

// New returns a Shell for cfg.
func New(cfg Config) (*Shell, error) {
	t, err := newTool(cfg)
	if err != nil {
		return nil, err
	}
	return &Shell{t: t}, nil
}

// Tools are bash, and bash_output and bash_kill for the commands it runs
// in the background.
func (s *Shell) Tools() []agent.Tool {
	bash := agent.NewTool("bash", s.t.description(), s.t.call, agent.Destructive(), agent.OpenWorld(), agent.SelfConfirms())
	return []agent.Tool{bash, s.t.outputTool(), s.t.killTool()}
}

// Close stops the background commands and waits for them, and for the
// checks of what they left in the repositories: call it when the agent is
// done (a session, a server's run), or they run on until their timeout,
// unchecked. Commands asked for afterwards are refused.
func (s *Shell) Close() error { return s.t.close() }

func newTool(cfg Config) (*tool, error) {
	dir, err := workDir(cfg.Dir)
	if err != nil {
		return nil, err
	}
	cfg.Dir = dir
	defaults(&cfg)
	t := &tool{cfg: cfg, box: cfg.Sandbox}
	if t.box == nil {
		t.box, t.noBox = platformSandbox()
	}
	if t.noBox == nil {
		t.noBox = noSandbox(dir)
	}
	if err := t.settle(); err != nil {
		return nil, err
	}
	return t, nil
}

// defaults fills what cfg leaves to the tool.
func defaults(cfg *Config) {
	if len(cfg.Never) == 0 && !cfg.NoNever {
		if d, err := dirs.Program(); err == nil {
			cfg.Never = d.Own()
		}
	}
	if cfg.MaxOutput <= 0 {
		cfg.MaxOutput = DefaultMaxOutput
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.MaxTimeout <= 0 {
		cfg.MaxTimeout = MaxTimeout
	}
}

// workDir resolves the working directory, which must exist.
func workDir(dir string) (string, error) {
	if dir == "" {
		return "", errors.New(ErrConfig, "the working directory is required")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", errors.Wrap(err, ErrConfig, "cannot resolve "+dir)
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", errors.New(ErrConfig, "the working directory must exist: "+abs)
	}
	return abs, nil
}

func (t *tool) description() string {
	if t.cfg.Description != "" {
		return t.cfg.Description
	}
	where := t.cfg.Dir
	if t.cfg.Start != nil {
		where = "your current work" // 14/12, Antonio: no folder told
	}
	d := "Run a " + shellName + " command line in " + where + " and return its output and exit status (stopped after " +
		t.cfg.Timeout.String() + " unless timeout says otherwise, at most " + t.cfg.MaxTimeout.String() + "; background for what runs longer). " +
		"Use it for builds, tests, git and other programs; read, write and edit files with the file tools instead of cat, sed or echo. "
	if t.noBox != nil {
		return d + "There is no sandbox here: the user approves every command."
	}
	d += "Commands run in a sandbox without asking: they can write only the working directory and temporary files, " +
		"protected files there (agents' rules, editor settings, .git hooks and config) are read-only, and secrets are hidden. "
	if t.cfg.Proxy == nil {
		d += "There is no network. "
	} else {
		d += "The network reaches only allowed domains, through a proxy (HTTP_PROXY is set); others are refused or asked about. "
	}
	return d + shellNotes + "Deleting trees, discarding changes, rewriting history and pushing need the user's approval. " +
		"Set unsandboxed only for what the sandbox stops: a command that failed because of it, or the system's installer for a program the user asked for."
}

func (t *tool) call(ctx context.Context, in input) (agent.ToolOutput, error) {
	command, err := t.accept(in)
	if err != nil {
		return agent.ToolOutput{}, err
	}
	timeout := t.cfg.Timeout
	if in.Timeout > 0 {
		timeout = min(time.Duration(in.Timeout)*time.Second, t.cfg.MaxTimeout)
	}
	outside := in.Unsandboxed || t.noBox != nil
	if err := t.approve(ctx, command, outside, in.Reason); err != nil {
		return agent.ToolOutput{}, err
	}
	if in.Background {
		j, err := t.start(command, outside)
		if err != nil {
			return agent.ToolOutput{}, err
		}
		return agent.ToolOutput{Content: "Started in the background as job " + j.id + ": read its output with bash_output, stop it with bash_kill."}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out := &capture{dir: t.cfg.Dir, max: t.cfg.MaxOutput}
	run := t.runSandboxed
	if outside {
		run = t.runHost
	}
	return t.result(ctx, out, run(ctx, command, out), timeout)
}

// accept is the command to run, if there is one and the shell is open.
func (t *tool) accept(in input) (string, error) {
	command := strings.TrimSpace(in.Command)
	if command == "" || strings.ContainsRune(command, 0) {
		return "", agent.ToolError(ErrInput, "The command is empty.")
	}
	if t.isClosed() {
		return "", agent.ToolError(ErrRun, "The shell is closed.")
	}
	return command, nil
}

// approve asks the user about a command outside the sandbox or a
// dangerous one; others need no one's yes.
func (t *tool) approve(ctx context.Context, command string, outside bool, explanation string) error {
	why := dangers(command)
	if !outside && len(why) == 0 {
		return nil
	}
	req := Request{Command: command, Dir: t.cfg.Dir, Reason: Destructive, Why: why, Explanation: explanation}
	if outside {
		req.Reason = Unsandboxed
	}
	return t.confirm(ctx, req)
}

func (t *tool) confirm(ctx context.Context, req Request) error {
	if t.cfg.Confirm == nil {
		return agent.ToolError(ErrRefused, refusal(req, "there is no one to ask here"))
	}
	ok, err := t.cfg.Confirm(ctx, req)
	if err != nil {
		return err
	}
	if !ok {
		return agent.ToolError(ErrRefused, refusal(req, "the user refused"))
	}
	return nil
}

func refusal(req Request, who string) string {
	if req.Reason == Unsandboxed {
		return "Not run: running outside the sandbox needs the user's approval, and " + who + "."
	}
	return "Not run: " + strings.Join(req.Why, "; ") + ". That needs the user's approval, and " + who + "."
}

// result reports the exit status and the output, with hints when the
// sandbox explains a failure.
func (t *tool) result(ctx context.Context, out *capture, err error, timeout time.Duration) (agent.ToolOutput, error) {
	status, err := exitStatus(err)
	if err != nil {
		return agent.ToolOutput{}, err
	}
	text := sandbox.PlainOutput(out.String())
	var b strings.Builder
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		b.WriteString("Stopped after ")
		b.WriteString(timeout.String())
		b.WriteString(" (timeout).\n")
	case status != 0:
		b.WriteString("Exit status ")
		b.WriteString(strconv.Itoa(status))
		b.WriteString(".\n")
	}
	b.WriteString(text)
	b.WriteString(hints(text, status != 0, out.denied.String()))
	if len(out.notes) > 0 {
		b.WriteString("\n[Sandbox: ")
		b.WriteString(strings.Join(out.notes, "; "))
		b.WriteString(".]")
	}
	if b.Len() == 0 {
		b.WriteString("(no output)")
	}
	return agent.ToolOutput{Content: b.String()}, nil
}

// hints explains failures the sandbox causes, so the model does not retry
// blindly.
func hints(out string, failed bool, refused string) string {
	var h []string
	if hint := sandboxHint(out); failed && hint != "" {
		h = append(h, hint)
	}
	if refused != "" {
		h = append(h, refused)
	}
	if len(h) == 0 {
		return ""
	}
	return "\n[Sandbox: " + strings.Join(h, "; ") + ".]"
}

// capture keeps the start and the end of an output larger than max, and
// what the network refused meanwhile.
type capture struct {
	mu      sync.Mutex
	max     int
	dir     string // the working directory
	head    []byte
	tail    []byte
	dropped int
	denied  egress.Refusals
	notes   []string // what the repository checks undid
}

func (c *capture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	if room := c.max/2 - len(c.head); room > 0 {
		k := min(room, len(p))
		c.head = append(c.head, p[:k]...)
		p = p[k:]
	}
	c.tail = append(c.tail, p...)
	if extra := len(c.tail) - c.max/2; extra > 0 {
		c.dropped += extra
		c.tail = append(c.tail[:0], c.tail[extra:]...)
	}
	return n, nil
}

// restOfWord is where the word ends that s begins in the middle of, 0 for
// one too long.
func restOfWord(s string) int {
	if i := strings.IndexAny(s[:min(len(s), 512)], " \t\r\n\"',;"); i > 0 {
		return i
	}
	return 0
}

// headWord is where the last partial word at the end of s begins,
// len(s) when s ends at a boundary or the trailing word is too long.
func headWord(s string) int {
	from := max(0, len(s)-512)
	if i := strings.LastIndexAny(s[from:], " \t\r\n\"',;"); i >= 0 {
		return from + i + 1
	}
	return len(s)
}

// printed is how much was written, kept or not.
func (c *capture) printed() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int64(len(c.head) + len(c.tail) + c.dropped)
}

// snapshot returns the formatted output and the total printed byte count under
// a single lock acquisition.
func (c *capture) snapshot() (string, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	printed := int64(len(c.head) + len(c.tail) + c.dropped)
	s, tail := string(c.head), string(c.tail)
	if c.dropped > 0 {
		// a word cut in two is half a key no one would know for one
		s = s[:headWord(s)]
		tail = tail[restOfWord(tail):]
		s += "\n[... " + strconv.Itoa(c.dropped) + " bytes of output left out ...]\n"
	}
	return shellOutput(strings.ToValidUTF8(s+tail, "�"), c.dir), printed
}

func (c *capture) String() string {
	s, _ := c.snapshot()
	return s
}
