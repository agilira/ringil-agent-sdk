// shortcut_darwin.go: Ringil.app in ~/Applications
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// iconICNS is Ringil's icon for macOS, made from icon/ringil.svg.
//
//go:embed icon/ringil.icns
var iconICNS []byte

// appBundle is ~/Applications/Ringil.app.
func appBundle() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.Wrap(err, clierr.Usage, "no home directory")
	}
	return filepath.Join(home, "Applications", "Ringil.app"), nil
}

// makeShortcut writes Ringil.app: a script that runs ringil (exe) with
// flags, the icon, and its Info.plist. Made here, it carries no
// quarantine: it opens without a warning.
func (c *cli) makeShortcut(exe string, flags []string) (string, error) {
	app, err := appBundle()
	if err != nil {
		return "", err
	}
	if !oursOrNone(app) {
		return "", errors.New(clierr.Usage, app+" is not the one ringil made: left as it is")
	}
	script := "#!/bin/sh\nexec " + shellQuote(exe)
	for _, f := range flags {
		script += " " + shellQuote(f)
	}
	script += " app --from-icon\n"
	files := []struct {
		path string
		body []byte
		mode os.FileMode
	}{
		// the marker first: a write that stops halfway leaves an app ringil
		// may still write over or remove
		{filepath.Join(app, "Contents", "Resources", bundleMarker), []byte("made by ringil shortcut\n"), 0o600},
		{filepath.Join(app, "Contents", "MacOS", "Ringil"), []byte(script), 0o700},
		{filepath.Join(app, "Contents", "Resources", "ringil.icns"), iconICNS, 0o600},
		{filepath.Join(app, "Contents", "Info.plist"), []byte(infoPlist), 0o600},
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
			return "", errors.Wrap(err, clierr.Usage, "cannot make "+filepath.Dir(f.path))
		}
		if err := writeAtomic(f.path, f.body, f.mode); err != nil {
			return "", err
		}
	}
	return app, nil
}

func removeShortcut() error {
	app, err := appBundle()
	if err != nil {
		return err
	}
	if _, err := os.Lstat(app); os.IsNotExist(err) {
		return nil
	}
	if !oursOrNone(app) {
		return errors.New(clierr.Usage, app+" is not the one ringil made: left as it is")
	}
	return os.RemoveAll(app)
}

// bundleMarker marks a Ringil.app that ringil shortcut made: only that one
// is written over or removed (an official Ringil.app never is).
const bundleMarker = "ringil-shortcut"

// oursOrNone: no app there, or a folder (not a link) holding the marker.
func oursOrNone(app string) bool {
	info, err := os.Lstat(app)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil || !info.IsDir() {
		return false
	}
	m, err := os.Lstat(filepath.Join(app, "Contents", "Resources", bundleMarker))
	return err == nil && m.Mode().IsRegular()
}

// shellQuote is s in single quotes, for sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// infoPlist: an app with no Dock icon of its own (it opens the browser and
// ends), named Ringil, with its icon.
const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Ringil</string>
	<key>CFBundleDisplayName</key><string>Ringil</string>
	<key>CFBundleIdentifier</key><string>tech.ringil.Ringil</string>
	<key>CFBundleExecutable</key><string>Ringil</string>
	<key>CFBundleIconFile</key><string>ringil</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleVersion</key><string>1</string>
	<key>LSUIElement</key><true/>
</dict>
</plist>
`
