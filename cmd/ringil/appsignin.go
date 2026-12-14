// appsignin.go: signing in to a subscription from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/agilira/orpheus"

	"github.com/agilira/ringil-agent-sdk/provider/chatgpt"
)

// The sign-in API, for ChatGPT, mounted with the providers:
//
//	POST   /v1/settings/providers/chatgpt/signin   start one: the page to open (and, in a container, the code to type)
//	GET    /v1/settings/providers/chatgpt/signin   how it goes: pending, done or failed
//	POST   /v1/settings/providers/chatgpt/signout  revoke it at OpenAI and forget it here
//
// On one's own computer the page comes back to this machine's loopback;
// in a container, where no browser can, the user types a code instead.
func (c *cli) mountSignIn(octx *orpheus.Context, mount func(string, http.HandlerFunc)) {
	mount("POST /v1/settings/providers/chatgpt/signin", c.startSignIn(octx))
	mount("GET /v1/settings/providers/chatgpt/signin", c.signInState)
	mount("POST /v1/settings/providers/chatgpt/signout", c.signOut(octx))
}

// SignIn is a sign-in as the app follows it.
type SignIn struct {
	// State: "" none started, pending, done, failed.
	State string `json:"state"`
	URL   string `json:"url,omitzero"`
	Code  string `json:"code,omitzero"`
	Error string `json:"error,omitzero"`
}

// signInFlow is serve's sign-in under way: one at a time, ended with
// serve (stop), and serve's own (14/12: a process-wide one outlived its
// serve and wrote in its folder after).
type signInFlow struct {
	mu     sync.Mutex
	now    SignIn
	cancel context.CancelFunc
	wg     sync.WaitGroup
	closed bool // serve stopping: no sign-in begins (open again: serve's start)
}

func (f *signInFlow) get() SignIn {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *signInFlow) set(change func(*SignIn)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.now)
}

func (f *signInFlow) begin() (SignIn, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.now.State == "pending" {
		return f.now, false
	}
	f.now = SignIn{State: "pending"}
	return f.now, true
}

// run does work in the background, within signInTime, until stop; false,
// none begun: serve is stopping (audit 14/12: a sign-in asked as it
// stopped began after, and nothing ended it).
func (f *signInFlow) run(work func(ctx context.Context)) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), signInTime)
	f.cancel = cancel
	f.wg.Add(1) // under the lock: never after stop's Wait began
	go func() {
		defer f.wg.Done()
		defer cancel()
		work(ctx)
	}()
	return true
}

// stop ends the sign-in under way, if any, waits for it, and lets none
// begin until open.
func (f *signInFlow) stop() {
	f.mu.Lock()
	f.closed = true
	cancel := f.cancel
	f.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	f.wg.Wait()
}

// open lets sign-ins begin: serve starting (again, after an import).
func (f *signInFlow) open() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = false
}

// signInTime bounds a sign-in: the code lasts 15 minutes.
const signInTime = 15 * time.Minute

func (c *cli) startSignIn(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cur, ok := c.gptFlow.begin(); !ok {
			writeJSON(w, http.StatusOK, cur)
			return
		}
		s, ok := c.signInSession(w, r, octx)
		if !ok {
			c.gptFlow.set(func(n *SignIn) { *n = SignIn{} })
			return
		}
		shown := make(chan struct{}, 1)
		login := chatgpt.Login{Issuer: c.chatgptIssuer, Port: c.chatgptPort, Show: func(p chatgpt.Prompt) error {
			c.gptFlow.set(func(n *SignIn) { n.URL, n.Code = p.URL, p.Code })
			select {
			case shown <- struct{}{}:
			default:
			}
			return nil
		}}
		signIn := login.Browser
		if c.inContainer() {
			signIn = login.Device
		}
		// it outlives the request that starts it (the user signs in in
		// another tab), never serve: signInTime and stop bound it
		if !c.gptFlow.run(func(ctx context.Context) { c.signIn(ctx, s, signIn) }) {
			c.gptFlow.set(func(n *SignIn) { *n = SignIn{} })
			fail(w, http.StatusServiceUnavailable, "SETTINGS_STOPPING", "Ringil is stopping: sign in once it is back")
			return
		}
		select {
		case <-shown:
		case <-time.After(20 * time.Second):
		case <-r.Context().Done():
		}
		writeJSON(w, http.StatusOK, c.gptFlow.get())
	}
}

// signInSession is the session a sign-in from the app is kept in, with
// the secrets store it needs set up as for a first key; a failure is
// written to w.
func (c *cli) signInSession(w http.ResponseWriter, r *http.Request, octx *orpheus.Context) (*chatgpt.Session, bool) {
	base, err := c.baseResolver(octx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
		return nil, false
	}
	if _, ok := c.readyStore(w, r, base); !ok {
		return nil, false
	}
	if c.conf().Secrets.Store == "" { // set up, but the configuration is not in force yet (busy past settleWait)
		fail(w, http.StatusConflict, "SETTINGS_NOT_APPLIED", "the secrets store is saved in ringil.yaml, but not in force yet: try again")
		return nil, false
	}
	s, err := c.chatgptSession(base)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_SECRETS", describe(err))
		return nil, false
	}
	return s, true
}

// signIn waits for the user to sign in, and keeps the sign-in.
func (c *cli) signIn(ctx context.Context, s *chatgpt.Session, signIn func(context.Context) (chatgpt.Tokens, error)) {
	tok, err := signIn(ctx)
	if err == nil {
		err = s.Save(ctx, tok)
	}
	c.gptFlow.set(func(n *SignIn) {
		if err != nil {
			*n = SignIn{State: "failed", Error: describe(err)}
			return
		}
		*n = SignIn{State: "done"}
	})
}

func (c *cli) signInState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, c.gptFlow.get())
}

func (c *cli) signOut(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base, err := c.baseResolver(octx)
		if err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_SECRETS", describe(err))
			return
		}
		s, err := c.chatgptSession(base)
		if err != nil {
			fail(w, http.StatusBadRequest, "SETTINGS_SECRETS", describe(err))
			return
		}
		if _, err := s.Logout(r.Context()); err != nil {
			fail(w, http.StatusBadGateway, "SETTINGS_PROVIDER", describe(err))
			return
		}
		c.gptFlow.set(func(n *SignIn) { *n = SignIn{} })
		w.WriteHeader(http.StatusNoContent)
	}
}
