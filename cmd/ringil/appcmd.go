// appcmd.go: ringil, the app open and signed in, whatever is running
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/globals"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/procs"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// cmdApp is ringil with nothing after it: the app open in the browser and
// signed in. Our serve running on this machine is asked for a sign-in
// link; none, one is started in the background (it outlives the terminal,
// its log beside ringil's state) and asked when it answers. With no
// browser to open (a container, a server with no screen) the link is
// printed. Where the app is not installed (no serve.app), ringil is the
// terminal's chat, as before the app.
func (c *cli) cmdApp(ctx *orpheus.Context) error {
	icon := ctx.GetFlagBool("from-icon")
	if c.conf().Serve.App == "" {
		if icon { // the chat would have no terminal
			return errors.New(clierr.Usage, "the app is not installed here (serve.app in ringil.yaml)")
		}
		return c.cmdChat(ctx)
	}
	return c.openAppSignedIn(ctx, icon)
}

// desktop opens the app in a window of its own, with serve inside the
// process: set by the desktop build (desktop.go), nil in the CLI's.
var desktop func(c *cli, ctx *orpheus.Context) error

// appEntry is what ringil with nothing after it does: the desktop build's
// window (its setup is in the app), else the app in the browser after the
// terminal's setup. Chosen when it runs: the commands are made before a
// test sets window.
func (c *cli) appEntry() func(*orpheus.Context) error {
	return func(ctx *orpheus.Context) error {
		if c.window != nil {
			return c.fromIcon(c.withConfig(func(ctx *orpheus.Context) error { return c.window(c, ctx) }))(ctx)
		}
		return c.fromIcon(c.firstRun(c.withConfig(c.cmdApp)))(ctx)
	}
}

// fromIcon: started by the icon (--from-icon), what went wrong, from the
// configuration on, is shown where the person who clicked sees it.
func (c *cli) fromIcon(next func(*orpheus.Context) error) func(*orpheus.Context) error {
	return func(ctx *orpheus.Context) error {
		err := next(ctx)
		if err != nil && ctx.GetFlagBool("from-icon") {
			c.alert("Ringil did not open: " + describe(err))
		}
		return err
	}
}

// openAppSignedIn is cmdApp's work: our serve, a sign-in link, the browser.
// From an icon (icon) the link is never printed (a log would keep its
// code) nor shown: a terminal's ringil gives it.
func (c *cli) openAppSignedIn(ctx *orpheus.Context, icon bool) error {
	token, _, err := c.serveToken(ctx)
	if err != nil {
		return err
	}
	if err := c.ensureServe(ctx, token); err != nil {
		return err
	}
	link, err := c.signInLink(ctx)
	if err != nil {
		return err
	}
	if c.inContainer() || c.openSignIn(link, c.pageDir(ctx, token)) != nil {
		if icon {
			c.alert("Ringil could not open the browser: run ringil in a terminal, it prints a link to open.")
			return nil
		}
		return c.line(link + "  (opens the app once, within 10 minutes)")
	}
	if icon {
		return nil
	}
	// the terminal is the person's own: the link there too, for a browser
	// that did not read the page (a snap one outside home, an editor that
	// took the .html)
	return c.line("Ringil is open in the browser; if it did not appear: " + link + "  (once, within 10 minutes)")
}

// pageDir is where the sign-in page goes: serve's working directory, as
// serve says (to its token: our serve, proved), else ringil's own (where
// openSignIn goes too when serve's is not private).
func (c *cli) pageDir(ctx *orpheus.Context, token string) string {
	addr := localOf(c.serveListen())
	if req, err := http.NewRequestWithContext(ctx.Context(), http.MethodGet, "http://"+addr+"/v1/settings/workdir", nil); err == nil {
		req.Header.Set("Authorization", "Bearer "+token)
		if resp, err := localHTTP.Do(req); err == nil { // #nosec G704 -- our serve on this machine's loopback, proved
			defer closeQuietly(resp.Body)
			var out workdirIO
			if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out) == nil && filepath.IsAbs(out.Dir) {
				return out.Dir
			}
		}
	}
	dir, _ := c.stateDir()
	return dir
}

// ensureServe: our serve answers on its port, started in the background
// when nothing does (never in a container, never over another program).
func (c *cli) ensureServe(ctx *orpheus.Context, token string) error {
	addr := localOf(c.serveListen())
	given := globals.Given(ctx)
	switch state := ourServe(ctx.Context(), addr, token); state {
	case serveOurs:
		if len(given) > 0 {
			c.note("Ringil is already running with the settings it started with: for " + strings.Join(given, " ") + ", stop it (end its process) and run ringil again")
		}
		return nil
	case serveStarting:
		return waitServe(ctx.Context(), addr, token, nil, "")
	case serveOther, serveOld:
		return portTaken(addr, state)
	}
	if c.inContainer() {
		return errors.New(clierr.Usage, "no serve answers on "+addr+": in a container start it with ringil serve")
	}
	start := c.serveStarter
	if start == nil {
		start = c.startServe
	}
	return start(ctx.Context(), addr, token, given)
}

// portTaken says what holds serve's port, other than our serve.
func portTaken(addr string, state int) error {
	if state == serveOld {
		return errors.New(clierr.Usage, "the Ringil running on "+addr+" is an earlier version: stop it (Ctrl-C where it runs, or end the process) and run ringil again")
	}
	return errors.New(clierr.Usage, "something else answers on "+addr+" (another program, or another Ringil with its own token): stop it, or give serve another port (serve.listen in ringil.yaml)")
}

// What answers on serve's port.
const (
	serveNone     = iota // nothing listens, or a serve closing
	serveOurs            // our serve: it proved it holds the token
	serveStarting        // something listens and does not answer yet: a serve starting
	serveOld             // a serve of an earlier version: healthy, no proof
	serveOther           // another program, or a serve with another token
)

// localHTTP talks to serve on this machine's loopback: bounded, and
// never follows a redirect (a program on the port cannot send the
// request elsewhere).
var localHTTP = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// ourServe tells our serve from whatever else answers on addr, before the
// token is sent anywhere: serve proves it holds the token (an HMAC of a
// fresh nonce, serve.Proof); the token itself never leaves.
func ourServe(parent context.Context, addr, token string) int {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return serveOther // no nonce, no proof: trust nothing
	}
	n := hex.EncodeToString(nonce)
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/health?proof="+n, nil)
	if err != nil {
		return serveOther
	}
	resp, err := localHTTP.Do(req) // #nosec G704 -- this machine's loopback
	if err != nil {
		return listening(parent, addr)
	}
	defer closeQuietly(resp.Body)
	var out health
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out) != nil {
		return serveOther
	}
	return out.judge(resp.StatusCode, serve.Proof(token, n, addr))
}

// health is what /health answered.
type health struct {
	Status, Proof string
}

// judge is what answered, by its status and its proof against want.
func (h health) judge(code int, want string) int {
	switch {
	case code == http.StatusServiceUnavailable && h.Status == "closing":
		return serveNone // ours or not, it is going: ask again
	case code == http.StatusOK && hmac.Equal([]byte(h.Proof), []byte(want)):
		return serveOurs
	case code == http.StatusOK && h.Status == "ok" && h.Proof == "":
		return serveOld // still: the token is not sent to it
	}
	return serveOther
}

// listening: something holds addr (a serve starting, before it answers),
// or nothing does.
func listening(ctx context.Context, addr string) int {
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return serveNone
	}
	closeQuietly(conn)
	return serveStarting
}

// serveStart bounds how long a serve starting has to answer.
const serveStart = 60 * time.Second

// startServe starts ringil serve in the background, with the global flags
// given (its configuration, its env file), and waits until our serve
// answers on addr. Its output goes to serve.log in ringil's own
// directory; a serve that stops before it answers says why from there.
func (c *cli) startServe(ctx context.Context, addr, token string, given []string) error {
	exe, err := os.Executable()
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot find ringil's own program to start serve")
	}
	log, logPath, err := c.serveLog()
	if err != nil {
		return err
	}
	defer closeQuietly(log)
	cmd := exec.Command(exe, append(given, "serve", "--no-browser")...) // #nosec G204 -- ringil itself, with the flags it was given
	cmd.Stdout, cmd.Stderr = log, log
	cmd, err = procs.StartDetached(cmd)
	if err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot start serve")
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	c.note("starting Ringil in the background (its log: " + logPath + ")")
	return waitServe(ctx, addr, token, exited, logPath)
}

// logCap is serve.log's size past which a start keeps it as serve.log.1.
const logCap = 5 << 20

// serveLog is serve.log in ringil's own directory, opened to append; one
// past logCap is kept as serve.log.1 and a new one begun.
func (c *cli) serveLog() (*os.File, string, error) {
	dir, err := c.stateDir()
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", errors.Wrap(err, clierr.Usage, "cannot make "+dir)
	}
	path := filepath.Join(dir, "serve.log")
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() > logCap {
		_ = os.Rename(path, path+".1") // the older one, replaced
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600) // #nosec G304 -- ringil's own directory
	if err != nil {
		return nil, "", errors.Wrap(err, clierr.Usage, "cannot write "+path)
	}
	return f, path, nil
}

// waitServe waits until our serve answers on addr, at most serveStart.
// The one started (exited, nil when none was) stopping first is no
// failure while the port is held by a serve still starting: two ringil
// at once, the other's serve won it.
func waitServe(ctx context.Context, addr, token string, exited <-chan struct{}, logPath string) error {
	deadline := time.Now().Add(serveStart)
	gone := false
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			gone, exited = true, nil // a nil channel is never ready again
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if done, err := waitOver(ourServe(ctx, addr, token), gone, addr, logPath); done {
			return err
		}
	}
	if logPath == "" {
		return errors.New(clierr.Usage, "the serve on "+addr+" did not answer within a minute")
	}
	return errors.New(clierr.Usage, "serve did not answer on "+addr+" within a minute: see "+logPath)
}

// waitOver: the wait is over, ours answering (nil) or a failure; gone, the
// serve started here stopped.
func waitOver(state int, gone bool, addr, logPath string) (bool, error) {
	switch {
	case state == serveOurs:
		return true, nil
	case state == serveOther || state == serveOld:
		return true, portTaken(addr, state)
	case gone && state == serveNone:
		return true, errors.New(clierr.Usage, "serve stopped before it answered: "+lastLines(logPath, 5))
	}
	return false, nil
}

// lastLines is the end of a log, n lines at most, for an error.
func lastLines(path string, n int) string {
	b, err := os.ReadFile(path) // #nosec G304 -- ringil's own log
	if err != nil {
		return "see " + path
	}
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return string(bytes.Join(lines, []byte(" / ")))
}
