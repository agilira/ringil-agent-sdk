// browser.go: opening a link in the user's browser
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/agilira/go-errors"
)

// openable: an http link of this machine, or the sign-in page.
func openable(link string) bool {
	if filepath.IsAbs(link) && isSignInPage(filepath.Base(link)) {
		return true
	}
	return strings.HasPrefix(link, "http://127.0.0.1:") || strings.HasPrefix(link, "http://[::1]:")
}

// systemOpener is the system's own opener of link (checked by openable).
func systemOpener(link string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", link) // #nosec G204 -- a loopback http link or the sign-in page, checked
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link) // #nosec G204 -- as above
	}
	return exec.Command("xdg-open", link) // #nosec G204 -- as above
}

// openBrowser opens an http link of this machine, or the sign-in page (a
// file of that name), in the default browser, by the system's own opener.
func openBrowser(link string) error {
	if !openable(link) {
		return errors.New(ErrUsage, "only a link of this machine is opened")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New(ErrUsage, "no graphical session to open a browser in") // over SSH xdg-open would start a text browser
	}
	var cmd *exec.Cmd
	if filepath.IsAbs(link) { // the sign-in page: the links' browser, not the .html files' program
		cmd = pageOpener(runtime.GOOS, link)
	}
	if cmd == nil {
		cmd = systemOpener(link)
	}
	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, ErrUsage, "no browser could be opened")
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

// openFile opens an artifact's file with the computer's own program, or
// shows it in its folder: serve's Config.Open on one's own computer.
func openFile(path string, folder bool) error {
	if !folder && !opens(path) {
		return errors.New(ErrUsage, "this kind of file is not opened from here: open it from its folder")
	}
	cmd, err := opener(path, folder)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, ErrUsage, "it could not be opened")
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
			return nil, errors.New(ErrUsage, "no graphical session to open it in")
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
