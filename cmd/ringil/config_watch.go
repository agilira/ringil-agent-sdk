// config_watch.go: following ringil.yaml, its instructions and the skills
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/channel"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/migrate"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// settings is the configuration in force, shared by serve's runs: the
// file, the instructions it names and the skills, read together by Argus
// as one revision.
//
// One goroutine, loop, owns everything that changes after the start: it
// reads the revision Argus holds, moves to a new Argus setup when the file
// names other instructions (Argus follows the documents named at its
// start), checks and applies. It looks at every wake from Argus and at
// every tick, so that what was refused for a reason that has since gone
// (a file made private, an instructions file written at last) is applied
// without waiting for another edit.
type settings struct {
	path    string // "" without a user config directory: no file
	current atomic.Pointer[config]
	// earlier: the file was edited into the earlier form; the loop moves
	// it (migrate.go) and reads it again.
	earlier atomic.Bool
	started *config // as read at the start: what serve set up once
	// noApprovals is the owners' chats' no_approvals for a file: the
	// flag's, when given; instructions the --instructions file, made
	// absolute.
	noApprovals  func(*config) bool
	instructions string
	skills       string // the skills directory
	every        time.Duration
	audit        *argus.AuditLogger
	// sources are where each key was read from, as last recorded.
	sources sync.Map
	// origin is the settings a pinned copy was made from: its audit and
	// sources are the ones keySource records in.
	origin *settings

	watching *watch // loop's, after the start
	running  bool   // the loop was started
	applied  string // digest of the revision in force (loop's)
	told     string // the last refusal told (loop's)
	wake     chan struct{}
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once

	// push are settle's asks for the loop to put what is on disk in
	// force, each answered with how it went.
	push chan chan error
}

// watch is one Argus setup: the file and the instructions files it named
// when it was made.
type watch struct {
	argus *argus.Settings
	bound *argus.Bound[config]
	paths []string
}

func (s *settings) get() *config {
	if s == nil {
		return &config{}
	}
	if f := s.current.Load(); f != nil {
		return f
	}
	return &config{}
}

// pinned holds the revision in force now, and only it: what a run of
// serve reads, so that all of it comes from one revision.
func (s *settings) pinned() *settings {
	if s == nil {
		return nil
	}
	origin := cmp.Or(s.origin, s)
	p := &settings{path: s.path, started: s.started, noApprovals: s.noApprovals, instructions: s.instructions, skills: s.skills,
		audit: s.audit, origin: origin}
	p.current.Store(s.get())
	return p
}

func (c *cli) configPath(ctx *orpheus.Context) (path string, explicit bool) {
	if p := ctx.GetGlobalFlagString("config"); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		return p, true
	}
	base, err := c.configDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(base, "ringil", "ringil.yaml"), false
}

// configName is the configuration file, for messages.
func (c *cli) configName() string {
	if c.settings != nil && c.settings.path != "" {
		return c.settings.path
	}
	return "ringil.yaml"
}

// conf is the configuration in force: empty before loadConfig.
func (c *cli) conf() *config { return c.settings.get() }

// loadConfig reads ringil.yaml with the instructions it names and the
// skills, then follows their edits: one that passes every check is
// applied to what starts next (a run, a chat), one that does not is told
// and the last good one stays. A missing default file is no configuration
// until it is written. Every revision is recorded in the audit file.
func (c *cli) loadConfig(ctx *orpheus.Context) error {
	if c.settings != nil {
		return nil
	}
	if err := c.useState(); err != nil { // first: an import waits for every ringil to let the state go
		return err
	}
	if err := c.loadSettings(ctx); err != nil {
		c.shutdown() // the state's lock, taken above, goes with the failure
		return err
	}
	return nil
}

// loadSettings is loadConfig's reading and watching of the file.
func (c *cli) loadSettings(ctx *orpheus.Context) error {
	path, explicit := c.configPath(ctx)
	if _, err := os.Lstat(path); path != "" && (err == nil || explicit) {
		if _, err := configfile.ReadPrivate(path); err != nil {
			return errors.Wrap(err, clierr.Usage, "cannot read the configuration in "+path)
		}
		c.runProvider = c.runProviderOf(ctx)
		if err := c.migrateConfig(path, c.runProvider); err != nil {
			return err
		}
	}
	c.sayGoneVariables(ctx)
	s, err := c.newSettings(ctx, path)
	if err != nil {
		return err
	}
	if err := s.start(c); err != nil {
		s.close()
		return err
	}
	c.settings = s
	c.addCloser(func() error { s.close(); return nil })
	return nil
}

func (c *cli) newSettings(ctx *orpheus.Context, path string) (*settings, error) {
	s := &settings{path: path, every: cmp.Or(c.configEvery, 2*time.Second), noApprovals: func(f *config) bool {
		if ctx.GlobalFlagChanged("no-approvals") {
			return ctx.GetGlobalFlagBool("no-approvals")
		}
		return f.NoApprovals
	}, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
		push: make(chan chan error)}
	if p := ctx.GetGlobalFlagString("instructions"); p != "" {
		if err := gatePath("--instructions", p); err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, errors.Wrap(err, clierr.Usage, "cannot find "+p)
		}
		s.instructions = abs
	}
	if dir, err := c.skillsDir(); err == nil {
		s.skills = dir
	}
	return s, nil
}

// start makes the first setup: the file is read once to learn the
// instructions it names and the audit file, then followed with them.
func (s *settings) start(c *cli) error {
	var paths []string
	for range 3 { // the file may change while it is being read
		w, f, err := s.open(c, paths)
		if err != nil {
			return errors.Wrap(err, clierr.Usage, cmp.Or(s.path, "the instructions")+": "+clierr.Said(err))
		}
		if s.audit == nil && !f.NoAudit && s.startAudit(c, f) {
			_ = w.argus.Close()
			paths = s.pathsOf(f)
			continue // read again, recorded this time
		}
		if slices.Equal(w.paths, s.pathsOf(f)) {
			s.watching, s.started, s.applied = w, f, f.digest
			s.running = true
			s.current.Store(f)
			c.traceConfig(configLoaded, nil, f, "", nil)
			go s.loop(c)
			return nil
		}
		_ = w.argus.Close()
		paths = s.pathsOf(f)
	}
	return errors.New(clierr.Usage, s.path+" kept changing while it was read")
}

// startAudit opens the audit file f names: by default SQLite with argus's
// hash chain, which proves no record was altered or removed (a .jsonl
// file is plain lines, without it); false when there is none to open.
func (s *settings) startAudit(c *cli, f *config) bool {
	file := f.AuditFile
	if file == "" {
		base, err := c.configDir()
		if err != nil {
			return false // nowhere to keep it
		}
		file = filepath.Join(base, "ringil", "audit.db")
	}
	err := os.MkdirAll(filepath.Dir(file), 0o700)
	var logger *argus.AuditLogger
	if err == nil {
		logger, err = argus.NewAuditLogger(argus.AuditConfig{Enabled: true, OutputFile: file, MinLevel: argus.AuditInfo,
			BufferSize: 100, FlushInterval: time.Second})
	}
	if err != nil {
		c.note("no audit of the configuration: cannot open " + file + ": " + err.Error())
		return false
	}
	s.audit = logger
	return true
}

// pathsOf are the instructions files f and --instructions name, sorted.
func (s *settings) pathsOf(f *config) []string {
	paths := []string{s.instructions, f.Instructions, f.Agent.Instructions}
	for _, p := range f.Profiles {
		paths = append(paths, p.Instructions)
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == "" })
	slices.Sort(paths)
	return slices.Compact(paths)
}

// errMoved: the file names other instructions than the setup follows.
var errMoved = stderrors.New("the instructions files changed")

// open makes a setup following the file, paths (each a required document,
// grouped by its own path) and the skills, and reads it.
func (s *settings) open(c *cli, paths []string) (*watch, *config, error) {
	b, err := s.setup(c, paths)
	if err != nil {
		return nil, nil, err
	}
	w := &watch{paths: paths}
	watched, err := b.Start()
	if err != nil {
		return nil, nil, err
	}
	w.argus = watched
	if w.bound, err = argus.Bind[config](watched, argus.Strict()); err != nil {
		_ = watched.Close()
		return nil, nil, err
	}
	f, err := s.read(w)
	if err != nil && !stderrors.Is(err, errMoved) {
		_ = watched.Close()
		return nil, nil, err
	}
	return w, f, nil
}

// setup is the Argus setup of open, not started.
func (s *settings) setup(c *cli, paths []string) (*argus.SetupBuilder, error) {
	return s.setupOf(c, paths, false)
}

// setupOf is setup; quiet, one read once (onDisk): no audit, no wake of
// the watcher, no word of an error (the caller has it).
func (s *settings) setupOf(c *cli, paths []string, quiet bool) (*argus.SetupBuilder, error) {
	for _, p := range paths {
		if strings.ContainsAny(p, "*?[") {
			return nil, errors.New(clierr.Usage, "an instructions file's path cannot hold * ? or [: "+p)
		}
	}
	b := argus.Setup("ringil").MaxStaleness(s.every).
		DocumentLimits(agent.MaxInstructions+1, 32<<20, 2000)
	if !quiet {
		b = b.OnReload(func(*argus.Settings, argus.Change) { s.signal() }).
			OnError(func(err error) { s.reloadFailed(c, err) })
	}
	if s.path != "" {
		b = b.FileIfPresent(s.path)
	}
	if s.skills != "" {
		b = b.Documents("skills", filepath.Join(s.skills, "**", "SKILL.md"))
	}
	if s.audit != nil && !quiet {
		b = b.AuditTo(s.audit)
	}
	for _, p := range paths {
		b = b.RequiredDocuments(p, p)
	}
	return b, nil
}

// read is the configuration of the revision w holds: the file with its
// paths made absolute, the instructions' text and the revision's digest,
// all of one revision. errMoved, with the configuration, when the file
// names other instructions than w follows.
func (s *settings) read(w *watch) (*config, error) {
	for range 3 {
		digest := w.argus.Digest()
		next, err := s.readOnce(w)
		if w.argus.Digest() == digest { // no swap in between
			if next != nil {
				next.digest = digest
			}
			return next, err
		}
	}
	return nil, errors.New(clierr.Usage, "the configuration kept changing while it was read")
}

func (s *settings) readOnce(w *watch) (*config, error) {
	next := w.bound.Value().from(filepath.Dir(s.path))
	if !slices.Equal(w.paths, s.pathsOf(next)) {
		return next, errMoved
	}
	next.texts = map[string]string{}
	for _, p := range w.paths {
		text, err := instructionsText(w.argus, p)
		if err != nil {
			return nil, err
		}
		next.texts[p] = text
	}
	return next, nil
}

// instructionsText is an instructions file as the revision holds it: a
// private regular file of UTF-8 text, within the bound.
func instructionsText(watched *argus.Settings, path string) (string, error) {
	docs := watched.Docs(path)
	if len(docs) != 1 {
		return "", errors.New(clierr.Usage, "cannot read the instructions in "+path)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || lockfile.CheckPrivate(info) != nil {
		return "", errors.New(clierr.Usage, path+": instructions must be a regular file of yours, not writable by others")
	}
	text := docs[0].String()
	if len(text) > agent.MaxInstructions || !utf8.ValidString(text) {
		return "", errors.New(clierr.Usage, path+": instructions are UTF-8 text of at most 64 KiB")
	}
	return strings.TrimSpace(text), nil
}

func (s *settings) root() *settings {
	if s != nil && s.origin != nil {
		return s.origin
	}
	return s
}

// reloadFailed: the watcher could not read the file. One of the earlier
// form is moved by the loop (migrate.go); else it is said, and the last
// good one stays.
func (s *settings) reloadFailed(c *cli, err error) {
	if s.path != "" && migrate.Earlier(s.path) {
		s.root().earlier.Store(true)
		s.signal()
		return
	}
	c.note(cmp.Or(s.path, "the configuration") + " not applied, the last good one stays: " + err.Error())
}

// signal wakes the loop: Argus published a revision.
func (s *settings) signal() {
	s = s.root()
	if s == nil || s.wake == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *settings) loop(c *cli) {
	defer close(s.done)
	tick := time.NewTicker(s.every)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case done := <-s.push:
			done <- s.take(c, false)
		case <-s.wake:
			s.step(c)
		case <-tick.C:
			s.step(c)
		}
	}
}

// settleWait is how long an edit from the app waits to be in force.
const settleWait = 3 * time.Second

// settle puts what is on disk in force before the caller answers, so
// that an edit from the app is in force when it answers and what the app
// reads next has it (found 28/11: the app read the revision before, and
// showed an agent it had just removed). The loop reads the file and
// applies it as any revision: the watcher would see the write only within
// its staleness budget (2s). The error is why the revision on disk is not
// in force; nil also when the loop is busy past d (the watcher applies it
// next) or runs not (the next command reads the file).
func (s *settings) settle(d time.Duration) error {
	s = s.root()
	if s == nil || !s.running {
		return nil
	}
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	done := make(chan error, 1)
	select {
	case s.push <- done:
	case <-timeout.C:
		return nil
	case <-s.stop:
		return nil
	}
	select {
	case err := <-done:
		return err
	case <-timeout.C:
		return nil
	case <-s.stop:
		return nil
	}
}

// onDisk is the configuration the file holds now, read by a setup of its
// own (the watcher's follows the file a few seconds late), with the
// checks a revision passes before it is applied.
func (s *settings) onDisk(c *cli) (*config, error) {
	var paths []string
	for range 3 {
		b, err := s.setupOf(c, paths, true)
		if err != nil {
			return nil, err
		}
		watched, err := b.Start()
		if err != nil {
			return nil, err
		}
		w := &watch{argus: watched, paths: paths}
		f, err := func() (*config, error) {
			defer func() { _ = watched.Close() }()
			if w.bound, err = argus.Bind[config](watched, argus.Strict()); err != nil {
				return nil, err
			}
			return s.read(w)
		}()
		if stderrors.Is(err, errMoved) {
			paths = s.pathsOf(f)
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := f.Validate(); err != nil {
			return nil, err
		}
		return f, s.acceptable()
	}
	return nil, errors.New(clierr.Usage, s.path+" kept changing while it was read")
}

// take puts in force the revision on disk, read now, for step and
// settle. The watcher is set up again when it names other instructions
// files (one removed would fail its every reload) or, with reopen, when
// its read failed: argus does not retry a reload that failed.
func (s *settings) take(c *cli, reopen bool) error {
	if s.path != "" {
		// A file edited by hand into the earlier form is moved, as at
		// the start; the watcher then sees the moved one.
		if err := c.migrateConfig(s.path, c.runProvider); err != nil {
			s.refuse(c, err)
			return err
		}
	}
	f, err := s.onDisk(c)
	if err == nil && (reopen || !slices.Equal(s.watching.paths, s.pathsOf(f))) {
		err = s.move(c, f)
	}
	if err == nil && f.digest != s.applied {
		err = c.applyConfig(s, f)
	}
	if err != nil {
		s.refuse(c, err)
		return err
	}
	s.applied, s.told = f.digest, ""
	return nil
}

// step brings the configuration in force to the revision on disk, or
// tells, once, why it cannot. The watcher says when the file may have
// changed; what is applied is the file as it is now (take): the watcher
// can show a revision already passed (one settle put in force before it
// saw the write) or one caught half-written, and is not gone back to.
func (s *settings) step(c *cli) {
	if s.writing() {
		return // the next tick reads it, written
	}
	if s.earlier.Swap(false) {
		_ = s.take(c, true) // moved and read again; refused, it is told
		return
	}
	next, err := s.read(s.watching)
	if err == nil && next.digest == s.applied {
		s.told = "" // the file is the one in force: a refusal again is told again
		return
	}
	_ = s.take(c, err != nil) // refused, it is told
}

// writing says whether the file was changed less than half a tick ago:
// it may be half-written (a save empties it, then writes it: an empty
// file is a configuration, of defaults alone), so the watcher waits for
// it to be still. An edit from the app is put in force at once (settle,
// after its write).
func (s *settings) writing() bool {
	if s.path == "" {
		return false
	}
	info, err := os.Stat(s.path)
	if err != nil {
		return false
	}
	age := time.Since(info.ModTime())
	return age >= 0 && age < s.every/2 // a time ahead (a clock moved) waits not
}

// move replaces the setup with one following the instructions f names;
// on failure the old one stays, and the next step tries again.
func (s *settings) move(c *cli, f *config) error {
	w, got, err := s.open(c, s.pathsOf(f))
	if err != nil {
		return err
	}
	if !slices.Equal(w.paths, s.pathsOf(got)) {
		_ = w.argus.Close()
		return errors.New(clierr.Usage, "the configuration changed while it was read")
	}
	_ = s.watching.argus.Close()
	s.watching = w
	return nil
}

// refuse tells why the revision on disk is not in force, once for each
// reason, in the terminal or log and in the audit file.
func (s *settings) refuse(c *cli, err error) {
	why := err.Error()
	if why == s.told {
		return
	}
	s.told = why
	c.note(cmp.Or(s.path, "the configuration") + " not applied, the last good one stays: " + why)
	c.traceConfig(configRefused, s.get(), nil, "", err)
	if s.audit != nil {
		s.audit.Log(argus.AuditWarn, "ringil_refused", "ringil.config", s.path, nil, nil,
			map[string]interface{}{"in_force": s.applied, "reason": why})
	}
}

// keySource records in the audit, once per change, where a key was read
// from: the store, or the environment (a name the store does not have).
// The name only, never the value: a key that starts coming from elsewhere
// is in the hash chain.
func (s *settings) keySource(name, source string) {
	if s != nil && s.origin != nil {
		s = s.origin
	}
	if s == nil || s.audit == nil {
		return
	}
	if before, loaded := s.sources.Swap(name, source); loaded && before == source {
		return
	}
	s.audit.Log(argus.AuditInfo, "ringil_key_source", "ringil.secrets", s.path, nil, nil,
		map[string]interface{}{"name": name, "source": source})
}

func (s *settings) close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		close(s.stop)
		if s.running { // the loop runs
			<-s.done
		}
		if s.watching != nil {
			_ = s.watching.argus.Close()
		}
		if s.audit != nil {
			_ = s.audit.Close()
		}
	})
}

// documentHashes are the SHA-256 of the revision's instructions files, by
// path: the audit has what each revision in force held, also one the
// watcher never published (put in force by settle).
func documentHashes(f *config) map[string]string {
	out := make(map[string]string, len(f.texts))
	for path, text := range f.texts {
		sum := sha256.Sum256([]byte(text))
		out[path] = hex.EncodeToString(sum[:])
	}
	return out
}

// applyConfig puts a revision in force, if the file is still a private
// file of the user's and the chats' people take it.
func (c *cli) applyConfig(s *settings, next *config) error {
	if err := s.acceptable(); err != nil {
		return err
	}
	last := s.get()
	if err := c.setPeople(s, next); err != nil {
		return err
	}
	s.current.Store(next)
	c.serveProfiles(next)
	why := restartFor(c.added.startedWith(s.started), next)
	if why != "" {
		c.note(s.path + ": " + why + ": changed, in force from the next start of serve")
	}
	c.restartNote(why)
	c.traceConfig(configApplied, last, next, why, nil)
	c.note(cmp.Or(s.path, "the configuration") + " applied (config " + next.shortDigest() + ")")
	if s.audit != nil {
		s.audit.Log(argus.AuditInfo, "ringil_applied", "ringil.config", s.path, nil, nil,
			map[string]interface{}{"digest": next.digest, "documents": documentHashes(next)})
	}
	return nil
}

// acceptable checks what a revision needs beyond the file's own rules.
func (s *settings) acceptable() error {
	if _, err := os.Lstat(s.path); s.path != "" && err == nil {
		if _, err := configfile.ReadPrivate(s.path); err != nil {
			return err
		}
	}
	return nil
}

// setPeople gives each chat app's bridge its people from next.
func (c *cli) setPeople(s *settings, next *config) error {
	no := s.noApprovals(next)
	var all []peopleFor
	if b := c.telegramBridge(); b != nil {
		all = append(all, peopleFor{b, next.Serve.people(no)})
	}
	if b := c.slackOf(); b != nil {
		all = append(all, peopleFor{b, next.Serve.slackPeople(no)})
	}
	return takePeople(all)
}

// peopleTaker is a bridge, as setPeople changes it.
type peopleTaker interface {
	CheckPeople(channel.People) error
	SetPeople(channel.People) error
}

type peopleFor struct {
	bridge peopleTaker
	people channel.People
}

// takePeople gives each bridge its people once every one takes them: a
// refusal leaves the people in force as they were, on every bridge.
func takePeople(all []peopleFor) error {
	for _, p := range all {
		if err := p.bridge.CheckPeople(p.people); err != nil {
			return err
		}
	}
	for _, p := range all {
		if err := p.bridge.SetPeople(p.people); err != nil {
			return err
		}
	}
	return nil
}

// slackOf is Slack's bridge, when it runs.
func (c *cli) slackOf() *channel.Bridge {
	if c.slackBridge == nil {
		return nil
	}
	return c.slackBridge.Load()
}

// telegramBridge is the delivery bridge when it is Telegram's.
func (c *cli) telegramBridge() *channel.Bridge {
	if c.bridge == nil {
		return nil
	}
	b := c.bridge.Load()
	if b == nil || (c.slackBridge != nil && c.slackBridge.Load() == b) {
		return nil
	}
	return b
}
