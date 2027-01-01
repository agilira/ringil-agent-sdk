// tools.go: the tools that let the model use installed skills
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package skills

import (
	"bytes"
	"context"
	stderrors "errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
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

// Options configure the skill tools.
type Options struct {
	// Sandbox runs skill scripts; nil is this system's (sandbox.Posix), and
	// run_skill_script is left out only where there is none, or with
	// NoScripts.
	Sandbox   sandbox.Sandbox
	NoScripts bool
	// Mounts are extra directories scripts see, such as the user's
	// workspace (read-only unless marked writable). The skill itself is
	// always at /skill, read-only.
	Mounts []sandbox.Mount
	// Output, when set, is the host directory that receives the files a
	// script creates. Scripts run in an empty working directory (/work,
	// also $OUTPUT_DIR); afterwards its files are copied into a new folder
	// of their own under Output (skill-date-time), never mixed into
	// existing files; hidden names are left behind. Output is created
	// when first needed. Without Output the
	// working directory is discarded. Empty, "outputs" in the program's
	// data (dirs.Program().Data); NoOutput discards them.
	Output   string
	NoOutput bool
	// MaxFiles and MaxBytes bound one hand-over; defaults 1000 files and
	// 1 GiB.
	MaxFiles int
	MaxBytes int64
	// OutputQuota bounds what Output may hold in total across runs; once
	// full, new files are refused until it is emptied. Default 5 GiB,
	// negative no bound.
	OutputQuota int64
	// MountsFunc, when set, is called before every script for mounts
	// that must reflect the moment, such as a start directory whose
	// hidden paths can change during a session.
	MountsFunc func() []sandbox.Mount
	// Runtimes maps an interpreter name to the absolute path to run it
	// with, for interpreters installed outside /usr (node under ~/.nvm);
	// their directories must be in Mounts.
	Runtimes map[string]string
	// Python, when set, is the host's own Python, never the system's: the
	// path of its program (in bin/, or beside its files on Windows), the
	// folder it is in seen read-only by every script, and first in PATH. need
	// says the script is Python's or names it: worth waiting for, or
	// installing; without it, "" when it is not there yet.
	Python func(ctx context.Context, need bool) (string, error)
	// Env is added to every script's environment, such as PYTHONPATH
	// pointing at libraries mounted through Mounts.
	Env map[string]string
	// Proxy is the egress proxy scripts reach the network through: the
	// domains it allows, or asks the user about. Nil, no network.
	Proxy *egress.Proxy
	// Limits for scripts; zero values take the sandbox defaults.
	Limits sandbox.Limits
	// Protected host paths no mount may expose (see sandbox.Spec); nil is
	// the program's own places (dirs.Program().Own()).
	Protected []string
	// Timeout per script; default 2 minutes.
	Timeout time.Duration
	// MaxFile is how much of a file read_skill_file returns; default
	// 256 KiB, so one large reference cannot fill the model's context.
	MaxFile int
	// MaxOutput is how much of a script's output the model sees; default
	// 64 KiB. The rest is read and dropped.
	MaxOutput int
}

type loadIn struct {
	Name string `json:"name" desc:"Name of the skill, as listed in <skills>"`
}

type readIn struct {
	Skill string `json:"skill" desc:"Name of the skill"`
	File  string `json:"file" desc:"Path of the file inside the skill, as listed by load_skill"`
}

type runIn struct {
	Skill  string   `json:"skill" desc:"Name of the skill"`
	Script string   `json:"script" desc:"Path of the script inside the skill, such as scripts/stats.py"`
	Args   []string `json:"args,omitempty" desc:"Arguments passed to the script"`
	Stdin  string   `json:"stdin,omitempty" desc:"Text given to the script on standard input"`
}

// Tools returns load_skill and read_skill_file over c, and
// run_skill_script when opts.Sandbox is set.
func Tools(c *Catalog, opts Options) []agent.Tool {
	opts = opts.withDefaults()
	tools := []agent.Tool{
		agent.NewTool("load_skill", "Load the instructions of an installed skill. Call it when the task matches the skill's description, before acting.",
			func(_ context.Context, in loadIn) (string, error) { return c.loadForModel(in.Name) }, agent.ReadOnly()),
		agent.NewTool("read_skill_file", "Read a reference file of an installed skill.",
			func(_ context.Context, in readIn) (string, error) {
				data, err := c.ReadFile(in.Skill, in.File)
				if err != nil {
					return "", err
				}
				out := &capped{max: opts.maxFile()}
				if _, err := out.Write(data); err != nil {
					return "", err
				}
				return out.String(), nil
			}, agent.ReadOnly()),
	}
	if opts.Sandbox != nil {
		r := &runner{cat: c, opts: opts}
		tools = append(tools, agent.NewTool("run_skill_script",
			"Run a script of an installed skill in an isolated sandbox: Python, shell, JavaScript, Ruby, Perl, or any script with a #! line. The skill's files are at /skill, the working directory; output is returned. "+opts.network(),
			r.run, agent.SelfConfirms())) // in the sandbox, always
	}
	return tools
}

// network says what scripts reach.
func (o Options) network() string {
	if o.Proxy == nil {
		return "There is no network."
	}
	return "The network reaches the domains the user allows, asked about when a script first needs one, through a proxy (HTTP_PROXY is set)."
}

// defaultQuota bounds Output across runs when the host sets nothing.
const defaultQuota = 5 << 30

// withDefaults fills what the host left empty: this system's sandbox,
// the program's outputs folder and own places, a quota.
func (o Options) withDefaults() Options {
	o.Sandbox = o.sandbox()
	if d, err := dirs.Program(); err == nil {
		o = o.withPlaces(d)
	}
	if o.NoOutput {
		o.Output = ""
	}
	switch {
	case o.OutputQuota == 0:
		o.OutputQuota = defaultQuota
	case o.OutputQuota < 0:
		o.OutputQuota = 0
	}
	return o
}

// sandbox is the host's, else this system's; none with NoScripts.
func (o Options) sandbox() sandbox.Sandbox {
	if o.NoScripts {
		return nil
	}
	if o.Sandbox != nil {
		return o.Sandbox
	}
	sb, err := sandbox.Posix()
	if err != nil {
		return nil
	}
	return sb
}

// withPlaces fills the outputs folder and the protected places from d.
func (o Options) withPlaces(d dirs.Dirs) Options {
	if o.Output == "" && !o.NoOutput {
		o.Output = filepath.Join(d.Data, "outputs")
	}
	if o.Protected == nil {
		o.Protected = d.Own()
	}
	return o
}

func (c *Catalog) loadForModel(name string) (string, error) {
	body, err := c.Load(name)
	if err != nil {
		return "", err
	}
	files, err := c.Files(name)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(body)
	if len(files) > 1 {
		b.WriteString("\n\n[Files of skill ")
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(strings.Join(files, ", "))
		b.WriteByte(']')
	}
	return b.String(), nil
}

type runner struct {
	cat  *Catalog
	opts Options
}

// interpreters run scripts by extension. Startup files are skipped and
// bytecode is not written; the environment is the sandbox's own, so no
// variable of the host's reaches the interpreter.
var interpreters = map[string][]string{
	".py":  {"python3", "-B", "-s"},
	".sh":  {"bash", "--noprofile", "--norc"},
	".js":  {"node"},
	".mjs": {"node"},
	".cjs": {"node"},
	".rb":  {"ruby"},
	".pl":  {"perl"},
}

// anyPython are the names a #! line gives Python 3.
var anyPython = regexp.MustCompile(`^python(3(\.\d+)?)?$`)

// interpreter picks how to run a script: by its extension, otherwise by
// its #! line, resolved by name inside the sandbox ("#!/usr/bin/env
// python3" and "#!/usr/local/bin/python3" both run python3).
func interpreter(script string, data []byte) ([]string, bool) {
	if argv, ok := interpreters[path.Ext(script)]; ok {
		return argv, true
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if !strings.HasPrefix(line, "#!") || len(fields) == 0 {
		return nil, false
	}
	name, args := path.Base(fields[0]), fields[1:]
	if name == "env" {
		args = dropEnvFlags(args)
		if len(args) == 0 {
			return nil, false
		}
		name, args = path.Base(args[0]), args[1:]
	}
	if anyPython.MatchString(name) {
		name = "python3"
	}
	for _, argv := range interpreters {
		if argv[0] == name {
			return argv, true // the safe flags of a known interpreter
		}
	}
	return append([]string{name}, args...), true
}

// dropEnvFlags skips env's own options ("#!/usr/bin/env -S python3 -u").
func dropEnvFlags(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	return args
}

func (r *runner) run(ctx context.Context, in runIn) (string, error) {
	argv, at, pythons, err := r.command(in)
	if err != nil {
		return "", err
	}
	python, err := r.python(ctx, argv, pythons)
	if err != nil {
		return "", err
	}
	copyDir, err := r.cat.verifiedCopy(in.Skill)
	if err != nil {
		return "", err
	}
	defer removeQuietly(copyDir)
	var pyDir string
	if r.opts.Python != nil {
		var cleanupPy func()
		pyDir, cleanupPy, err = adaptPython()
		if err != nil {
			return "", err
		}
		defer cleanupPy()
		if pyDir != "" {
			python.mounts = append(python.mounts, sandbox.Mount{Source: pyDir})
		}
	}
	work, err := os.MkdirTemp("", "ringil-work-")
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot prepare the working directory")
	}
	defer removeQuietly(work)
	// The skill and the working directory appear at their own paths: every
	// sandbox can do that (macOS's cannot place a directory elsewhere).
	argv[at] = filepath.Join(copyDir, argv[at])
	ctx, cancel := context.WithTimeout(ctx, r.timeout())
	defer cancel()
	out := &capped{max: r.maxOutput()}
	spec := sandbox.Spec{
		Argv:      argv,
		Dir:       filepath.ToSlash(work),
		Env:       r.env(copyDir, work, pyDir),
		Path:      python.path,
		Mounts:    appendUniqueMounts(r.mounts(copyDir, work), python.mounts),
		Limits:    r.opts.Limits,
		Protected: r.opts.Protected,
		Stdin:     strings.NewReader(in.Stdin),
		Stdout:    out,
		Stderr:    out,
	}
	text, runErr := r.wait(ctx, spec, out)
	return r.deliver(work, in.Skill, text, runErr)
}

// appendUniqueMounts is base and those of extra at no path base has: the
// sandbox refuses two mounts at one.
func appendUniqueMounts(base, extra []sandbox.Mount) []sandbox.Mount {
	out := append([]sandbox.Mount(nil), base...)
	for _, em := range extra {
		dup := false
		for _, bm := range out {
			bt, et := bm.Target, em.Target
			if bt == "" {
				bt = filepath.ToSlash(bm.Source)
			}
			if et == "" {
				et = filepath.ToSlash(em.Source)
			}
			if bt == et {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, em)
		}
	}
	return out
}

func (r *runner) mounts(copyDir, work string) []sandbox.Mount {
	m := append([]sandbox.Mount{{Source: copyDir}, {Source: work, Writable: true}}, r.opts.Mounts...)
	if r.opts.MountsFunc != nil {
		m = append(m, r.opts.MountsFunc()...)
	}
	return m
}

// command is the interpreter, the script (relative to the skill, at
// index at) and its arguments; pythons says it is Python's, or names it.
func (r *runner) command(in runIn) (argv []string, at int, pythons bool, err error) {
	in.Script = r.cat.resolve(in.Skill, in.Script) // "stats.py" for scripts/stats.py
	data, err := r.cat.ReadFile(in.Skill, in.Script)
	if err != nil {
		return nil, 0, false, err
	}
	interp, ok := interpreter(in.Script, data)
	if !ok || in.Script == skillFile {
		return nil, 0, false, agent.ToolError(ErrScript, "This file is not a script: it has no known extension and no #! line.")
	}
	argv = append([]string{}, interp...)
	pythons = argv[0] == "python3" || bytes.Contains(data, []byte("python"))
	if rt, ok := r.opts.Runtimes[argv[0]]; ok && (argv[0] != "python3" || r.opts.Python == nil) {
		argv[0] = rt
	}
	return append(append(argv, filepath.FromSlash(in.Script)), in.Args...), len(argv), pythons, nil
}

func (r *runner) env(skillDir, work, pyDir string) map[string]string {
	env := map[string]string{
		"SKILL_DIR":               skillDir,
		"OUTPUT_DIR":              work,
		"PYTHONDONTWRITEBYTECODE": "1",
		"PYTHONNOUSERSITE":        "1",
		"PYTHONUTF8":              "1", // a script's text, whatever the system's language
	}
	for k, v := range r.opts.Env {
		env[k] = v
	}
	if pyDir != "" {
		adaptedEnv(env, pyDir)
	}
	return env
}

// deliver copies what the script created under Output, whether it
// succeeded or not, and tells the model where the files are.
func (r *runner) deliver(work, skill, text string, runErr error) (string, error) {
	if r.opts.Output == "" {
		return text, runErr
	}
	d, err := deliverFiles(work, r.opts.Output, skill, limits{files: r.opts.maxFiles(), bytes: r.opts.maxBytes(), quota: r.opts.OutputQuota})
	note := d.summary()
	var failed *errors.Error
	switch {
	case runErr != nil && stderrors.As(runErr, &failed) && note != "":
		return text, failed.WithUserMessage(failed.UserMsg + note)
	case err != nil && runErr == nil:
		return text, errors.Wrap(err, ErrIO, "cannot save the script's files").WithUserMessage(text + "\nThe files could not be saved.")
	}
	return text + note, runErr
}

func (o Options) maxFiles() int {
	if o.MaxFiles > 0 {
		return o.MaxFiles
	}
	return defaultMaxFiles
}

func (o Options) maxBytes() int64 {
	if o.MaxBytes > 0 {
		return o.MaxBytes
	}
	return defaultMaxBytes
}

func (r *runner) timeout() time.Duration {
	if r.opts.Timeout > 0 {
		return r.opts.Timeout
	}
	return 2 * time.Minute
}

func (o Options) maxFile() int {
	if o.MaxFile > 0 {
		return o.MaxFile
	}
	return 256 << 10
}

func (r *runner) maxOutput() int {
	if r.opts.MaxOutput > 0 {
		return r.opts.MaxOutput
	}
	return 64 << 10
}

// verifiedCopy writes every file of a skill, each checked against its
// hash, into a new private directory: the script runs on exactly what the
// user approved, whatever happens to the installed copy meanwhile.
func (c *Catalog) verifiedCopy(name string) (string, error) {
	files, err := c.Files(name)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "ringil-skill-")
	if err != nil {
		return "", errors.Wrap(err, ErrIO, "cannot prepare the skill copy")
	}
	for _, f := range files {
		if err := c.copyFile(name, f, dir); err != nil {
			removeQuietly(dir)
			return "", err
		}
	}
	return dir, nil
}

func (c *Catalog) copyFile(name, file, dir string) error {
	data, err := c.ReadFile(name, file)
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return errors.Wrap(err, ErrIO, "cannot prepare the skill copy")
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return errors.Wrap(err, ErrIO, "cannot prepare the skill copy")
	}
	return nil
}

func removeQuietly(dir string) {
	unlockTree(dir)
	if err := os.RemoveAll(dir); err != nil {
		return // a temporary copy; the OS cleans its temp directory
	}
}

// capped keeps the first max bytes written and counts the rest.
type capped struct {
	mu      sync.Mutex
	buf     []byte
	max     int
	dropped int
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	room := c.max - len(c.buf)
	if room > len(p) {
		room = len(p)
	}
	if room > 0 {
		c.buf = append(c.buf, p[:room]...)
	}
	c.dropped += len(p) - max(room, 0)
	return len(p), nil
}

func (c *capped) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := string(c.buf)
	if c.dropped > 0 {
		s += "\n[" + strconv.Itoa(c.dropped) + " more bytes of output not shown]"
	}
	return s
}

func (r *runner) wait(ctx context.Context, spec sandbox.Spec, out *capped) (string, error) {
	var refused egress.Refusals
	if r.opts.Proxy != nil {
		sock, stop, err := r.opts.Proxy.Listen(ctx, refused.Hear)
		if err != nil {
			return "", err
		}
		defer stop()
		spec.Network, spec.Proxy = sandbox.ProxiedNetwork, sock
	}
	proc, err := r.opts.Sandbox.Start(ctx, spec)
	if err != nil {
		return "", errors.Wrap(err, ErrScript, "cannot start the sandbox").WithUserMessage("The sandbox could not start the script: " + err.Error())
	}
	werr := proc.Wait()
	text := sandbox.PlainOutput(out.String())
	if why := refused.String(); why != "" {
		text += "\n[Sandbox: " + why + ".]"
	}
	switch {
	case ctx.Err() != nil:
		return text, errors.Wrap(ctx.Err(), ErrScript, "script stopped").WithUserMessage("The script was stopped after " + r.timeout().String() + ". Output so far:\n" + text)
	case werr != nil:
		return text, errors.Wrap(werr, ErrScript, "script failed").WithUserMessage("The script failed (" + werr.Error() + "). Output:\n" + text)
	}
	return text, nil
}
