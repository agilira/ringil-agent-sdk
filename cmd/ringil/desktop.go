//go:build desktop

// desktop.go: ringil as a desktop app, the app in a window of its own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"context"
	"embed"
	"io/fs"
	"sync/atomic"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"github.com/wailsapp/wails/v3/pkg/application"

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
		return errors.Wrap(err, ErrUsage, "the app is not built into this binary")
	}
	c.embeddedApp = app
	var win atomic.Pointer[application.WebviewWindow]
	wa := application.New(application.Options{ // a second launch exits in here, before any serve starts
		Name: "Ringil",
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "tech.ringil.app", OnSecondInstanceLaunch: func(application.SecondInstanceData) {
			if w := win.Load(); w != nil {
				w.Show()
				w.Focus()
			}
		}},
		Mac:   application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux: application.LinuxOptions{ApplicationID: "tech.ringil.app"},
	})
	link, served, stop, err := c.desktopServe(ctx)
	if err != nil {
		return err
	}
	win.Store(wa.Window.NewWithOptions(application.WebviewWindowOptions{Title: "Ringil", URL: link, Width: 1280, Height: 820}))
	return runWindow(wa, served, stop)
}

// desktopServe is the serve the window shows, and its sign-in link: the
// one answering on serve.listen, else one started here, whose end served
// tells and stop asks for.
func (c *cli) desktopServe(ctx *orpheus.Context) (link string, served <-chan error, stop func(), err error) {
	token, _, err := c.serveToken(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	switch state := ourServe(ctx.Context(), localOf(c.serveListen()), token); state {
	case serveOurs, serveStarting:
		return c.desktopOnRunning(ctx, token)
	case serveOther, serveOld:
		return "", nil, nil, portTaken(localOf(c.serveListen()), state)
	}
	return c.desktopStartServe(ctx)
}

// desktopOnRunning: the serve already running; ending the window leaves it.
func (c *cli) desktopOnRunning(ctx *orpheus.Context, token string) (string, <-chan error, func(), error) {
	if err := waitServe(ctx.Context(), localOf(c.serveListen()), token, nil, ""); err != nil {
		return "", nil, nil, err
	}
	link, err := c.signInLink(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	ended := make(chan error, 1)
	return link, ended, func() { ended <- nil }, nil
}

// desktopStartServe starts serve in this process.
func (c *cli) desktopStartServe(ctx *orpheus.Context) (string, <-chan error, func(), error) {
	l, err := c.serveListener()
	if err != nil {
		return "", nil, nil, err
	}
	run, cancel := context.WithCancel(ctx.Context())
	ready, served := make(chan string, 1), make(chan error, 1)
	go func() {
		defer closeQuietly(l)
		served <- c.serveOn(ctx, run, l, func(srv *serve.Server, addr string) { ready <- "http://" + localOf(addr) + srv.SignInPath() })
	}()
	select {
	case link := <-ready:
		return link, served, cancel, nil
	case err := <-served:
		cancel()
		return "", nil, nil, err
	}
}

// runWindow runs the app until its window closes (then serve is stopped)
// or serve ends (then the window closes); the first error of the two.
func runWindow(wa *application.App, served <-chan error, stop func()) error {
	ended, done := make(chan struct{}), make(chan struct{})
	var serr error
	go func() {
		defer close(done)
		select {
		case serr = <-served: // a restart or an import from the app, or an error
			wa.Quit()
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
