//go:build desktop

// desktop_notes.go: the desktop app's notes, with the system's own
// notifications; a click brings the window to the page of the note
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// windowNotes tells notes while the window is not in front, in the
// app's language (the page says it: langPrefix).
type windowNotes struct {
	win  *atomic.Pointer[application.WebviewWindow]
	ns   atomic.Pointer[notifications.NotificationService] // once started
	lang atomic.Value                                      // string
}

// langPrefix starts the page's message that says its language.
const langPrefix = "ringil:lang:"

func newWindowNotes(win *atomic.Pointer[application.WebviewWindow]) *windowNotes {
	n := &windowNotes{win: win}
	n.lang.Store(systemLang(os.Getenv))
	return n
}

// systemLang is the session's language, until the page says the app's.
func systemLang(getenv func(string) string) string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(k); v != "" {
			return strings.ToLower(v[:min(2, len(v))])
		}
	}
	return "en"
}

// start starts the system's notifications, once the app has started;
// without them (no notification service, a Mac build outside its
// bundle) a note is said nowhere.
func (n *windowNotes) start() {
	ns := notifications.New()
	startup := func() error { return ns.ServiceStartup(context.Background(), application.ServiceOptions{}) }
	var err error
	if runtime.GOOS == "windows" { // COM, which tells of a click, is on in the window's thread
		err = application.InvokeSyncWithError(startup)
	} else {
		err = startup()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ringil: no notifications:", err)
		return
	}
	ns.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error != nil {
			return
		}
		path, _ := r.Response.UserInfo["path"].(string)
		n.open(path)
	})
	n.ns.Store(ns)
	// the Mac asks the person once (elsewhere it is granted): not
	// waited for, the question may stay open
	go func() { _, _ = ns.RequestNotificationAuthorization() }()
}

// stop ends them.
func (n *windowNotes) stop() {
	if ns := n.ns.Load(); ns != nil {
		_ = ns.ServiceShutdown()
	}
}

// language is the app's, it or en.
func (n *windowNotes) language() string { return n.lang.Load().(string) }

// asked takes the page's language from its message, it or en.
func (n *windowNotes) asked(m string) {
	if lang, ok := strings.CutPrefix(m, langPrefix); ok && (lang == "it" || lang == "en") {
		n.lang.Store(lang)
	}
}

func (n *windowNotes) note(x desktopNote) {
	ns := n.ns.Load()
	w := n.win.Load()
	if ns == nil || (w != nil && w.IsFocused()) {
		return // the person is looking at the app
	}
	title, body := noteWords(n.language(), x)
	if err := ns.SendNotification(notifications.NotificationOptions{ID: x.ID, Title: title, Body: body,
		Data: map[string]any{"path": x.Path}}); err != nil {
		fmt.Fprintln(os.Stderr, "ringil: a notification was not shown:", err)
	}
}

// drop takes the note id away, if it is still shown.
func (n *windowNotes) drop(id string) {
	if ns := n.ns.Load(); ns != nil {
		_ = ns.RemoveNotification(id)
	}
}

// open brings the window in front, on the app's page path: a path of
// the app's own, never an address.
func (n *windowNotes) open(path string) {
	w := n.win.Load()
	if w == nil {
		return
	}
	if w.IsMinimised() { // never Restore: a maximised window would be made small
		w.UnMinimise()
	}
	w.Show()
	w.Focus()
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return
	}
	arg, _ := json.Marshal(path)
	w.ExecJS("window.dispatchEvent(new CustomEvent(\"ringil:open\",{detail:" + string(arg) + "}))")
}
