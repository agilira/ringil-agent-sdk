// open_test.go: what the app may open on this computer
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package desk

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/signin"
)

// Only a document is opened with the computer's program; a program, a
// script, a shortcut, a disk image, an executable or a file gone is only
// shown in its folder.
func TestSecurityOpenNeverRunsAProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // nothing of the real desktop is started, were a check to fail
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, p := range []string{write("setup.EXE", 0o600), write("run.sh", 0o600), write("app.desktop", 0o600), write("x.js", 0o600),
		write("a.settingcontent-ms", 0o600), write("b.scf", 0o600), write("c.iso", 0o600), write("d.fileloc", 0o600), write("e.chm", 0o600),
		filepath.Join(dir, "gone.md")} {
		if opens(p) {
			t.Errorf("%s would be opened", filepath.Base(p))
		}
		if err := OpenFile(p, false); err == nil || !strings.Contains(err.Error(), "open it from its folder") {
			t.Errorf("%s: %v", filepath.Base(p), err)
		}
	}
	checkDocumentsOpen(t, write)
}

// checkDocumentsOpen: documents open, an executable one (outside
// Windows) does not.
func checkDocumentsOpen(t *testing.T, write func(string, os.FileMode) string) {
	t.Helper()
	if !opens(write("report.md", 0o600)) || !opens(write("page.HTML", 0o644)) || !opens(write("sheet.xlsx", 0o600)) {
		t.Error("a document not opened")
	}
	if runtime.GOOS != "windows" && opens(write("tool.pdf", 0o700)) {
		t.Error("an executable file would be opened")
	}
}

// The opener takes a sign-in page by its name, no other file.
func TestOpenBrowserOnlyThePage(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // nothing of the real desktop is started, were a check to fail
	for _, p := range []string{filepath.Join(t.TempDir(), "x.html"), signin.Page("c"), filepath.Join(t.TempDir(), ".ringil-signin-zz.html"), "file:///etc/passwd"} {
		if err := OpenBrowser(p); err == nil || !strings.Contains(err.Error(), "only a link of this machine") {
			t.Errorf("%q: %v", p, err)
		}
	}
	if !signin.IsPage(signin.Page("c")) || signin.IsPage(".ringil-signin-.html") {
		t.Fatal("the page's name")
	}
}

// Only a link of this machine is ever handed to the browser.
func TestOpenBrowserOnlyLoopback(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // nothing of the real desktop is started, were a check to fail
	for _, bad := range []string{"https://evil.example.com", "file:///etc/passwd", "http://10.0.0.1:8765/"} {
		if err := OpenBrowser(bad); err == nil {
			t.Errorf("%s opened", bad)
		}
	}
}

// A service gives its sign-in page: an https address of the internet, and
// nothing a system's opener could read as more.
func TestSecurityOpenSignInOnlyAPublicAddress(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // nothing of the real desktop is started, were a check to fail
	for bad, why := range map[string]string{
		"http://example.com/":        "https address",
		"https:example.com":          "https address",
		"https://a:b@example.com/":   "https address",
		"file:///etc/passwd":         "https address",
		"https://%zz/":               "https address",
		"https:///x":                 "public address",
		"https://localhost/":         "public address",
		"https://A.LOCALHOST/":       "public address",
		"https://127.0.0.1/":         "public address",
		"https://１２７.１/":             "public address",
		"https://ｌocalhost/":         "public address",
		"https://[::1]/":             "public address",
		"https://localhost./":        "public address",
		"https://a.localhost./":      "public address",
		"https://127.0.0.1./":        "public address",
		"https://127.1/":             "public address",
		"https://2130706433/":        "public address",
		"https://0x7f.0.0.1/":        "public address",
		"https://0x7f000001/":        "public address",
		"https://0X7F.1/":            "public address",
		"https://192.168.257/":       "public address",
		"https://[::ffff:10.0.0.1]/": "public address",
		"https://example.com../":     "public address",
		"https://%E2%91%A027.0.0.1/": "public address",
		"https://192.168.1.1/":       "public address",
		"https://169.254.169.254/":   "public address",
		"https://example.com/?a='b'": "unsafe characters",
		`https://example.com/?a="b"`: "unsafe characters",
	} {
		if err := OpenSignIn(bad); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v, want %q", bad, err, why)
		}
	}
}

// Names with numbers in them are names.
func TestPublicHost(t *testing.T) {
	for _, host := range []string{"example.com", "example.com.", "1.example.com", "8.8.8.8", "a.0xyz", "1e100.net", "xn--bcher-kva.example", "0x7f.example", "[2001:4860:4860::8888]"} {
		if !publicHost(strings.Trim(host, "[]")) {
			t.Errorf("%s refused", host)
		}
	}
}
