// windows_ledger.go: what the Windows sandbox has changed, on disk
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"encoding/json"
	stderrors "errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
)

// The Windows sandbox works by changing file permissions, which outlive
// the process that changed them. The ledger is the record of every such
// change on this machine for this user, kept outside any sandbox's reach
// and shared by every process that runs a sandbox, under one lock:
//   - a path kept from a grant (inheritance cut) is shared by every run
//     that keeps it, and put back only when the last of them ends, so one
//     run ending never opens what another still keeps;
//   - every change is written down before it is made, so the changes of a
//     process that died (killed, crashed, power lost) are undone by the
//     next sandbox started: its grants revoked, its cuts put back, its
//     AppContainer and temporary directory removed.
//
// The ledger also serializes every permission change, so that two runs
// never read and rewrite one ACL at the same time.

// ledgerState is the ledger's content.
type ledgerState struct {
	Runs map[string]*ledgerRun `json:"runs"` // by AppContainer name
	Cuts map[string]*ledgerCut `json:"cuts"` // by pathKey of the path
}

// ledgerRun is one start: who made it, and what it changed.
type ledgerRun struct {
	PID      uint32   `json:"pid"`
	Born     int64    `json:"born"` // the process's creation time, so a reused PID is not taken for it
	SID      string   `json:"sid"`
	Tmp      string   `json:"tmp"`
	Granted  []string `json:"granted"`
	Writable []string `json:"writable"` // the writable mounts, cleaned of what the run left there
}

// ledgerCut is a path made to inherit nothing, its ACL as it was, and the
// runs that keep it so.
type ledgerCut struct {
	Path    string   `json:"path"`
	ACL     []byte   `json:"acl"`
	Holders []string `json:"holders"`
}

// inProcess orders the goroutines of this process; the lock file orders
// the processes.
var inProcess sync.Mutex

// ledgerDir is where the ledger and the runs' private directories live:
// the user's own local data folder, as Windows knows it (not as the
// environment says, so that every process of the user shares one).
func ledgerDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || !filepath.IsAbs(base) {
		return "", errors.New(ErrUnavailable, "the Windows sandbox cannot find the user's local data folder")
	}
	return filepath.Join(base, "ringil-sandbox"), nil
}

// runsDir holds each run's private directory.
func runsDir(dir string) string { return filepath.Join(dir, "runs") }

// withLedger runs fn on the ledger, alone on this machine, after undoing
// what dead runs left. fn writes the ledger down with save before each
// change it makes; the ledger is saved again when fn returns. Others
// keeping it longer than wait is errLedgerBusy: nothing was done.
func withLedger(wait time.Duration, fn func(st *ledgerState, save func() error) error) error {
	inProcess.Lock()
	defer inProcess.Unlock()
	dir, err := ledgerDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(runsDir(dir), 0o700); err != nil {
		return errors.Wrap(err, ErrStart, "cannot create the sandbox's ledger: "+err.Error())
	}
	unlock, err := lockLedger(filepath.Join(dir, "lock"), wait)
	if err != nil {
		return err
	}
	defer unlock()
	if err := sealLedgerDir(dir); err != nil {
		return err
	}
	file := filepath.Join(dir, "ledger.json")
	st, err := readLedger(file)
	if err != nil {
		return err
	}
	save := func() error { return writeLedger(file, st) }
	recoverDead(st, runsDir(dir))
	sweepRuns(st, runsDir(dir))
	ferr := fn(st, save)
	return stderrors.Join(ferr, save())
}

// sealLedgerDir keeps dir, the ledger's folder, the user's and the
// system's alone, inheriting nothing: no grant made on a folder above,
// for any sandbox, ever reaches the ledger or a run's private directory.
// Refuses reparse points on dir or runsDir(dir). Checked at every use,
// under the lock, and set again when it differs.
// sealed is the ledger's permissions: the system and the user only.
func sealed() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot read who runs the sandbox: "+err.Error())
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot seal the sandbox's ledger: "+err.Error())
	}
	return sd, nil
}

// reparse says whether p is there and is a reparse point.
func reparse(p string) bool {
	h, isReparse, err := openSecurityHandle(p, 0)
	if err != nil {
		return false
	}
	_ = windows.CloseHandle(h)
	return isReparse
}

func sealLedgerDir(dir string) error {
	sd, err := sealed()
	if err != nil {
		return err
	}
	if reparse(runsDir(dir)) {
		return errors.New(ErrStart, "the sandbox's ledger runs directory cannot be a reparse point")
	}
	h, isReparse, err := openSecurityHandle(dir, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return errors.Wrap(err, ErrStart, "cannot seal the sandbox's ledger: "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return errors.New(ErrStart, "the sandbox's ledger directory cannot be a reparse point")
	}
	if now, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION); err == nil && sealedAs(now, sd) {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return errors.Wrap(err, ErrStart, "cannot seal the sandbox's ledger: "+err.Error())
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return errors.Wrap(err, ErrStart, "cannot seal the sandbox's ledger: "+err.Error())
	}
	return nil
}

// sealedAs says whether now holds exactly want's entries, protected.
func sealedAs(now, want *windows.SECURITY_DESCRIPTOR) bool {
	dacl := func(sd *windows.SECURITY_DESCRIPTOR) string {
		s := sd.String()
		if i := strings.Index(s, "D:"); i >= 0 {
			return strings.Replace(s[i:], "D:PAI", "D:P", 1)
		}
		return ""
	}
	return dacl(now) == dacl(want)
}

// sweepRuns removes the private directories no run in the ledger owns:
// left by a ledger that was put aside.
func sweepRuns(st *ledgerState, runs string) {
	entries, err := os.ReadDir(runs)
	if err != nil {
		return
	}
	for _, e := range entries {
		if _, ok := st.Runs[e.Name()]; !ok {
			_ = os.RemoveAll(filepath.Join(runs, e.Name()))
		}
	}
}

// ledgerWait is how long a start waits for another to finish with the
// ledger.
const ledgerWait = 30 * time.Second

// errLedgerBusy: others kept the ledger for the whole wait.
var errLedgerBusy = stderrors.New("other sandboxes kept the ledger")

// lockLedger takes the lock file's exclusive lock, waiting for it at most
// wait. Windows keeps those who wait in line: asking again and again
// left one out for as long as others came and went (CI 23/12).
func lockLedger(path string, wait time.Duration) (func(), error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot open the sandbox's ledger lock: "+err.Error())
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot open the sandbox's ledger lock: "+err.Error())
	}
	if err := lockInLine(h, wait); err != nil {
		_ = windows.CloseHandle(h)
		return nil, errors.Wrap(err, ErrStart, "cannot lock the sandbox's ledger: "+err.Error())
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		_ = windows.CloseHandle(h)
	}, nil
}

// lockInLine locks h, opened for overlapped calls, waiting its turn for
// at most wait. Windows is done with the call when it returns.
func lockInLine(h windows.Handle, wait time.Duration) error {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(event) }()
	ol := &windows.Overlapped{HEvent: event}
	err = windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, ol)
	if !stderrors.Is(err, windows.ERROR_IO_PENDING) {
		return err
	}
	_, _ = windows.WaitForSingleObject(event, uint32(wait.Milliseconds())) // #nosec G115 -- a constant of seconds
	_ = windows.CancelIoEx(h, ol)                                          // nothing to cancel once locked
	var n uint32
	if err := windows.GetOverlappedResult(h, ol, &n, true); err != nil {
		return stderrors.Join(errLedgerBusy, err)
	}
	return nil
}

// readLedger reads the ledger; none yet is an empty one. A ledger that
// cannot be read stops every sandbox: what it records cannot be undone
// otherwise.
func readLedger(path string) (*ledgerState, error) {
	st := &ledgerState{Runs: map[string]*ledgerRun{}, Cuts: map[string]*ledgerCut{}}
	var b []byte
	err := atomicfile.Retry(func() (err error) {
		b, err = os.ReadFile(path) // #nosec G304 -- our own ledger directory
		return err
	})
	if stderrors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot read the sandbox's ledger: "+err.Error())
	}
	if err := json.Unmarshal(b, st); err != nil {
		// Put aside, not in the way of every sandbox to come: what it
		// recorded is cuts left frozen (stricter than before) and grants
		// to AppContainers that are gone, which reach nothing.
		aside := path + ".damaged-" + strconv.FormatInt(time.Now().Unix(), 10)
		if rerr := os.Rename(path, aside); rerr != nil {
			return nil, errors.Wrap(err, ErrStart, "the sandbox's ledger is damaged ("+path+"): "+err.Error())
		}
		return &ledgerState{Runs: map[string]*ledgerRun{}, Cuts: map[string]*ledgerCut{}}, nil
	}
	if st.Runs == nil {
		st.Runs = map[string]*ledgerRun{}
	}
	if st.Cuts == nil {
		st.Cuts = map[string]*ledgerCut{}
	}
	return st, nil
}

// writeLedger replaces the ledger whole: a new file renamed over the old,
// so that a crash leaves one or the other, never half.
func writeLedger(path string, st *ledgerState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return errors.Wrap(err, ErrStart, "cannot write the sandbox's ledger: "+err.Error())
	}
	tmp := path + ".new"
	if err := writeSynced(tmp, b); err != nil {
		return errors.Wrap(err, ErrStart, "cannot write the sandbox's ledger: "+err.Error())
	}
	if err := atomicfile.Retry(func() error { return os.Rename(tmp, path) }); err != nil {
		return errors.Wrap(err, ErrStart, "cannot write the sandbox's ledger: "+err.Error())
	}
	return nil
}

func writeSynced(path string, b []byte) error {
	var f *os.File
	err := atomicfile.Retry(func() (err error) {
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G304 -- our own ledger directory
		return err
	})
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	return stderrors.Join(werr, f.Sync(), f.Close())
}

// recoverDead undoes what each run whose process is gone left behind. A
// run whose undoing fails stays in the ledger, to be tried again.
func recoverDead(st *ledgerState, runs string) {
	live := map[string]bool{}
	for _, run := range st.Runs {
		if runAlive(run) {
			live[run.SID] = true
		}
	}
	for name, run := range st.Runs {
		if live[run.SID] {
			continue
		}
		// What it created cannot be told from what was there: no entry
		// naming an AppContainer stays, but those of the runs alive.
		_ = stripContainers(run.Writable, live) // what cannot be stripped is past the user's reach too
		if undoRun(st, name, run, runs) == nil {
			delete(st.Runs, name)
		}
	}
}

// undoRun revokes a run's grants (including any child cuts where a
// concurrent run froze this run's inherited SID), puts back the cuts it
// was the last to keep, and removes its AppContainer and temporary
// directory.
// revokeRun takes the run's SID off what it was granted, and off the cuts
// inside it, which may have kept the grant as their own.
func revokeRun(st *ledgerState, run *ledgerRun) []error {
	sid, err := windows.StringToSid(run.SID)
	if err != nil {
		return nil
	}
	var errs []error
	for _, p := range run.Granted {
		errs = append(errs, revoke(p, sid))
	}
	for _, c := range st.Cuts {
		if grantedAt(c.Path, run.Granted) {
			errs = append(errs, revoke(c.Path, sid))
		}
	}
	return errs
}

func grantedAt(p string, granted []string) bool {
	for _, g := range granted {
		if within(p, g) {
			return true
		}
	}
	return false
}

func undoRun(st *ledgerState, name string, run *ledgerRun, runs string) error {
	errs := revokeRun(st, run)
	for key, c := range st.Cuts {
		errs = append(errs, releaseCut(st, key, c, name))
	}
	errs = append(errs, removeAppContainer(name))
	if run.Tmp != "" && within(run.Tmp, runs) && !strings.EqualFold(run.Tmp, runs) {
		errs = append(errs, os.RemoveAll(run.Tmp))
	}
	return stderrors.Join(errs...)
}

// releaseCut drops name from the holders of c, and puts c's path back
// when none is left.
func releaseCut(st *ledgerState, key string, c *ledgerCut, name string) error {
	held := false
	for i, h := range c.Holders {
		if h == name {
			c.Holders = append(c.Holders[:i], c.Holders[i+1:]...)
			held = true
			break
		}
	}
	if !held || len(c.Holders) > 0 {
		return nil
	}
	if err := (cutOff{path: c.Path, acl: c.ACL}).restore(); err != nil {
		c.Holders = append(c.Holders, name) // tried again with the run
		return err
	}
	delete(st.Cuts, key)
	return nil
}

// runAlive says whether the process that made run is still running. One that
// cannot be asked is taken for alive: its changes are not undone under it.
func runAlive(run *ledgerRun) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, run.PID)
	if err != nil {
		return !stderrors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var code uint32
	if windows.GetExitCodeProcess(h, &code) == nil && code != uint32(windows.STATUS_PENDING) {
		return false
	}
	born, ok := creationTime(h)
	return !ok || born == run.Born
}

// creationTime is when the process of h was created.
func creationTime(h windows.Handle) (int64, bool) {
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0, false
	}
	return created.Nanoseconds(), true
}

// self is this process as the ledger records it.
func self() (uint32, int64) {
	born, _ := creationTime(windows.CurrentProcess())
	return windows.GetCurrentProcessId(), born
}
