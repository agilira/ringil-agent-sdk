//go:build desktop

// desktop.go: ringil as a desktop app, the app in a window of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/camera"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/frame"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/pagewatch"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/spelling"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// appDist is the app's build, copied here by `make desktop` before the
// build (appdist/ is not in git).
//
//go:embed all:appdist
var appDist embed.FS

func init() { desktop = runDesktop }

// runDesktop opens the app signed in, in a window: no link, no token and
// no folder to configure. serve runs inside, on serve.listen; when a
// ringil serve of this machine answers there already, the window is on it
// (one serve for the data: never two running the same triggers and chats).
// A second launch brings the window forward. The window ends serve; serve
// ending (a restart or an import from the app, an error) ends the window.
func runDesktop(c *cli, ctx *orpheus.Context) error {
	defer c.shutdown()
	app, err := fs.Sub(appDist, "appdist")
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "the app is not built into this binary")
	}
	c.embeddedApp = app
	var win atomic.Pointer[application.WebviewWindow]
	again := &signInAgain{key: rand.Text()}
	entry := &door{key: again.key, now: time.Now}
	entry.resume()
	beat := &pulse{ask: pagewatch.Ask, visible: func() bool { return onScreen(win.Load()) }, call: func() { callPage(win.Load()) }}
	notes := newWindowNotes(&win)
	c.desktopNotes = notes
	look := windowTheme{dir: c.stateDir}
	c.camera, c.press = camera.Browser(), camera.Press()
	wa := application.New(application.Options{ // a second launch exits in here, before any serve starts
		Name: "Ringil",
		RawMessageHandler: func(_ application.Window, m string, _ *application.OriginInfo) {
			again.asked(m)
			notes.asked(m)
			look.asked(m)
			entry.asked(m)
			beat.asked(m, time.Now(), entry.mine)
			spelling.Asked(m)
			// off the message's thread: Print waits on the window's
			printAsked(again.key, m, func() { go withWindow(&win, func(w *application.WebviewWindow) { _ = w.Print() }) })
		},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "tech.ringil.app", OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			if w := win.Load(); w != nil {
				// off this thread: both wait on the window's, which waits
				// on this one when launches pile up
				go func() { w.Show().Focus() }()
			}
		}},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux: application.LinuxOptions{ApplicationID: "tech.ringil.app"},
	})
	sv, err := c.desktopServe(ctx, &win)
	if err != nil {
		return err
	}
	entry.app, entry.relink = sv.app, sv.relink
	silent := &watcher{beat: beat, entry: entry, stateDir: c.stateDir, restart: c.restartStuck(sv)}
	entry.fallen = silent.fell
	entry.close = func() { withWindow(&win, (*application.WebviewWindow).Close) }
	entry.looks = func() (string, string) { return notes.language(), look.saved() }
	link, shut, err := entry.serve()
	if err != nil {
		sv.stop()
		return cmp.Or(err, <-sv.served)
	}
	defer shut()
	again.open = func() {
		if w := win.Load(); w != nil {
			entry.expect()
			w.SetURL(link)
		}
	}
	// once: GTK says it again each time the app is asked forward
	started := sync.OnceFunc(func() {
		if wa.Context().Err() != nil {
			return // ended already: Wails takes no window more
		}
		o := windowOptions(sv, link)
		if runtime.GOOS == "windows" {
			o = fitWindow(o, wa.Screen.GetPrimary(), look.dark(wa.Env.IsDarkMode()))
		}
		openWindow(func() *application.WebviewWindow { return wa.Window.NewWithOptions(o) },
			func(w *application.WebviewWindow) {
				if sv.own {
					frame.OwnTitleBar(w)
				}
				spelling.Window(w)
				entry.watch(wa, w, link, func() { beat.fell(time.Now()) })
				win.Store(w) // dressed: a second launch never shows it before
			})
		notes.start()
		go silent.run(wa.Context())
	})
	wa.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { started() })
	defer notes.stop()
	return runWindow(wa, sv.served, sv.stop)
}

// withWindow does do to the window, once there is one.
func withWindow(win *atomic.Pointer[application.WebviewWindow], do func(*application.WebviewWindow)) {
	if w := win.Load(); w != nil {
		do(w)
	}
}

// onScreen is whether w is there to be seen.
func onScreen(w *application.WebviewWindow) bool {
	return w != nil && w.IsVisible() && !w.IsMinimised()
}

// printPrefix starts the page's ask to print (a Canvas's Print, 18/12,
// Antonio: the system's own dialog); the window's key follows it, which
// an artifact's frame never reads: none prints from there.
const printPrefix = "ringil:print:"

// printAsked prints the window as its system does (print: GTK's
// dialog, the Mac's, WebView2's; the page's print styles keep the sheet
// alone), when the page asks with the window's key.
func printAsked(key, m string, print func()) {
	if key != "" && m == printPrefix+key {
		print()
	}
}

// signInAgain signs the window in again when its session ends (the least
// used, past maxSessions of them, or unused a week): the app is this
// program, there is nothing to ask the person (11/12: "session expired"
// in the app). The page asks with the key its address carried in (the
// browser keeps the fragment over signin's redirect, which has none); an
// artifact's frame, which reaches the window's channel too, never sees
// it: no sign-in, no reload from there.
type signInAgain struct {
	key  string
	open func() // the window to its door, which signs it in
	mu   sync.Mutex
	last time.Time
}

// signInAgainPrefix starts the page's message; the key follows it.
const signInAgainPrefix = "ringil:signin:"

// againEvery bounds the sign-ins asked: a session refused at once (its
// file not written) shows the page that says so, never a loop.
const againEvery = time.Minute

// asked signs the window in again, when the message is the page's.
func (s *signInAgain) asked(m string) {
	got, ok := strings.CutPrefix(m, signInAgainPrefix)
	if !ok || s.key == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.key)) != 1 || s.open == nil {
		return
	}
	s.mu.Lock()
	now := time.Now()
	soon := now.Sub(s.last) < againEvery
	if !soon {
		s.last = now
	}
	s.mu.Unlock()
	if soon {
		return
	}
	s.open()
}

// windowOptions: the app draws the title bar (desktop.ts), inside the
// system's frame and its shadow (desktop_frame_*.go), when its serve has
// the window's buttons; on the Mac the system's three buttons stay, over
// it. On another process's serve the system's title bar stays.
func windowOptions(sv desktopRun, link string) application.WebviewWindowOptions {
	o := application.WebviewWindowOptions{Title: "Ringil", URL: link, Width: 1280, Height: 820,
		Frameless: frame.Frameless && sv.own,
		Hidden:    true, // shown once its titlebar is the app's
		// on Linux the page gets no folder dropped (WebKitGTK): the window
		// takes the drop, and gives the app the paths (desktop.ts)
		EnableFileDrop: runtime.GOOS == "linux",
		// the microphone for dictation and voice mode, without the
		// webview's own prompt (the system's own, on the Mac, still asks
		// once); never the camera. WebKitGTK has the media stream on by
		// default (2.52: checked 21/12)
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionMicrophone: application.PermissionAllow,
			application.PermissionCamera:     application.PermissionDeny,
		},
	}
	if sv.own {
		o.Mac = application.MacWindow{TitleBar: application.MacTitleBarHiddenInset}
	}
	return o
}

// windowActions answers the title bar's buttons (POST /v1/window/{action}:
// minimise, maximise, close), behind serve's guard: the app's session,
// from its own page.
func windowActions(win *atomic.Pointer[application.WebviewWindow]) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		do := map[string]func(*application.WebviewWindow){
			"minimise": func(x *application.WebviewWindow) { x.Minimise() },
			"maximise": (*application.WebviewWindow).ToggleMaximise,
			"close":    (*application.WebviewWindow).Close,
		}[r.PathValue("action")]
		x := win.Load()
		switch {
		case do == nil:
			fail(w, http.StatusNotFound, "NOT_FOUND", "no such window action")
		case x == nil:
			fail(w, http.StatusServiceUnavailable, "NO_WINDOW", "the window is not open yet")
		default:
			do(x)
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

// desktopRun is the serve the window shows: its address, its end
// (served) and how to ask for it (stop); own, when it runs in this
// process, with the title bar's window actions.
type desktopRun struct {
	app    string                 // "http://127.0.0.1:8765"
	relink func() (string, error) // a sign-in link to it, which works once
	served <-chan error
	ended  <-chan struct{} // closed once served has its error; nil, another process's
	stop   func()
	own    bool
}

// desktopServe is the one answering on serve.listen, else one started
// here.
func (c *cli) desktopServe(ctx *orpheus.Context, win *atomic.Pointer[application.WebviewWindow]) (desktopRun, error) {
	token, _, err := c.serveToken(ctx)
	if err != nil {
		return desktopRun{}, err
	}
	switch state := ourServe(ctx.Context(), localOf(c.serveListen()), token); state {
	case serveOurs, serveStarting:
		return c.desktopOnRunning(ctx, token)
	case serveOther, serveOld:
		return desktopRun{}, portTaken(localOf(c.serveListen()), state)
	}
	return c.desktopStartServe(ctx, win)
}

// desktopOnRunning: the serve already running; ending the window leaves
// it. It has no window actions: the window keeps the system's title bar.
func (c *cli) desktopOnRunning(ctx *orpheus.Context, token string) (desktopRun, error) {
	if err := waitServe(ctx.Context(), localOf(c.serveListen()), token, nil, ""); err != nil {
		return desktopRun{}, err
	}
	ended := make(chan error, 1)
	relink := func() (string, error) { return c.signInLink(ctx) }
	return desktopRun{app: "http://" + localOf(c.serveListen()), relink: relink, served: ended, stop: func() { ended <- nil }}, nil
}

// desktopStartServe starts serve in this process, with the title bar's
// window actions (GET /v1/window says they are there).
func (c *cli) desktopStartServe(ctx *orpheus.Context, win *atomic.Pointer[application.WebviewWindow]) (desktopRun, error) {
	l, err := c.serveListener()
	if err != nil {
		return desktopRun{}, err
	}
	run, cancel := context.WithCancel(ctx.Context())
	ready, served, ended := make(chan *serve.Server, 1), make(chan error, 1), make(chan struct{})
	var base string
	go func() {
		defer close(ended)
		defer closeQuietly(l)
		served <- c.serveOn(ctx, run, l, func(srv *serve.Server, addr string) {
			srv.Mount("GET /v1/window", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
			srv.Mount("POST /v1/window/{action}", windowActions(win))
			base = "http://" + localOf(addr)
			ready <- srv
		})
	}()
	select {
	case srv := <-ready:
		relink := func() (string, error) { return base + srv.SignInPath(), nil }
		return desktopRun{app: base, relink: relink, served: served, ended: ended, stop: cancel, own: true}, nil
	case err := <-served:
		cancel()
		return desktopRun{}, err
	}
}

// callPage has the page say how it is.
func callPage(w *application.WebviewWindow) {
	if w != nil {
		w.ExecJS(`window.dispatchEvent(new Event("ringil:there"))`)
	}
}

// quitsIn is how long the window may take to close.
const quitsIn = 10 * time.Second

// runWindow runs the app until its window closes (then serve is stopped)
// or serve ends (then the window closes); the first error of the two.
func runWindow(wa *application.App, served <-chan error, stop func()) error {
	ended, done := make(chan struct{}), make(chan struct{})
	var serr error
	go func() {
		defer close(done)
		select {
		case serr = <-served: // a restart or an import from the app, or an error
			// never waited for: when the window closed at the same moment,
			// Wails's loop is gone and Quit would wait for it forever (the
			// process hung on a SIGTERM, 07/12)
			go wa.Quit()
			// nor by a window that answers no more: the program ends all the same
			time.AfterFunc(quitsIn, func() {
				select {
				case <-ended:
				default:
					if !restarting.Load() {
						os.Exit(exitError)
					}
				}
			})
		case <-ended:
			stop()
			serr = <-served
		}
	}()
	err := wa.Run()
	close(ended)
	<-done
	return cmp.Or(err, serr)
}
