// windows.go: the AppContainer backend
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	stderrors "errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"
)

// The Windows backend runs the program in an AppContainer, the
// isolation Edge, Chrome and the Store's apps use: a token of its own SID
// that reaches no file, registry key or object unless its ACL names that
// SID or ALL APPLICATION PACKAGES (the system's own files), and with no
// capability, no network at all, loopback included. Each start makes an
// AppContainer of its own: the granted paths get an entry for its SID
// alone, which goes with it when the program ends, so nothing granted to
// one run is seen by another. A Job Object bounds the processes and
// kills them all when the run ends. It differs from Linux's where
// Windows cannot do what namespaces do:
//   - nothing can be placed elsewhere: a mount's Target is its Source;
//   - a hidden path is denied, not emptied: the program gets "access
//     denied" there;
//   - the limits are memory, processes and CPU time, each process's and
//     the whole run's alike (no file-size or open-file cap);
//   - a file with more than one name (a hard link) in a mount is kept
//     from the run under all of them: its names share its permissions;
//   - a Unix socket a host's program keeps in a writable mount is reached,
//     whatever the network: nothing tells it from the program's own;
//   - what the program creates in a writable mount gets plain inherited
//     permissions back when the run ends, whatever it gave it;
//   - ProxiedNetwork is a loopback port of the container's own, which no
//     other sandbox reaches (windows_net.go);
//   - the NUL device cannot be opened in the sandbox: a program that
//     starts a child with its input or output on NUL (subprocess.DEVNULL,
//     os/exec with nil stdio) fails there;
//   - TEMP and TMP are the AppContainer's own folder (Windows sets them),
//     TMPDIR, HOME and USERPROFILE the run's private directory, sealed
//     from every other run: both go when the run ends;
//   - what Windows opens to every AppContainer stays readable: the
//     system's files, and a few keys of the user's registry
//     (HKCU\Environment, Explorer's settings), never the user's files.
//
// File permissions outlive the process that changes them: every change
// is written in a ledger first (windows_ledger.go), shared by every
// process running a sandbox, and what a process that died left is undone
// by the next sandbox started. The ledger is the user's: a folder that
// another Windows user's sandbox keeps at the same time is not covered,
// and permissions changed by the user during a run are put back as they
// were when it started.
type windowsSandbox struct{}

func newPlatform() (Sandbox, error) { return windowsSandbox{}, nil }

func (windowsSandbox) Start(ctx context.Context, spec Spec) (Process, error) {
	if err := validate(spec); err != nil {
		return nil, err
	}
	if spec.Home != "" {
		return nil, errors.New(ErrUnavailable, "the Windows sandbox cannot place a private home at "+spec.Home)
	}
	grants, protected, err := resolveWindowsGrants(spec)
	if err != nil {
		return nil, err
	}
	run := &windowsRun{protected: protected}
	p, err := run.start(ctx, spec, grants)
	if err != nil {
		_ = run.release()
		return nil, err
	}
	return p, nil
}

// windowsRun is what one start holds, released together: its
// AppContainer and what was granted to it (all written in the ledger),
// its private temporary directory, its job.
type windowsRun struct {
	name      string
	container *appContainer
	recorded  bool // the run is in the ledger: release undoes it there
	tmp       string
	protected []string          // Spec.Protected, by final names
	linked    []string          // files with more than one name, kept from the run
	existing  map[objectID]bool // what the writable mounts held before the run
	bridge    *loopBridge       // to the proxy, under ProxiedNetwork
	job       windows.Handle
	process   windows.Handle
	wait      time.Duration // for the ledger, to undo the run; 0 is ledgerWait
	once      sync.Once
	released  error
}

func (r *windowsRun) release() error {
	r.once.Do(func() {
		var errs []error
		if r.job != 0 {
			_ = windows.TerminateJobObject(r.job, 1)
			errs = append(errs, windows.CloseHandle(r.job))
		}
		if r.process != 0 {
			_ = windows.CloseHandle(r.process)
		}
		if r.bridge != nil {
			errs = append(errs, r.bridge.close())
		}
		if r.recorded {
			errs = append(errs, r.giveBack())
		}
		if r.container != nil {
			_ = windows.FreeSid(r.container.sid)
		}
		r.released = stderrors.Join(errs...)
	})
	return r.released
}

// giveBack undoes the run in the ledger, later when others keep it: this
// process alive, no other undoes it, and what the run changed would stay
// so until the program is closed (CI 23/12). The run itself is over, so
// that is no failure of its.
func (r *windowsRun) giveBack() error {
	err := r.undoInLedger()
	if !stderrors.Is(err, errLedgerBusy) {
		return err
	}
	go func() {
		for stderrors.Is(r.undoInLedger(), errLedgerBusy) { // each waits its turn
		}
	}()
	return nil
}

func (r *windowsRun) undoInLedger() error {
	return withLedger(cmp.Or(r.wait, ledgerWait), func(st *ledgerState, _ func() error) error { return r.undo(st) })
}

// undo undoes the run in the ledger; a run whose undoing fails stays
// there, to be undone again once this process is gone.
func (r *windowsRun) undo(st *ledgerState) error {
	run, ok := st.Runs[r.name]
	if !ok {
		return nil
	}
	// What the run made and cannot be given plain permissions back (it
	// shut the user out) is reported, not retried: nothing undone below
	// depends on it.
	cerr := resetCreated(run.Writable, r.existing)
	dir, err := ledgerDir()
	if err != nil {
		return err
	}
	if err = undoRun(st, r.name, run, runsDir(dir)); err == nil {
		delete(st.Runs, r.name)
	}
	return stderrors.Join(cerr, err)
}

func (r *windowsRun) start(ctx context.Context, spec Spec, grants []windowsGrant) (Process, error) {
	r.name = newRunName()
	err := withLedger(ledgerWait, func(st *ledgerState, save func() error) error {
		return r.prepare(st, save, grants)
	})
	if err != nil {
		return nil, err
	}
	if r.job, err = newJob(spec.Limits.withDefaults()); err != nil {
		return nil, err
	}
	if spec.Network == ProxiedNetwork {
		if r.bridge, err = newLoopBridge(r.listenInside, spec.Proxy); err != nil {
			return nil, err
		}
	}
	return r.launch(ctx, spec)
}

// prepare makes the run's AppContainer and temporary directory and grants
// them, each change written in the ledger before it is made.
func (r *windowsRun) prepare(st *ledgerState, save func() error, grants []windowsGrant) error {
	pid, born := self()
	dir, err := ledgerDir()
	if err != nil {
		return err
	}
	r.tmp = filepath.Join(runsDir(dir), r.name)
	run := &ledgerRun{PID: pid, Born: born, Tmp: r.tmp}
	st.Runs[r.name] = run
	if err := save(); err != nil {
		delete(st.Runs, r.name)
		return err
	}
	r.recorded = true
	if r.container, err = newAppContainer(r.name); err != nil {
		return err
	}
	run.SID = r.container.sid.String()
	if err := os.Mkdir(r.tmp, 0o700); err != nil {
		return errors.Wrap(err, ErrStart, "cannot create the sandbox's temporary directory: "+err.Error())
	}
	if err := r.note(run, save, grants); err != nil {
		return err
	}
	grants = append(grants, windowsGrant{Mount: Mount{Source: r.tmp, Writable: true}, real: r.tmp, dir: true})
	return r.apply(st, save, run, planOf(grants, r.linked))
}

// apply makes the plan's cuts, then its grants: each set written in the
// ledger first, then made.
func (r *windowsRun) apply(st *ledgerState, save func() error, run *ledgerRun, plan grantPlan) error {
	cuts, err := r.recordCuts(st, plan.cuts)
	if err == nil {
		err = save()
	}
	if err != nil {
		return err
	}
	for _, c := range cuts {
		if err := c.cut(); err != nil {
			return err
		}
	}
	return r.grantAll(run, save, plan.acls)
}

// grantAll writes the grants in the ledger, then makes them.
func (r *windowsRun) grantAll(run *ledgerRun, save func() error, acls []aclGrant) error {
	for _, a := range acls {
		if !a.none {
			run.Granted = append(run.Granted, a.path)
		}
	}
	if err := save(); err != nil {
		return err
	}
	for _, a := range acls {
		if err := a.apply(r.container.sid); err != nil {
			return err
		}
	}
	return nil
}

// recordCuts writes in the ledger the run's share of every path to keep
// from inheriting, and returns those it must cut itself: the others are
// cut for another run already, or inherit nothing already.
func (r *windowsRun) recordCuts(st *ledgerState, paths []string) ([]cutOff, error) {
	var mine []cutOff
	runs := map[string]bool{}
	for _, run := range st.Runs {
		runs[run.SID] = true
	}
	for _, p := range paths {
		key := pathKey(p)
		if c, ok := st.Cuts[key]; ok {
			c.Holders = append(c.Holders, r.name)
			continue
		}
		c, err := readCut(p, runs)
		if err != nil {
			return nil, err
		}
		if c.protected {
			continue
		}
		st.Cuts[key] = &ledgerCut{Path: p, ACL: c.acl, Holders: []string{r.name}}
		mine = append(mine, c)
	}
	return mine, nil
}

// note notes what the mounts hold before the run: their linked files,
// and what is in the writable ones, which the ledger records.
func (r *windowsRun) note(run *ledgerRun, save func() error, grants []windowsGrant) error {
	s, err := scanMounts(grants, r.protected)
	if err != nil {
		return err
	}
	r.linked, r.existing = s.linked, s.existing
	for _, g := range grants {
		if g.Writable {
			run.Writable = append(run.Writable, g.real)
		}
	}
	return save()
}

// Access rights a grant gives: specific rights only, as a generic right
// in an entry is not mapped on the object itself.
const (
	readAccess = windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE
	// passAccess stands in a folder and goes through it, never lists it.
	passAccess = windows.FILE_TRAVERSE | windows.FILE_READ_ATTRIBUTES | windows.READ_CONTROL | windows.SYNCHRONIZE
	// Not FILE_DELETE_CHILD (an entry is deleted through its own DELETE),
	// nor the rights to change permissions or owners.
	writeAccess = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | windows.DELETE
)

func accessOf(writable bool) windows.ACCESS_MASK {
	if writable {
		return readAccess | writeAccess
	}
	return readAccess
}

// windowsGrant is a mount as Windows sees it: the objects it names.
type windowsGrant struct {
	Mount
	real           string // final name
	dir            bool
	hide, readOnly []string // Hide and ReadOnly by their final names
	// closed: a mount of which some paths alone are shown (Show), their
	// grants after it: the folder itself can be stood in and passed
	// through, not listed nor written, and gives nothing to what it holds.
	closed bool
}

// resolveWindowsGrants resolves every mount, refuses one placed
// elsewhere than its own path and one that overlaps protected data.
func resolveWindowsGrants(spec Spec) ([]windowsGrant, []string, error) {
	protected, err := protectedPaths(spec)
	if err != nil {
		return nil, nil, err
	}
	grants, err := grantsOf(spec, protected)
	return grants, protected, err
}

// protectedPaths are spec's protected paths by their final names.
func protectedPaths(spec Spec) ([]string, error) {
	var protected []string
	for _, p := range spec.Protected {
		real, err := resolve(p)
		if err != nil {
			return nil, err
		}
		protected = append(protected, canonical(real))
	}
	return protected, nil
}

func grantsOf(spec Spec, protected []string) ([]windowsGrant, error) {
	dir, err := ledgerDir()
	if err != nil {
		return nil, err
	}
	ledger := canonical(dir)
	out := make([]windowsGrant, 0, len(spec.Mounts))
	for _, m := range spec.Mounts {
		if m.Show != nil {
			g, err := closedGrant(m)
			if err != nil {
				return nil, err
			}
			out = append(out, g)
		}
		for _, p := range parts(m) {
			g, err := resolveWindowsGrant(p, protected, ledger)
			if err != nil {
				return nil, err
			}
			out = append(out, g)
		}
	}
	return out, nil
}

// closedGrant is the folder of m, a mount with Show, by its final name.
func closedGrant(m Mount) (windowsGrant, error) {
	real, err := filepath.EvalSymlinks(m.Source)
	if err == nil {
		real, err = finalPath(real)
	}
	if info, serr := os.Stat(m.Source); err != nil || serr != nil || !info.IsDir() {
		return windowsGrant{}, errors.New(ErrGrant, "cannot open granted folder "+m.Source)
	}
	return windowsGrant{Mount: Mount{Source: m.Source}, real: real, dir: true, closed: true}, nil
}

// resolveWindowsGrant is m by the final names of its path and of its kept
// paths, checked.
func resolveWindowsGrant(m Mount, protected []string, ledger string) (windowsGrant, error) {
	real, err := filepath.EvalSymlinks(m.Source)
	if err == nil {
		real, err = finalPath(real)
	}
	if err != nil {
		return windowsGrant{}, errors.New(ErrGrant, "cannot open granted path "+m.Source)
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return windowsGrant{}, errors.New(ErrGrant, "granted paths are directories or regular files: "+m.Source)
	}
	if within(real, ledger) {
		return windowsGrant{}, errors.New(ErrGrant, "the sandbox's own ledger cannot be granted: "+m.Source)
	}
	if err := checkWindowsGrant(m, real, info.IsDir(), protected); err != nil {
		return windowsGrant{}, err
	}
	g := windowsGrant{Mount: m, real: real, dir: info.IsDir()}
	if err := g.canonKept(ledger); err != nil {
		return windowsGrant{}, err
	}
	return g, nil
}

// canonKept names g's hidden and read-only paths by their final names.
func (g *windowsGrant) canonKept(ledger string) error {
	var err error
	if g.hide, err = canonRels(g.real, g.Hide, ledger); err != nil {
		return err
	}
	g.readOnly, err = canonRels(g.real, g.ReadOnly, ledger)
	return err
}

// checkWindowsGrant: a grant appears at its own path, holds hidden and
// read-only paths only as a directory, and stays clear of protected data.
func checkWindowsGrant(m Mount, real string, dir bool, protected []string) error {
	if t := targetOf(m); !strings.EqualFold(filepath.Clean(filepath.FromSlash(t)), filepath.Clean(m.Source)) {
		return configError("on Windows a granted path appears only at its own path: " + m.Target)
	}
	if !dir && len(m.Hide)+len(m.ReadOnly) > 0 {
		return configError("hidden and read-only paths need a directory mount: " + m.Source)
	}
	for _, p := range protected {
		if within(real, p) || within(p, real) && !masked(m, real, p) {
			return errors.New(ErrGrant, "a granted directory overlaps protected data: "+m.Source)
		}
	}
	return nil
}

// launch starts the program suspended in the container, puts it in the
// job, then lets it run.
func (r *windowsRun) launch(ctx context.Context, spec Spec) (Process, error) {
	io, err := newStdio(spec)
	if err != nil {
		return nil, err
	}
	pi, err := r.create(spec, io)
	io.closeChildEnds()
	if err != nil {
		io.closeAll()
		return nil, err
	}
	r.process = pi.Process
	defer func() { _ = windows.CloseHandle(pi.Thread) }()
	if err := windows.AssignProcessToJobObject(r.job, pi.Process); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		io.closeAll()
		return nil, errors.Wrap(err, ErrStart, "cannot bound the program: "+err.Error())
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		io.closeAll()
		return nil, errors.Wrap(err, ErrStart, "cannot start the program: "+err.Error())
	}
	p := &windowsProcess{ctx: ctx, run: r, io: io, done: make(chan struct{}), watched: make(chan struct{})}
	go p.watch()
	return p, nil
}

// create makes the process: suspended, in the container, inheriting the
// three stdio handles and nothing else, no window.
func (r *windowsRun) create(spec Spec, io *stdio) (*windows.ProcessInformation, error) {
	cl, err := commandOf(spec, r.tmp, r.proxyAddr())
	if err != nil {
		return nil, err
	}
	handles := io.childHandles()
	caps := securityCapabilities{AppContainerSid: r.container.sid}
	attrs, err := attributes(&caps, handles)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = handles[0], handles[1], handles[2]
	pi := new(windows.ProcessInformation)
	flags := uint32(windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT)
	err = windows.CreateProcess(cl.app, cl.cmd, nil, nil, true, flags, &cl.env[0], cl.dir, &si.StartupInfo, pi)
	runtime.KeepAlive(&caps)
	runtime.KeepAlive(handles)
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot start the program in the sandbox: "+err.Error())
	}
	return pi, nil
}

// attributes place the process in its container and limit what it
// inherits to handles; caps and handles stay alive until the process is
// created.
func attributes(caps *securityCapabilities, handles []windows.Handle) (*windows.ProcThreadAttributeListContainer, error) {
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot prepare the program: "+err.Error())
	}
	// #nosec G103 -- the attribute's own structure, alive until CreateProcess returns
	if err := attrs.Update(procThreadAttributeSecurityCapabilities, unsafe.Pointer(caps), unsafe.Sizeof(*caps)); err != nil {
		attrs.Delete()
		return nil, errors.Wrap(err, ErrStart, "cannot place the program in its container: "+err.Error())
	}
	// #nosec G103 -- the handle array, alive until CreateProcess returns
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
		attrs.Delete()
		return nil, errors.Wrap(err, ErrStart, "cannot limit what the program inherits: "+err.Error())
	}
	return attrs, nil
}

// commandLine is what CreateProcess is given: the program, its command
// line, its environment and its working directory.
type commandLine struct {
	app, cmd, dir *uint16
	env           []uint16
}

func commandOf(spec Spec, tmp, proxy string) (commandLine, error) {
	var cl commandLine
	exe, err := program(spec)
	if err != nil {
		return cl, err
	}
	if cl.app, err = windows.UTF16PtrFromString(exe); err != nil {
		return cl, configError("the program's path holds a NUL")
	}
	if cl.cmd, err = windows.UTF16PtrFromString(windows.ComposeCommandLine(spec.Argv)); err != nil {
		return cl, configError("the program's arguments hold a NUL")
	}
	if cl.env, err = windowsEnvBlock(spec, tmp, proxy); err != nil {
		return cl, err
	}
	if cl.dir, err = windows.UTF16PtrFromString(cmpDir(spec.Dir, tmp)); err != nil {
		return cl, configError("the working directory holds a NUL")
	}
	return cl, nil
}

// cmpDir is the working directory: dir, or the private temporary one.
func cmpDir(dir, tmp string) string {
	if dir == "" {
		return tmp
	}
	return filepath.FromSlash(dir)
}

type windowsProcess struct {
	ctx     context.Context
	run     *windowsRun
	io      *stdio
	done    chan struct{} // the program has ended
	watched chan struct{} // watch is over: the job handle is no longer used there
}

// watch ends the whole job when the context ends first.
func (p *windowsProcess) watch() {
	defer close(p.watched)
	select {
	case <-p.ctx.Done():
		_ = windows.TerminateJobObject(p.run.job, 1)
	case <-p.done:
	}
}

// Wait waits for the program, then ends what it started and releases
// the sandbox: the program's exit error first, joined with any failure
// to release.
func (p *windowsProcess) Wait() error {
	_, werr := windows.WaitForSingleObject(p.run.process, windows.INFINITE)
	close(p.done)
	<-p.watched
	var code uint32
	err := windows.GetExitCodeProcess(p.run.process, &code)
	switch {
	case werr != nil:
		err = errors.Wrap(werr, ErrStart, "cannot wait for the program: "+werr.Error())
	case err == nil && code != 0:
		err = &exitError{code: code}
	}
	_ = windows.TerminateJobObject(p.run.job, 1) // its children
	ioErr := p.io.wait()
	if err != nil && p.ctx.Err() != nil {
		err = stderrors.Join(err, p.ctx.Err())
	}
	return stderrors.Join(err, ioErr, p.run.release())
}

// exitError is a program that ended with a code other than zero.
type exitError struct{ code uint32 }

func (e *exitError) Error() string { return "exit status " + strconv.FormatUint(uint64(e.code), 10) }

// ExitCode is the program's exit code.
func (e *exitError) ExitCode() int { return int(e.code) }

// newRunName is a fresh AppContainer name: one per start.
func newRunName() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "Ringil.Sandbox." + hex.EncodeToString(b[:])
}
