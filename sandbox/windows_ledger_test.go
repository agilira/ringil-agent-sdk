// windows_ledger_test.go: runs at once, runs of a dead process, mount roots
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build windows

package sandbox

import (
	"bufio"
	"context"
	stderrors "errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	goerrors "github.com/agilira/go-errors"
	"golang.org/x/sys/windows"
)

func init() {
	helpers["movetotmp"] = func(arg string) int {
		return say(os.Rename(arg, filepath.Join(os.Getenv("TMPDIR"), "moved")), "moved into tmp")
	}
	helpers["probe"] = probe
	helpers["link"] = func(arg string) int { return say(os.Link(arg, arg+".link"), "linked") }
	helpers["plant"] = func(arg string) int { return say(plant(arg), "planted") }
	helpers["plantsleep"] = func(arg string) int {
		if err := plant(arg); err != nil {
			return say(err, "")
		}
		fmt.Println("ok planted")
		time.Sleep(time.Hour)
		return 0
	}
}

// plant creates the directory arg open to every AppContainer and to
// everyone, as a program may when it creates something.
func plant(arg string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;S-1-15-2-1)(A;OICI;FA;;;WD)")
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(arg)
	if err != nil {
		return err
	}
	return windows.CreateDirectory(name, &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd})
}

// probe tries, for three seconds, to read what is hidden in arg and to
// write what is read-only there: "denied" if it never could.
func probe(arg string) int {
	fmt.Println("ok probing")
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if _, err := os.ReadFile(filepath.Join(arg, "keys", "f.txt")); err == nil {
			return say(nil, "LEAK read hidden")
		}
		if err := os.WriteFile(filepath.Join(arg, "hooks", "f.txt"), []byte("x"), 0o600); err == nil {
			return say(nil, "LEAK wrote read-only")
		}
	}
	fmt.Println("denied throughout")
	return 1
}

// keysAndHooks makes work/keys and work/hooks, each with f.txt.
func keysAndHooks(t *testing.T, work string) []string {
	t.Helper()
	var paths []string
	for _, d := range []string{"keys", "hooks"} {
		p := filepath.Join(work, d)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "f.txt"), []byte(d), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p, filepath.Join(p, "f.txt"))
	}
	return append(paths, work)
}

// A mount's root can be neither deleted nor moved: not into the run's
// temporary directory, which goes when the run ends, nor elsewhere.
func TestWindowsMountRootStays(t *testing.T) {
	b := newBench(t)
	other := filepath.Join(filepath.Dir(b.work), "other")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Mounts: append(b.mounts(), Mount{Source: other, Writable: true})}
	for _, c := range []struct{ what, arg string }{
		{"movetotmp", b.work}, {"rename", b.work}, {"remove", b.work}, {"rename", b.exe}, {"remove", b.exe},
	} {
		if out, _ := b.run(t, context.Background(), spec, c.what, c.arg); !strings.HasPrefix(out, "denied") {
			t.Errorf("%s %s: %q", c.what, c.arg, out)
		}
	}
	if _, err := os.Stat(filepath.Join(b.work)); err != nil {
		t.Errorf("the mount is gone: %v", err)
	}
}

// Whatever the order of the mounts, no grant of one reaches what another
// keeps: a read-only mount inside a hidden path's guarded parent stays
// read-only, a hidden path of a mount inside a read-only path stays hidden.
func TestWindowsCrossMountOrder(t *testing.T) {
	b := newBench(t)
	for _, d := range []string{"a/b", "a/x", "ro/secret"} {
		if err := os.MkdirAll(filepath.Join(b.work, d), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(b.work, d, "f.txt"), []byte(d), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w := func(rel string) string { return filepath.Join(b.work, filepath.FromSlash(rel)) }
	guarded := []Mount{{Source: b.work, Writable: true, Hide: []string{"a/x"}}, {Source: w("a/b")}}
	inRO := []Mount{{Source: b.work, Writable: true, ReadOnly: []string{"ro"}}, {Source: w("ro"), Hide: []string{"secret"}}}
	for _, c := range []struct {
		mounts    []Mount
		what, arg string
	}{
		{guarded, "write", w("a/b/f.txt")}, {guarded, "write", w("a/b/new.txt")}, {guarded, "read", w("a/x/f.txt")},
		{inRO, "read", w("ro/secret/f.txt")}, {inRO, "write", w("ro/f.txt")},
	} {
		for _, order := range [][]Mount{{c.mounts[0], c.mounts[1]}, {c.mounts[1], c.mounts[0]}} {
			spec := Spec{Mounts: append([]Mount{{Source: b.bin}}, order...)}
			if out, _ := b.run(t, context.Background(), spec, c.what, c.arg); !strings.HasPrefix(out, "denied") {
				t.Errorf("%s %s (mounts %v): %q", c.what, c.arg, order, out)
			}
		}
	}
}

// One run ending never opens what another, still running, keeps.
func TestWindowsRunsAtOnce(t *testing.T) {
	b := newBench(t)
	paths := keysAndHooks(t, b.work)
	before := permissions(t, paths)
	spec := Spec{Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: []string{"keys"}, ReadOnly: []string{"hooks"}}}}
	sb, _ := New()
	ctx, cancel := context.WithCancel(context.Background())
	a, err := sb.Start(ctx, Spec{Argv: []string{b.exe, "x"}, Mounts: spec.Mounts, Env: map[string]string{"RINGIL_SANDBOX_HELPER": "sleep"}})
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { // a ends, and releases what it kept, while b probes
		time.Sleep(time.Second)
		cancel()
		_ = a.Wait()
		close(ended)
	}()
	out, _ := b.run(t, context.Background(), spec, "probe", b.work)
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the first run did not end")
	}
	if !strings.Contains(out, "denied throughout") {
		t.Errorf("while the other run ended: %q", out)
	}
	putBack(t, paths, before)
}

// A run that ends while others keep the ledger is undone once they let it
// go, with no other run started.
func TestWindowsGivesBackLater(t *testing.T) {
	b := newBench(t)
	paths := keysAndHooks(t, b.work)
	before := permissions(t, paths)
	sb, _ := New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, err := sb.Start(ctx, Spec{Argv: []string{b.exe, "x"}, Env: map[string]string{"RINGIL_SANDBOX_HELPER": "sleep"},
		Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: []string{"keys"}, ReadOnly: []string{"hooks"}}}})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := ledgerDir()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockLedger(filepath.Join(dir, "lock"), ledgerWait)
	if err != nil {
		t.Fatal(err)
	}
	a.(*windowsProcess).run.wait = 200 * time.Millisecond
	cancel()
	err = a.Wait()
	changed := !slices.Equal(before, permissions(t, paths))
	unlock()
	if stderrors.Is(err, errLedgerBusy) || !changed {
		t.Errorf("ended with %v, permissions still changed: %v", err, changed)
	}
	putBack(t, paths, before)
}

// putBack waits for paths to have the permissions before: a run that
// found the ledger busy gives them back in its turn.
func putBack(t *testing.T, paths, before []string) {
	t.Helper()
	after := permissions(t, paths)
	for until := time.Now().Add(2 * time.Minute); !slices.Equal(before, after) && time.Now().Before(until); after = permissions(t, paths) {
		time.Sleep(50 * time.Millisecond)
	}
	if !slices.Equal(before, after) {
		t.Errorf("permissions not put back:\n%v\n%v", before, after)
	}
}

// What a process that died in a run had changed is undone by the next
// sandbox started: permissions as they were, no grant left, no
// AppContainer, no temporary directory.
func TestWindowsRecoversAfterCrash(t *testing.T) {
	b := newBench(t)
	paths := keysAndHooks(t, b.work)
	before := permissions(t, paths)
	name := crashHost(t, b)
	if slices.Equal(before, permissions(t, paths)) {
		t.Fatal("the dead run changed nothing: nothing to recover")
	}
	if _, err := b.run(t, context.Background(), Spec{}, "exit", "x"); err == nil {
		t.Fatal("want the exit error")
	}
	putBack(t, paths, before)
	for _, p := range paths {
		if n := containerEntries(t, p); n != 0 {
			t.Errorf("%s keeps %d AppContainer entries", p, n)
		}
	}
	if n := ownContainerEntries(t, filepath.Join(b.work, "planted")); n != 0 {
		t.Errorf("what the dead run planted keeps %d entries naming AppContainers", n)
	}
	pkg := filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", strings.ToLower(name))
	if _, err := os.Stat(pkg); err == nil {
		t.Errorf("the dead run's AppContainer is still there: %s", pkg)
	}
	dir, _ := ledgerDir()
	if _, err := os.Stat(filepath.Join(runsDir(dir), name)); err == nil {
		t.Error("the dead run's temporary directory is still there")
	}
}

// crashHost starts a process that runs a sandbox on b, kills it in the
// middle of the run, and returns the run's name.
func crashHost(t *testing.T, b bench) string {
	t.Helper()
	host := exec.Command(os.Args[0])
	host.Env = append(os.Environ(), "RINGIL_SANDBOX_HOST="+b.bin+";"+b.work+";"+b.exe)
	stdout, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	_ = host.Process.Kill()
	_ = host.Wait()
	name := strings.TrimSpace(line)
	if !strings.HasPrefix(name, "Ringil.Sandbox.") {
		t.Fatalf("the host did not start its run: %q", line)
	}
	return name
}

// hostAndHang starts a run that keeps work's keys hidden and hooks
// read-only, says its name, and waits to be killed.
func hostAndHang(arg string) int {
	f := strings.Split(arg, ";")
	if len(f) != 3 {
		return 2
	}
	sb, _ := New()
	spec := Spec{Argv: []string{f[2], filepath.Join(f[1], "planted")}, Env: map[string]string{"RINGIL_SANDBOX_HELPER": "plantsleep"},
		Mounts: []Mount{{Source: f[0]}, {Source: f[1], Writable: true, Hide: []string{"keys"}, ReadOnly: []string{"hooks"}}}}
	p, err := sb.Start(context.Background(), spec)
	if err != nil {
		fmt.Println("cannot start:", err)
		return 1
	}
	// The run's name once its program has planted: read from the program.
	planted := filepath.Join(f[1], "planted")
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(planted); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	fmt.Println(p.(*windowsProcess).run.name)
	time.Sleep(time.Hour)
	return 0
}

// Within one mount the stronger restriction holds: what is hidden stays
// hidden, what is read-only stays read-only, whatever is kept inside it.
func TestWindowsKeptInsideKept(t *testing.T) {
	b := newBench(t)
	for _, d := range []string{"a/b", "hooks/sub"} {
		if err := os.MkdirAll(filepath.Join(b.work, filepath.FromSlash(d)), 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{filepath.Dir(d), d} {
			if err := os.WriteFile(filepath.Join(b.work, filepath.FromSlash(f), "f.txt"), []byte(f), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := func(rel string) string { return filepath.Join(b.work, filepath.FromSlash(rel)) }
	for _, c := range []struct {
		hide, ro  []string
		what, arg string
	}{
		{[]string{"a"}, []string{"a/b"}, "read", w("a/f.txt")},
		{[]string{"a"}, []string{"a/b"}, "write", w("a/f.txt")},
		{nil, []string{"hooks", "hooks/sub/f.txt"}, "write", w("hooks/f.txt")},
		{nil, []string{"hooks", "hooks/sub/f.txt"}, "write", w("hooks/sub/new.txt")},
		{[]string{"hooks/sub"}, []string{"hooks"}, "write", w("hooks/f.txt")},
		{[]string{"hooks/sub"}, []string{"hooks"}, "read", w("hooks/sub/f.txt")},
	} {
		spec := Spec{Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: c.hide, ReadOnly: c.ro}}}
		if out, _ := b.run(t, context.Background(), spec, c.what, c.arg); !strings.HasPrefix(out, "denied") {
			t.Errorf("hide %v ro %v: %s %s: %q", c.hide, c.ro, c.what, c.arg, out)
		}
	}
}

// The ledger and the runs' private directories are the user's and the
// system's alone, inheriting nothing, and can never be granted.
func TestWindowsLedgerSealed(t *testing.T) {
	b := newBench(t)
	dir, err := ledgerDir()
	if err != nil {
		t.Fatal(err)
	}
	// Opened up first, inheriting from the folder above as a plain folder
	// does: the sandbox seals it again.
	open, err := windows.SecurityDescriptorFromString("D:")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, _ := open.DACL()
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := b.run(t, context.Background(), Spec{}, "exit", "x"); err == nil {
		t.Fatal("want the exit error")
	}
	user, _ := windows.GetCurrentProcessToken().GetTokenUser()
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	want := sd.String() // as Windows writes it back (well-known SIDs by their short names)
	if got := permissions(t, []string{dir})[0]; got != want {
		t.Errorf("ledger directory: %s, want %s", got, want)
	}
	for _, m := range []string{dir, runsDir(dir), filepath.Join(dir, "ledger.json")} {
		spec := Spec{Mounts: append(b.mounts(), Mount{Source: m})}
		if _, err := b.run(t, context.Background(), spec, "exit", "x"); !goerrors.HasCode(err, ErrGrant) {
			t.Errorf("granting %s: %v", m, err)
		}
	}
}

// A damaged ledger is put aside, never in the way of the sandboxes to come.
// One of the test's own: the user's is shared with the other packages'
// tests, running now, one of which would write it again first.
func TestWindowsDamagedLedgerPutAside(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ledger.json")
	if err := os.WriteFile(file, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := readLedger(file)
	if err != nil || len(st.Runs) != 0 || len(st.Cuts) != 0 {
		t.Fatalf("with a damaged ledger: %+v %v", st, err)
	}
	if aside, _ := filepath.Glob(file + ".damaged-*"); len(aside) != 1 {
		t.Errorf("the damaged ledger was not put aside: %v", aside)
	}
	st.Runs["one"] = &ledgerRun{PID: 1}
	if err := writeLedger(file, st); err != nil {
		t.Fatal(err)
	}
	if st, err := readLedger(file); err != nil || st.Runs["one"] == nil {
		t.Errorf("the ledger after it: %+v %v", st, err)
	}
}

// A kept path is the object, whatever name it is given: another case, the
// short 8.3 name; names Windows reads otherwise than written are refused.
func TestWindowsKeptByObject(t *testing.T) {
	b := newBench(t)
	long := filepath.Join(b.work, "averylongname")
	for _, d := range []string{long, filepath.Join(long, "b")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "f.txt"), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	short := shortName(t, long)
	t.Logf("short name: %q", short)
	mounts := func(hide, ro []string) Spec {
		return Spec{Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: hide, ReadOnly: ro}}}
	}
	cases := [][2][]string{{{"AVERYLONGNAME"}, {"averylongname/b"}}, {{"averylongname"}, {"AVERYLONGNAME/b"}}}
	if short != "" {
		cases = append(cases, [2][]string{{short}, {"averylongname/b"}}, [2][]string{{"averylongname"}, {short + "/b"}})
	}
	for _, c := range cases {
		for _, what := range []string{"read", "write"} {
			out, _ := b.run(t, context.Background(), mounts(c[0], c[1]), what, filepath.Join(long, "f.txt"))
			if !strings.HasPrefix(out, "denied") {
				t.Errorf("hide %v ro %v: %s: %q", c[0], c[1], what, out)
			}
		}
	}
	refusesOddNames(t, b, mounts)
}

// refusesOddNames: kept names Windows reads otherwise than written are
// refused.
func refusesOddNames(t *testing.T, b bench, mounts func(hide, ro []string) Spec) {
	t.Helper()
	for _, bad := range []string{"averylongname.", "averylongname ", "averylongname::$DATA", `..\private`, `averylongname\..\..\private`} {
		if _, err := b.run(t, context.Background(), mounts(nil, []string{bad}), "exit", "x"); !goerrors.HasCode(err, ErrConfig) {
			t.Errorf("kept %q: %v", bad, err)
		}
	}
}

// shortName is the 8.3 name of p's last component, "" when the volume
// gives none.
func shortName(t *testing.T, p string) string {
	t.Helper()
	long, _ := windows.UTF16FromString(p)
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetShortPathName(&long[0], &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		return ""
	}
	s := filepath.Base(windows.UTF16ToString(buf[:n]))
	if strings.EqualFold(s, filepath.Base(p)) {
		return ""
	}
	return s
}

// Nothing in the sandbox's own folder is ever kept or granted, even
// through a mount that holds it; refused before anything changes.
func TestWindowsLedgerNeverKept(t *testing.T) {
	b := newBench(t)
	dir, err := ledgerDir()
	if err != nil {
		t.Fatal(err)
	}
	before := permissions(t, []string{dir})
	parent := filepath.Dir(dir)
	base := filepath.Base(dir)
	for _, m := range []Mount{
		{Source: parent, Hide: []string{base + "/runs"}},
		{Source: parent, Writable: true, ReadOnly: []string{base + "/ledger.json"}},
		{Source: parent, Hide: []string{strings.ToUpper(base)}},
	} {
		spec := Spec{Mounts: append(b.mounts(), m)}
		if _, err := b.run(t, context.Background(), spec, "exit", "x"); !goerrors.HasCode(err, ErrGrant) {
			t.Errorf("mount %v: %v", m, err)
		}
	}
	putBack(t, []string{dir}, before)
}

// ownContainerEntries counts path's own entries naming any AppContainer
// or capability, ALL APPLICATION PACKAGES included.
func ownContainerEntries(t *testing.T, path string) int {
	t.Helper()
	_, dacl, err := daclOf(path)
	if err != nil {
		t.Fatal(err)
	}
	sids, err := containerSIDs(dacl, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return len(sids)
}

// What the program creates gets plain inherited permissions back when the
// run ends, whatever it gave it: no drop box for another run, no later
// hidden or read-only path made useless.
func TestWindowsCreatedGetsPlainPermissions(t *testing.T) {
	b := newBench(t)
	made := filepath.Join(b.work, "made")
	if out, err := b.run(t, context.Background(), Spec{}, "plant", made); !strings.HasPrefix(out, "ok") {
		t.Fatalf("plant: %q %v", out, err)
	}
	if own, err := hasOwnEntries(made); err != nil || own {
		t.Errorf("what the run made keeps permissions of its own: %v %v", own, err)
	}
	later := filepath.Join(made, "later.txt")
	if err := os.WriteFile(later, []byte("user data written later"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []Spec{
		{Mounts: []Mount{{Source: b.bin}}},
		{Mounts: []Mount{{Source: b.bin}, {Source: b.work, Writable: true, Hide: []string{"made"}}}},
	} {
		if out, _ := b.run(t, context.Background(), spec, "read", later); !strings.HasPrefix(out, "denied") {
			t.Errorf("mounts %v: %q", spec.Mounts, out)
		}
	}
}

// A file with more than one name is kept from the run under all of them:
// no grant reaches it through another name, hidden, read-only or
// protected; its permissions are put back after.
func TestWindowsLinkedFilesKept(t *testing.T) {
	b := newBench(t)
	paths := keysAndHooks(t, b.work)
	work2 := filepath.Join(filepath.Dir(b.work), "work2")
	if err := os.Mkdir(work2, 0o700); err != nil {
		t.Fatal(err)
	}
	link := func(from, to string) {
		if err := os.Link(from, to); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(b.work, "keys", "f.txt"), filepath.Join(b.work, "alias.txt"))
	link(filepath.Join(b.work, "hooks", "f.txt"), filepath.Join(work2, "hooklink.txt"))
	link(filepath.Join(b.private, "secret.txt"), filepath.Join(b.work, "plink.txt"))
	before := permissions(t, append(paths, filepath.Join(b.private, "secret.txt")))
	spec := Spec{Protected: []string{b.private}, Mounts: []Mount{{Source: b.bin},
		{Source: b.work, Writable: true, Hide: []string{"keys"}, ReadOnly: []string{"hooks"}}, {Source: work2, Writable: true}}}
	for _, c := range []struct{ what, arg string }{
		{"read", filepath.Join(b.work, "alias.txt")}, {"write", filepath.Join(b.work, "alias.txt")},
		{"read", filepath.Join(b.work, "keys", "f.txt")},
		{"write", filepath.Join(b.work, "hooks", "f.txt")}, {"write", filepath.Join(work2, "hooklink.txt")},
		{"read", filepath.Join(b.work, "plink.txt")},
	} {
		if out, _ := b.run(t, context.Background(), spec, c.what, c.arg); !strings.HasPrefix(out, "denied") {
			t.Errorf("%s %s: %q", c.what, c.arg, out)
		}
	}
	putBack(t, append(paths, filepath.Join(b.private, "secret.txt")), before)
}

// A file whose names all get the same access stays as granted: a link the
// program makes to a file it may write leaves that file usable after.
func TestWindowsOwnLinksStayUsable(t *testing.T) {
	b := newBench(t)
	a := filepath.Join(b.work, "a.txt")
	if err := os.WriteFile(a, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := b.run(t, context.Background(), Spec{}, "link", a); !strings.HasPrefix(out, "ok") {
		t.Fatalf("link: %q", out)
	}
	if out, _ := b.run(t, context.Background(), Spec{}, "read", a); !strings.HasPrefix(out, "ok read mine") {
		t.Errorf("after the program linked it: %q", out)
	}
}

// Regression: resetCreated skips NTFS junctions/reparse points so a
// junction planted inside a writable mount cannot wipe a host target's
// protected DACL.
// seal gives p a protected DACL: the system and the user only.
func seal(t *testing.T, p string) {
	t.Helper()
	sd, err := sealed()
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err == nil {
		err = windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsResetCreatedSkipsReparsePoint(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	work := filepath.Join(root, "work")
	junc := filepath.Join(work, "junc")
	for _, d := range []string{target, work} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	seal(t, target)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junc, target).CombinedOutput(); err != nil {
		t.Skipf("mklink /J unavailable: %v (%s)", err, out)
	}
	if err := resetCreated([]string{work}, map[objectID]bool{}); err != nil {
		t.Fatalf("resetCreated: %v", err)
	}
	after, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := after.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("junction target DACL protection was wiped: control=%#x err=%v", control, err)
	}
}

// A cut saves a path's permissions without the grants of the runs the
// ledger knows, and keeps every other app's.
func TestWindowsCutSavesNoRunGrants(t *testing.T) {
	sd, err := windows.SecurityDescriptorFromString("D:(A;OICI;FA;;;SY)(A;OICI;FA;;;S-1-15-2-1)(A;OICI;FA;;;S-1-15-2-10-20-30)(A;OICI;FR;;;S-1-15-2-7-8-9)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatal(err)
	}
	saved, err := stripRuns(dacl, map[string]bool{"S-1-15-2-10-20-30": true})
	if err != nil || !validACLBytes(saved) {
		t.Fatalf("stripRuns: %d bytes, %v", len(saved), err)
	}
	got := strings.Join(aceSIDs(t, (*windows.ACL)(unsafe.Pointer(&saved[0]))), " ")
	if want := "S-1-5-18 S-1-15-2-1 S-1-15-2-7-8-9"; got != want {
		t.Errorf("saved entries %q, want %q", got, want)
	}
}

// aceSIDs are the SIDs acl's entries name, in order.
func aceSIDs(t *testing.T, acl *windows.ACL) []string {
	t.Helper()
	var sids []string
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			t.Fatal(err)
		}
		sids = append(sids, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
	}
	return sids
}

// CI 23/12: sandboxes started one after the other by several processes
// kept another out of the ledger until its wait ran out. Whoever waits
// gets the lock in turn.
func TestWindowsLedgerLockInTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	const hold, busy = 50 * time.Millisecond, 4
	done, taken := make(chan struct{}), make(chan struct{}, 1000)
	var wg sync.WaitGroup
	defer func() { close(done); wg.Wait() }()
	for range busy {
		wg.Go(func() { lockOverAndOver(t, path, hold, done, taken) })
	}
	for range busy {
		<-taken // they are at it
	}
	for range 15 {
		start := time.Now()
		unlock, err := lockLedger(path, ledgerWait)
		if err != nil {
			t.Fatal(err)
		}
		unlock()
		if waited := time.Since(start); waited > 4*busy*hold {
			t.Errorf("waited %v while %d others took turns of %v", waited, busy, hold)
		}
	}
}

func lockOverAndOver(t *testing.T, path string, hold time.Duration, done <-chan struct{}, taken chan<- struct{}) {
	for {
		select {
		case <-done:
			return
		default:
		}
		unlock, err := lockLedger(path, ledgerWait)
		if err != nil {
			t.Error(err)
			return
		}
		select {
		case taken <- struct{}{}:
		default:
		}
		time.Sleep(hold)
		unlock()
	}
}

// A wait that runs out says so, and leaves the lock to be taken later.
func TestWindowsLedgerLockGivesUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := lockLedger(path, ledgerWait)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if err := lockInLine(h, 50*time.Millisecond); err == nil {
		t.Fatal("locked twice")
	}
	unlock()
	if err := lockInLine(h, time.Second); err != nil {
		t.Fatalf("after it was let go: %v", err)
	}
}
