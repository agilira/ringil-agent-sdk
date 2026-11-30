// browserpage.go: the sign-in page opened by the browser the person set
// for links, not by what opens .html files (often an editor)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// pageOpener is the command that opens page in the browser set for http
// links, by the system's own tools; nil when none is found (the caller
// falls back to the opener of .html files).
func pageOpener(goos, page string) *exec.Cmd {
	switch goos {
	case "darwin":
		// #nosec G204 -- a bundle id read from the person's own settings, checked; the page's own path
		return exec.Command("open", "-b", macHTTPHandler(macHandlers()), page)
	case "linux", "freebsd", "openbsd", "netbsd":
		return linuxPageOpener(page)
	}
	return nil
}

// linuxPageOpener: the default web browser's desktop file, launched with
// the page (gio launch, else gtk-launch); nil when it is not found.
func linuxPageOpener(page string) *exec.Cmd {
	id := desktopID(output("xdg-settings", "get", "default-web-browser"))
	if id == "" {
		id = desktopID(output("xdg-mime", "query", "default", "x-scheme-handler/http"))
	}
	if id == "" {
		return nil
	}
	if gio, err := exec.LookPath("gio"); err == nil {
		if path := findDesktop(id, appDirs()); path != "" {
			return exec.Command(gio, "launch", path, page) // #nosec G204 -- a desktop file found by its checked id; the page's own path
		}
	}
	if gtk, err := exec.LookPath("gtk-launch"); err == nil {
		return exec.Command(gtk, strings.TrimSuffix(id, ".desktop"), page) // #nosec G204 -- as above
	}
	return nil
}

var desktopIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.desktop$`)

// desktopID is the first line of out when it is a desktop file's id.
func desktopID(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if !desktopIDPattern.MatchString(line) {
		return ""
	}
	return line
}

// appDirs are where desktop files are, in the XDG order.
func appDirs() []string {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	dirs := []string{data}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(sys) {
		if filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = filepath.Join(d, "applications")
	}
	return out
}

// findDesktop is the first desktop file named id in dirs.
func findDesktop(id string, dirs []string) string {
	for _, d := range dirs {
		p := filepath.Join(d, id)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// macHandlers are the person's LaunchServices handlers, as JSON.
func macHandlers() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	plist := filepath.Join(home, "Library", "Preferences", "com.apple.LaunchServices", "com.apple.launchservices.secure.plist")
	return output("plutil", "-convert", "json", "-o", "-", plist)
}

var bundleIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

// macHTTPHandler is the bundle id set for http links in handlers (the
// LaunchServices settings as JSON); Safari, macOS's own, when none is.
func macHTTPHandler(handlers string) string {
	var ls struct {
		LSHandlers []struct {
			Scheme string `json:"LSHandlerURLScheme"`
			Role   string `json:"LSHandlerRoleAll"`
		}
	}
	if json.Unmarshal([]byte(handlers), &ls) == nil {
		for _, h := range ls.LSHandlers {
			if strings.EqualFold(h.Scheme, "http") && bundleIDPattern.MatchString(h.Role) {
				return h.Role
			}
		}
	}
	return "com.apple.Safari"
}

// output is a short command's output; "" on any failure.
func output(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, name, args...).Output() // #nosec G204 -- fixed system tools, fixed arguments
	if err != nil {
		return ""
	}
	return string(b)
}
