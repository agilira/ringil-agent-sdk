// windows_sys.go: the Windows pieces of the AppContainer backend
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"encoding/binary"
	stderrors "errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"github.com/agilira/go-errors"
	"golang.org/x/sys/windows"
)

// procThreadAttributeSecurityCapabilities places a new process in an
// AppContainer (winbase.h: PROC_THREAD_ATTRIBUTE_SECURITY_CAPABILITIES).
const procThreadAttributeSecurityCapabilities = 0x00020009

// securityCapabilities is SECURITY_CAPABILITIES: the container, and no
// capability (so no network).
type securityCapabilities struct {
	AppContainerSid *windows.SID
	Capabilities    *windows.SIDAndAttributes
	CapabilityCount uint32
	Reserved        uint32
}

var (
	userenv                       = windows.NewLazySystemDLL("userenv.dll")
	procCreateAppContainerProfile = userenv.NewProc("CreateAppContainerProfile")
	procDeleteAppContainerProfile = userenv.NewProc("DeleteAppContainerProfile")
)

// appContainer is the AppContainer of one start.
type appContainer struct {
	name string
	sid  *windows.SID
}

func newAppContainer(name string) (*appContainer, error) {
	if err := procCreateAppContainerProfile.Find(); err != nil {
		return nil, errors.New(ErrUnavailable, "this Windows has no AppContainers")
	}
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, errors.Wrap(err, ErrStart, "cannot name the sandbox: "+err.Error())
	}
	var sid *windows.SID
	// #nosec G103 -- the Windows call's own convention: UTF-16 strings kept alive by the call, an out SID
	hr, _, _ := procCreateAppContainerProfile.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(n)), 0, 0, uintptr(unsafe.Pointer(&sid)))
	if hr != 0 {
		return nil, errors.New(ErrStart, "cannot create the sandbox's AppContainer: HRESULT 0x"+strconvHex(hr))
	}
	return &appContainer{name: name, sid: sid}, nil
}

// removeAppContainer deletes the profile of the AppContainer name; one
// that is not there is no error.
func removeAppContainer(name string) error {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	// #nosec G103 -- the Windows call's own convention: a UTF-16 string kept alive by the call
	hr, _, _ := procDeleteAppContainerProfile.Call(uintptr(unsafe.Pointer(n)))
	if hr != 0 && hr != hresultNotFound && hr != hresultFileNotFound {
		return errors.New(ErrStart, "cannot delete the sandbox's AppContainer: HRESULT 0x"+strconvHex(hr))
	}
	return nil
}

// HRESULTs of a profile that is not there.
const (
	hresultNotFound     = 0x80070490 // ERROR_NOT_FOUND
	hresultFileNotFound = 0x80070002 // ERROR_FILE_NOT_FOUND
)

func strconvHex(v uintptr) string {
	const digits = "0123456789abcdef"
	var b [16]byte
	i := len(b)
	for {
		i--
		b[i] = digits[v&0xf]
		if v >>= 4; v == 0 {
			return string(b[i:])
		}
	}
}

// openSecurityHandle opens path without following a final reparse point
// (junction or symlink) and reports whether path itself is one.
func openSecurityHandle(path string, access uint32) (windows.Handle, bool, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	h, err := windows.CreateFile(name, access|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, false, err
	}
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
		_ = windows.CloseHandle(h)
		return 0, false, err
	}
	return h, fi.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}

// validACLBytes checks that b holds at least an ACL header whose declared
// size fits within b.
func validACLBytes(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	size := int(binary.LittleEndian.Uint16(b[2:4]))
	return size >= 8 && size <= len(b)
}

// revoke removes every entry of sid from the ACL of path, never following
// a reparse point.
func revoke(path string, sid *windows.SID) error {
	h, isReparse, err := openSecurityHandle(path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		if stderrors.Is(err, windows.ERROR_FILE_NOT_FOUND) || stderrors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil // gone: nothing names the container any more
		}
		return errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return nil
	}
	return changeACLHandle(h, path, windows.EXPLICIT_ACCESS{AccessMode: windows.REVOKE_ACCESS}, sid)
}

// changeACLWith applies ea as it is to path's ACL via an open handle that
// does not follow reparse points, keeping protection from inheritance.
func changeACLWith(path string, ea windows.EXPLICIT_ACCESS, sid *windows.SID) error {
	h, isReparse, err := openSecurityHandle(path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return errors.New(ErrGrant, "refusing to change the permissions of a reparse point: "+path)
	}
	return changeACLHandle(h, path, ea, sid)
}

func changeACLHandle(h windows.Handle, path string, ea windows.EXPLICIT_ACCESS, sid *windows.SID) error {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	ea.Trustee = windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_WELL_KNOWN_GROUP, TrusteeValue: windows.TrusteeValueFromSID(sid)}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{ea}, dacl)
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot change the permissions of "+path+": "+err.Error())
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control, _, err := sd.Control(); err == nil && control&windows.SE_DACL_PROTECTED != 0 {
		info = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, info, nil, nil, acl, nil); err != nil {
		return errors.Wrap(err, ErrGrant, "cannot change the permissions of "+path+": "+err.Error())
	}
	return nil
}

// grantSplit gives sid self on the directory path itself, and inherited
// on what it holds.
func grantSplit(path string, sid *windows.SID, self, inherited windows.ACCESS_MASK) error {
	if err := changeACLWith(path, windows.EXPLICIT_ACCESS{AccessPermissions: self, AccessMode: windows.GRANT_ACCESS, Inheritance: windows.NO_INHERITANCE}, sid); err != nil {
		return err
	}
	return changeACLWith(path, windows.EXPLICIT_ACCESS{AccessPermissions: inherited, AccessMode: windows.GRANT_ACCESS,
		Inheritance: windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT | windows.INHERIT_ONLY}, sid)
}

// cutOff is a path made to inherit nothing, its ACL to restore (with
// transient AppContainer SIDs stripped), and the live ACL to freeze.
type cutOff struct {
	path      string
	acl       []byte // saved for restore (no transient AppContainer SIDs)
	cutACL    []byte // full ACL frozen by cut so concurrent live runs keep access
	protected bool   // it inherited nothing already: left alone
}

// readCut reads path's ACL as it is via a non-reparse-following handle,
// to cut it and put it back.
// runs are the SIDs of the sandbox runs the ledger knows: what they were
// granted is never saved as a path's own permissions.
func readCut(path string, runs map[string]bool) (cutOff, error) {
	h, isReparse, err := openSecurityHandle(path, windows.READ_CONTROL)
	if err != nil {
		return cutOff{}, errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return cutOff{}, errors.New(ErrGrant, "refusing to keep a reparse point from the sandbox: "+path)
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return cutOff{}, errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return cutOff{}, errors.New(ErrGrant, "cannot keep from the sandbox a path open to everyone: "+path)
	}
	control, _, err := sd.Control()
	if err != nil {
		return cutOff{}, errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	saved, err := stripRuns(dacl, runs)
	if err != nil {
		return cutOff{}, errors.Wrap(err, ErrGrant, "cannot read the permissions of "+path+": "+err.Error())
	}
	return cutOff{path: path, acl: saved, cutACL: aclBytes(dacl), protected: control&windows.SE_DACL_PROTECTED != 0}, nil
}

// stripRuns copies acl without the entries naming one of runs, so a
// concurrent run's grant is never saved into the ledger to be put back.
// Every other entry stays, an installed app's included.
func stripRuns(acl *windows.ACL, runs map[string]bool) ([]byte, error) {
	raw := aclBytes(acl)
	if !validACLBytes(raw) {
		return nil, stderrors.New("invalid ACL header")
	}
	out := make([]byte, 8, len(raw))
	copy(out, raw[:8])
	var kept uint16
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return nil, err
		}
		if namesRun(ace, runs) {
			continue
		}
		// #nosec G103 -- ACE bytes within the ACL buffer read from Windows
		out = append(out, unsafe.Slice((*byte)(unsafe.Pointer(ace)), ace.Header.AceSize)...)
		kept++
	}
	binary.LittleEndian.PutUint16(out[2:4], uint16(len(out))) // #nosec G115 -- bounded by uint16 source ACL size
	binary.LittleEndian.PutUint16(out[4:6], kept)
	return out, nil
}

func namesRun(ace *windows.ACCESS_ALLOWED_ACE, runs map[string]bool) bool {
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE && ace.Header.AceType != windows.ACCESS_DENIED_ACE_TYPE {
		return false
	}
	// #nosec G103 -- the SID an ACCESS_ALLOWED/DENIED ACE holds, as Windows lays it out
	return runs[(*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()]
}

// cut makes the path keep the permissions it had as its own and inherit
// nothing more, so that a grant on a directory above no longer reaches it.
func (c cutOff) cut() error {
	src := c.cutACL
	if len(src) == 0 {
		src = c.acl
	}
	if !validACLBytes(src) {
		return errors.New(ErrGrant, "cannot keep "+c.path+" from the sandbox: invalid saved ACL")
	}
	own := append([]byte(nil), src...)
	// #nosec G103 -- own is a validated copy of a whole ACL, as Windows laid it out
	acl := (*windows.ACL)(unsafe.Pointer(&own[0]))
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return errors.Wrap(err, ErrGrant, "cannot read the permissions of "+c.path+": "+err.Error())
		}
		ace.Header.AceFlags &^= windows.INHERITED_ACE
	}
	h, isReparse, err := openSecurityHandle(c.path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		return errors.Wrap(err, ErrGrant, "cannot keep "+c.path+" from the sandbox: "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return errors.New(ErrGrant, "refusing to keep a reparse point from the sandbox: "+c.path)
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		runtime.KeepAlive(own)
		return errors.Wrap(err, ErrGrant, "cannot keep "+c.path+" from the sandbox: "+err.Error())
	}
	runtime.KeepAlive(own)
	return nil
}

// restore puts the path's ACL back as it was, inheriting again.
func (c cutOff) restore() error {
	if c.protected {
		return nil
	}
	if !validACLBytes(c.acl) {
		return errors.New(ErrGrant, "cannot put back the permissions of "+c.path+": invalid saved ACL")
	}
	h, isReparse, err := openSecurityHandle(c.path, windows.READ_CONTROL|windows.WRITE_DAC)
	if err != nil {
		if stderrors.Is(err, windows.ERROR_FILE_NOT_FOUND) || stderrors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return nil
		}
		return errors.Wrap(err, ErrGrant, "cannot put back the permissions of "+c.path+": "+err.Error())
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if isReparse {
		return nil
	}
	// #nosec G103 -- c.acl is a validated copy of a whole ACL, as Windows laid it out
	acl := (*windows.ACL)(unsafe.Pointer(&c.acl[0]))
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		runtime.KeepAlive(c.acl)
		return errors.Wrap(err, ErrGrant, "cannot put back the permissions of "+c.path+": "+err.Error())
	}
	runtime.KeepAlive(c.acl)
	return nil
}

// aclBytes is a copy of acl (its size is the second word of its header).
func aclBytes(acl *windows.ACL) []byte {
	// #nosec G103 -- an ACL header's second word is its size; the bytes copied are that ACL's own
	size := *(*uint16)(unsafe.Add(unsafe.Pointer(acl), 2))
	out := make([]byte, size)
	// #nosec G103 -- the ACL's own bytes, size from its header
	copy(out, unsafe.Slice((*byte)(unsafe.Pointer(acl)), size))
	return out
}

// uiLimitAll keeps the program from the desktop: other processes'
// handles, the clipboard, global atoms, system settings, the display,
// logging off (winnt.h: JOB_OBJECT_UILIMIT_*).
const uiLimitAll = 0x000000FF

// newJob is a job that bounds every process of the run and kills them
// all when it is closed.
func newJob(l Limits) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, errors.Wrap(err, ErrStart, "cannot create the sandbox's job: "+err.Error())
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	// Each process, and the whole run too, within the same memory and CPU
	// time: children cannot add up past them.
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS |
		windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_PROCESS_TIME | windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION |
		windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_JOB_TIME
	info.BasicLimitInformation.ActiveProcessLimit = uint32(l.Processes)            // #nosec G115 -- validated positive, small
	info.BasicLimitInformation.PerProcessUserTimeLimit = l.CPU.Nanoseconds() / 100 // 100 ns units
	info.BasicLimitInformation.PerJobUserTimeLimit = l.CPU.Nanoseconds() / 100
	info.ProcessMemoryLimit = uintptr(l.Memory) // #nosec G115 -- validated positive
	info.JobMemoryLimit = uintptr(l.Memory)     // #nosec G115 -- validated positive
	// #nosec G103 -- the structure the call takes, by its size
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, errors.Wrap(err, ErrStart, "cannot bound the sandbox's job: "+err.Error())
	}
	ui := windows.JOBOBJECT_BASIC_UI_RESTRICTIONS{UIRestrictionsClass: uiLimitAll}
	// #nosec G103 -- the structure the call takes, by its size
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectBasicUIRestrictions, uintptr(unsafe.Pointer(&ui)), uint32(unsafe.Sizeof(ui))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, errors.Wrap(err, ErrStart, "cannot keep the sandbox from the desktop: "+err.Error())
	}
	return job, nil
}

// stdio is the program's standard input, output and error: pipes copied
// to and from Spec's readers and writers, or the NUL device.
type stdio struct {
	child     [3]*os.File // the program's ends, inheritable
	parent    []*os.File  // ours
	stdinPipe *os.File    // write end of stdin pipe, closed in wait
	copies    sync.WaitGroup
	errs      [2]error // output and error copies
}

func newStdio(spec Spec) (*stdio, error) {
	s := &stdio{}
	if err := s.open(spec); err != nil {
		s.closeAll()
		return nil, err
	}
	return s, nil
}

func (s *stdio) open(spec Spec) error {
	if err := s.input(spec.Stdin); err != nil {
		return err
	}
	if err := s.output(0, spec.Stdout); err != nil {
		return err
	}
	if err := s.errorOutput(spec); err != nil {
		return err
	}
	for _, f := range s.parent {
		// Ours stay ours: os.Pipe makes both ends inheritable.
		_ = windows.SetHandleInformation(windows.Handle(f.Fd()), windows.HANDLE_FLAG_INHERIT, 0)
	}
	for _, f := range s.child {
		if err := windows.SetHandleInformation(windows.Handle(f.Fd()), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return errors.Wrap(err, ErrStart, "cannot hand the program its input and output: "+err.Error())
		}
	}
	return nil
}

// errorOutput is the program's standard error: the output's own pipe
// when both are one writer (as os/exec does, so that it is never written
// from two copies at once), else a pipe of its own.
func (s *stdio) errorOutput(spec Spec) error {
	if spec.Stderr == nil || !sameWriter(spec.Stdout, spec.Stderr) {
		return s.output(1, spec.Stderr)
	}
	f, err := duplicate(s.child[1])
	s.child[2] = f
	return err
}

func (s *stdio) input(r io.Reader) error {
	if r == nil {
		f, err := os.Open(os.DevNull)
		s.child[0] = f
		return wrapStdio(err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return wrapStdio(err)
	}
	s.child[0], s.stdinPipe = pr, pw
	go func() {
		_, _ = io.Copy(pw, r) // a program that stops reading is no error
		_ = pw.Close()
	}()
	return nil
}

func (s *stdio) output(i int, w io.Writer) error {
	if w == nil {
		f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		s.child[i+1] = f
		return wrapStdio(err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return wrapStdio(err)
	}
	s.child[i+1], s.parent = pw, append(s.parent, pr)
	s.copies.Add(1)
	go func() {
		defer s.copies.Done()
		_, s.errs[i] = io.Copy(w, pr)
		_ = pr.Close()
	}()
	return nil
}

// sameWriter says whether a and b are the same writer; a type that
// cannot be compared is never the same.
func sameWriter(a, b io.Writer) (same bool) {
	defer func() {
		if recover() != nil {
			same = false
		}
	}()
	return a == b
}

// duplicate is a second handle to f's file.
func duplicate(f *os.File) (*os.File, error) {
	var h windows.Handle
	self := windows.CurrentProcess()
	if err := windows.DuplicateHandle(self, windows.Handle(f.Fd()), self, &h, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, wrapStdio(err)
	}
	return os.NewFile(uintptr(h), f.Name()), nil
}

func wrapStdio(err error) error {
	if err != nil {
		return errors.Wrap(err, ErrStart, "cannot prepare the program's input and output: "+err.Error())
	}
	return nil
}

func (s *stdio) childHandles() []windows.Handle {
	return []windows.Handle{windows.Handle(s.child[0].Fd()), windows.Handle(s.child[1].Fd()), windows.Handle(s.child[2].Fd())}
}

// closeChildEnds closes our copies of the program's ends: the outputs
// end when the program's processes are gone.
func (s *stdio) closeChildEnds() {
	for _, f := range s.child {
		if f != nil {
			_ = f.Close()
		}
	}
}

func (s *stdio) closeAll() {
	s.closeChildEnds()
	if s.stdinPipe != nil {
		_ = s.stdinPipe.Close()
	}
	for _, f := range s.parent {
		_ = f.Close()
	}
}

// wait closes the stdin write pipe and waits for the output copies: a
// writer's failure.
func (s *stdio) wait() error {
	if s.stdinPipe != nil {
		_ = s.stdinPipe.Close()
	}
	s.copies.Wait()
	return stderrors.Join(s.errs[0], s.errs[1])
}

// windowsEnvBlock is the program's whole environment, sorted and
// deduplicated case-insensitively as Windows expects: the system root
// (Windows' own libraries need it), PATH, the temporary directory, HOME,
// LANG, then Spec.Env.
// envEntry is a variable as it is written; the map holding it compares
// names as Windows does.
type envEntry struct{ key, val string }

func windowsEnvBlock(spec Spec, tmp, proxy string) ([]uint16, error) {
	root := os.Getenv("SystemRoot")
	byKey := map[string]envEntry{}
	set := func(k, v string) {
		byKey[envKey(k)] = envEntry{key: k, val: v}
	}
	// Windows starts an AppContainer only with LOCALAPPDATA set: it
	// points it, and TEMP, at the container's own folder.
	set("SystemRoot", root)
	set("LOCALAPPDATA", os.Getenv("LOCALAPPDATA"))
	set("PATH", strings.Join(windowsPath(spec), ";"))
	set("TEMP", tmp)
	set("TMP", tmp)
	set("TMPDIR", tmp)
	set("HOME", tmp)
	set("USERPROFILE", tmp)
	set("APPDATA", tmp) // without it programs make their folders where they are
	set("LANG", "C.UTF-8")
	// Windows' own variables: where the system is and how it finds
	// programs. No user data.
	userProfile := os.Getenv("USERPROFILE")
	for _, k := range []string{"windir", "SystemDrive", "ComSpec", "PATHEXT", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432",
		"CommonProgramFiles", "CommonProgramFiles(x86)", "CommonProgramW6432", "ProgramData", "NUMBER_OF_PROCESSORS",
		"PROCESSOR_ARCHITECTURE", "PROCESSOR_IDENTIFIER", "PROCESSOR_LEVEL", "PROCESSOR_REVISION", "OS", "PSModulePath"} {
		if v, ok := os.LookupEnv(k); ok {
			if strings.EqualFold(k, "PSModulePath") && userProfile != "" {
				v = dropProfilePaths(v, userProfile)
			}
			set(k, v)
		}
	}
	if spec.HomeShown != "" {
		set("HOME", filepath.FromSlash(spec.HomeShown))
	}
	if proxy != "" {
		setProxyEnv(set, proxy)
	}
	for k, v := range spec.Env {
		set(k, v)
	}
	return envBlock(byKey)
}

// envBlock is the environment in Windows' layout, sorted by name.
func envBlock(byKey map[string]envEntry) ([]uint16, error) {
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var block []uint16
	for _, k := range keys {
		e := byKey[k]
		kv, err := windows.UTF16FromString(e.key + "=" + e.val)
		if err != nil {
			return nil, configError("the environment holds a NUL")
		}
		block = append(block, kv...)
	}
	return append(block, 0), nil
}

// dropProfilePaths removes list entries lying under profile so host
// username paths are not leaked into the sandbox via PSModulePath.
func dropProfilePaths(list, profile string) string {
	var kept []string
	for _, entry := range strings.Split(list, listSeparator) {
		if entry != "" && !within(entry, profile) {
			kept = append(kept, entry)
		}
	}
	return strings.Join(kept, listSeparator)
}

// windowsPath is PATH: Spec.Path, or Windows' own directories.
func windowsPath(spec Spec) []string {
	if len(spec.Path) > 0 {
		out := make([]string, len(spec.Path))
		for i, p := range spec.Path {
			out[i] = filepath.FromSlash(p)
		}
		return out
	}
	root := os.Getenv("SystemRoot")
	return []string{filepath.Join(root, "System32"), root}
}

// program is the executable Argv[0] names: an absolute path, or a name
// found in the program's PATH (never the host's PATH or working
// directory).
func program(spec Spec) (string, error) {
	name := filepath.FromSlash(spec.Argv[0])
	if filepath.IsAbs(name) {
		return name, nil
	}
	if strings.ContainsAny(name, `\/:`) {
		return "", configError("the program is an absolute path or a bare name: " + spec.Argv[0])
	}
	candidates := []string{name, name + ".exe"}
	if filepath.Ext(name) == "" {
		candidates = []string{name + ".exe", name}
	}
	for _, dir := range windowsPath(spec) {
		for _, n := range candidates {
			p := filepath.Join(dir, n)
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				return p, nil
			}
		}
	}
	return "", errors.New(ErrStart, "program not found in the sandbox's PATH: "+spec.Argv[0])
}
