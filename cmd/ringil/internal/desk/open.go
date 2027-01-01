// open.go: opening a link in the user's browser, a file with its program
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package desk is what ringil asks of the desktop of the computer it runs
// on: to open a link or a file, to let the person choose a folder, to show
// what went wrong.
package desk

import (
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/signin"
)

// openable: an http link of this machine, or the sign-in page.
func openable(link string) bool {
	if filepath.IsAbs(link) && signin.IsPage(filepath.Base(link)) {
		return true
	}
	return strings.HasPrefix(link, "http://127.0.0.1:") || strings.HasPrefix(link, "http://[::1]:")
}

// systemOpener is the system's own opener of link (checked by startBrowser's callers).
func systemOpener(link string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", link) // #nosec G204 -- a loopback http link or the sign-in page, checked
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link) // #nosec G204 -- as above
	}
	return exec.Command("xdg-open", link) // #nosec G204 -- as above
}

// OpenBrowser opens an http link of this machine, or the sign-in page (a
// file of that name), in the default browser, by the system's own opener.
func OpenBrowser(link string) error {
	if !openable(link) {
		return errors.New(clierr.Usage, "only a link of this machine is opened")
	}
	return startBrowser(link)
}

// OpenSignIn opens a service's sign-in page, an https address, which
// the service itself gave.
func OpenSignIn(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return errors.New(clierr.Usage, "a sign-in page is an https address")
	}
	if !publicHost(strings.ToLower(u.Hostname())) {
		return errors.New(clierr.Usage, "a sign-in page must be a public address")
	}
	raw := u.String()
	if strings.ContainsFunc(raw, unsafeInLink) {
		return errors.New(clierr.Usage, "a sign-in page holds unsafe characters")
	}
	return startBrowser(raw)
}

// publicHost: neither this machine nor an address of its network, however
// it is written: a browser reads localhost. as localhost, and any name that
// ends in a number (127.1, 2130706433, 0x7f.1) as an address; letters and
// digits that are not ASCII it turns into others (an address has none, RFC
// 3986: a name of theirs is written xn--).
func publicHost(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.ContainsFunc(host, notASCII) {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	return !numeric(host[strings.LastIndexByte(host, '.')+1:])
}

func notASCII(r rune) bool { return r > unicode.MaxASCII }

// numeric: a browser reads label, the last of a name, as a number.
func numeric(label string) bool {
	if hex, ok := strings.CutPrefix(label, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return strings.Trim(label, "0123456789") == ""
}

// unsafeInLink: what a system's opener could read as more than a link.
func unsafeInLink(r rune) bool {
	return r <= 0x20 || strings.ContainsRune("\x7f\"'\\<>", r)
}

// startBrowser opens link, checked by its caller.
func startBrowser(link string) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New(clierr.Usage, "no graphical session to open a browser in") // over SSH xdg-open would start a text browser
	}
	var cmd *exec.Cmd
	if filepath.IsAbs(link) { // the sign-in page: the links' browser, not the .html files' program
		cmd = pageOpener(runtime.GOOS, link)
	}
	if cmd == nil {
		cmd = systemOpener(link)
	}
	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, clierr.Usage, "no browser could be opened")
	}
	go func() { _ = cmd.Wait() }() // the opener ends by itself; nothing is left behind
	return nil
}

// documents are the files opened with the computer's program: what one
// reads, looks at or edits (text, pages, images, PDFs, office files,
// sound and video). Anything else (a program, a script, a shortcut, a
// disk image, a system setting) is only shown in its folder, so that a
// click in the app never runs what an agent wrote.
var documents = map[string]bool{
	".md": true, ".markdown": true, ".txt": true, ".csv": true, ".tsv": true, ".log": true, ".json": true,
	".html": true, ".htm": true, ".svg": true, ".pdf": true, ".epub": true, ".rtf": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true, ".bmp": true, ".tif": true, ".tiff": true,
	".docx": true, ".doc": true, ".xlsx": true, ".xls": true, ".pptx": true, ".ppt": true,
	".odt": true, ".ods": true, ".odp": true, ".pages": true, ".numbers": true, ".key": true,
	".mp3": true, ".wav": true, ".ogg": true, ".flac": true, ".m4a": true,
	".mp4": true, ".webm": true, ".mov": true, ".mkv": true,
}

// opens says whether the file at path is opened with the computer's
// program: a document by its name, a regular file, not executable.
func opens(path string) bool {
	if !documents[strings.ToLower(filepath.Ext(path))] {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0o111 == 0)
}

// OpenFile opens an artifact's file with the computer's own program, or
// shows it in its folder: serve's Config.Open on one's own computer.
func OpenFile(path string, folder bool) error {
	if !folder && !opens(path) {
		return errors.New(clierr.Usage, "this kind of file is not opened from here: open it from its folder")
	}
	cmd, err := opener(path, folder)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, clierr.Usage, "it could not be opened")
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// opener is the system's command that opens path, or shows it in its
// folder.
func opener(path string, folder bool) (*exec.Cmd, error) {
	var args []string
	switch runtime.GOOS {
	case "darwin":
		args = pick(folder, []string{"open", "-R", path}, []string{"open", path})
	case "windows":
		if folder {
			return explorerSelect(path), nil
		}
		args = []string{"rundll32", "url.dll,FileProtocolHandler", path}
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return nil, errors.New(clierr.Usage, "no graphical session to open it in")
		}
		args = pick(folder, []string{"xdg-open", filepath.Dir(path)}, []string{"xdg-open", path})
	}
	return exec.Command(args[0], args[1:]...), nil // #nosec G204 -- the system's opener on an artifact's own path, no shell; only a document (opens)
}

func pick(folder bool, inFolder, file []string) []string {
	if folder {
		return inFolder
	}
	return file
}
