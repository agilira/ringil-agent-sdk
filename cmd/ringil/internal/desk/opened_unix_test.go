// opened_unix_test.go: what is really started, on Linux and macOS
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build unix

package desk

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/signin"
)

// desktop puts programs that only write down how they were called in the
// place of the system's, and answers with what reads it: nothing of the
// real desktop is touched. says is what a program prints, by its name.
func desktop(t *testing.T, says map[string]string, programs ...string) (called func() string) {
	t.Helper()
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	for _, p := range programs {
		script := "#!/bin/sh\nprintf '%s\\n' \"" + p + " $*\" >> '" + calls + "'\nprintf '%s' '" + says[p] + "'\n"
		if err := os.WriteFile(filepath.Join(bin, p), []byte(script), 0o700); err != nil { // #nosec G306 -- a program of the test
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("DISPLAY", ":99")
	return func() string {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if b, err := os.ReadFile(calls); err == nil && strings.HasSuffix(string(b), "\n") {
				return string(b)
			}
		}
		return ""
	}
}

// systems is the opener of this system.
func systems() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func TestOpenedInTheBrowser(t *testing.T) {
	for link, open := range map[string]func(string) error{
		"http://127.0.0.1:8765/#a":               OpenBrowser,
		"http://[::1]:8765/":                     OpenBrowser,
		"https://accounts.example.com/o?a=1&b=2": OpenSignIn,
	} {
		called := desktop(t, nil, systems())
		if err := open(link); err != nil {
			t.Fatal(link, err)
		}
		if got := called(); got != systems()+" "+link+"\n" {
			t.Errorf("%s: %q", link, got)
		}
	}
}

// A file is opened by its program, or its folder is shown.
func TestOpenedFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a report.md")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	inFolder := "xdg-open " + filepath.Dir(file)
	if runtime.GOOS == "darwin" {
		inFolder = "open -R " + file
	}
	for folder, want := range map[bool]string{false: systems() + " " + file, true: inFolder} {
		called := desktop(t, nil, systems())
		if err := OpenFile(file, folder); err != nil {
			t.Fatal(err)
		}
		if got := called(); got != want+"\n" {
			t.Errorf("folder %v: %q, want %q", folder, got, want)
		}
	}
}

// With no opener the person is told, never left waiting.
func TestNothingToOpenWith(t *testing.T) {
	desktop(t, nil)
	if err := OpenBrowser("http://127.0.0.1:1/"); err == nil || !strings.Contains(err.Error(), "no browser could be opened") {
		t.Error(err)
	}
	if err := OpenFile(t.TempDir(), true); err == nil || !strings.Contains(err.Error(), "it could not be opened") {
		t.Error(err)
	}
}

// Over SSH there is no screen: nothing is started.
func TestNoScreen(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS has its screen with no variable")
	}
	desktop(t, nil, "xdg-open", "zenity")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	for what, err := range map[string]error{"a browser": OpenBrowser("http://127.0.0.1:1/"), "a file": OpenFile(t.TempDir(), true)} {
		if err == nil || !strings.Contains(err.Error(), "no graphical session") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if CanPick() {
		t.Error("a dialog with no screen")
	}
}

// The sign-in page goes to the browser of the links.
func TestSignInPageInTheLinksBrowser(t *testing.T) {
	page := filepath.Join(t.TempDir(), signin.Page("c"))
	if runtime.GOOS == "darwin" {
		called := desktop(t, map[string]string{"plutil": `{"LSHandlers":[{"LSHandlerURLScheme":"http","LSHandlerRoleAll":"org.mozilla.firefox"}]}`}, "open", "plutil")
		if err := OpenBrowser(page); err != nil {
			t.Fatal(err)
		}
		opened(t, called, "open -b org.mozilla.firefox "+page)
		return
	}
	data := t.TempDir()
	entry := filepath.Join(data, "applications", "fox.desktop")
	if err := os.MkdirAll(filepath.Dir(entry), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", data)
	says := map[string]string{"xdg-settings": "fox.desktop\n"}
	for _, c := range []struct {
		says map[string]string
		has  []string
		want string
	}{
		{says, []string{"xdg-settings", "gio", "gtk-launch", "xdg-open"}, "gio launch " + entry + " " + page},
		{says, []string{"xdg-settings", "gtk-launch", "xdg-open"}, "gtk-launch fox " + page},
		{says, []string{"xdg-settings", "xdg-open"}, "xdg-open " + page},
		{map[string]string{"xdg-mime": "fox.desktop"}, []string{"xdg-settings", "xdg-mime", "gio", "xdg-open"}, "gio launch " + entry + " " + page},
		{nil, []string{"gio", "xdg-open"}, "xdg-open " + page},
	} {
		called := desktop(t, c.says, c.has...)
		if err := OpenBrowser(page); err != nil {
			t.Fatal(err)
		}
		opened(t, called, c.want)
	}
}

// opened waits for want among the calls, the last of them.
func opened(t *testing.T, called func() string, want string) {
	t.Helper()
	got := ""
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if got = called(); strings.HasSuffix(got, want+"\n") {
			return
		}
	}
	t.Errorf("%q, want %q last", got, want)
}

// Where desktop files are: the person's own first, then the system's.
func TestAppDirs(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_DATA_HOME", "not/absolute")
	t.Setenv("XDG_DATA_DIRS", "")
	if got := strings.Join(appDirs(), " "); got != "/h/.local/share/applications /usr/local/share/applications /usr/share/applications" {
		t.Error(got)
	}
	t.Setenv("XDG_DATA_HOME", "/d")
	t.Setenv("XDG_DATA_DIRS", "/a:b:/c")
	if got := strings.Join(appDirs(), " "); got != "/d/applications /a/applications /c/applications" {
		t.Error(got)
	}
}

// dialog puts a folder dialog that runs script in the place of the system's.
func dialog(t *testing.T, script string) {
	t.Helper()
	desktop(t, nil)
	name := "zenity"
	if runtime.GOOS == "darwin" {
		name = "osascript"
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { // #nosec G306 -- a program of the test
		t.Fatal(err)
	}
}

func TestPickFolder(t *testing.T) {
	closed := "echo 'Gtk-WARNING' >&2; exit 1"
	if runtime.GOOS == "darwin" {
		closed = "echo 'execution error: User canceled. (-128)' >&2; exit 1"
	}
	for _, c := range []struct{ script, want, fails string }{
		{"echo '/home/a/My work/'", "/home/a/My work", ""},
		{"printf '\\357\\273\\277/b\\n'", "/b", ""}, // a BOM before it
		{"exit 0", "", ""},
		{closed, "", ""},
		{"echo 'no display here' >&2; exit 5", "", "the folder dialog did not open: no display here"},
	} {
		dialog(t, c.script)
		if !CanPick() {
			t.Fatal("no dialog")
		}
		got, err := PickFolder(t.Context(), "/start", "Choose")
		if got != c.want || (c.fails == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: %q %v", c.script, got, err)
		}
	}
}

// What a dialog complains of is bounded, and it never waits for a reader.
func TestPickFolderComplainsALot(t *testing.T) {
	dialog(t, "i=0; while [ $i -lt 3000 ]; do echo 0123456789 >&2; i=$((i+1)); done; exit 5")
	_, err := PickFolder(t.Context(), "", "Choose")
	if err == nil || len(err.Error()) > 4400 || len(err.Error()) < 4000 {
		t.Errorf("%d letters", len(err.Error()))
	}
}

// What went wrong is one argument, whatever it holds.
func TestAlert(t *testing.T) {
	const text = `it's "gone" $HOME`
	if runtime.GOOS == "darwin" {
		called := desktop(t, nil, "osascript")
		Alert(text)
		if got := called(); !strings.Contains(got, "RINGIL_ALERT") || strings.Contains(got, "gone") {
			t.Errorf("%q", got)
		}
		return
	}
	for program, want := range map[string]string{
		"notify-send": "notify-send --app-name=Ringil --icon=ringil Ringil " + text,
		"zenity":      "zenity --warning --title=Ringil --no-markup --text=" + text,
	} {
		called := desktop(t, nil, program)
		Alert(text)
		if got := called(); got != want+"\n" {
			t.Errorf("%q, want %q", got, want)
		}
	}
	desktop(t, nil)
	Alert(text) // nothing to show it with: no harm
}
