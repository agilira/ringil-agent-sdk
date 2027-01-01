// app.go: an app in the browser, served by the server itself
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agilira/ringil-agent-sdk/internal/atomicfile"
	"github.com/agilira/ringil-agent-sdk/internal/lockfile"
)

// Sign-in and sessions of the app.
const (
	sessionCookie = "ringil_session"
	codeLife      = 10 * time.Minute
	// sessionLife is how long a session lasts unused: each use carries it
	// on (renewed at most every renewEvery, the file written then).
	sessionLife = 7 * 24 * time.Hour
	renewEvery  = time.Hour
	// sessionMax bounds a session however much it is used: a cookie taken
	// does not live for ever by being used once a week.
	sessionMax  = 30 * 24 * time.Hour
	maxSessions = 64
	// maxSignOuts bounds the sign-outs the file keeps (each of a session
	// there was): a serve idle meanwhile, a session it holds signed out
	// elsewhere, would take it again only past that many sign-outs
	maxSignOuts = 256
	// sessionsFileMax is past any size the file reaches (some 50 KiB)
	sessionsFileMax = 256 << 10
	maxCodes        = 16
)

// appAuth holds the sign-in codes and the sessions they opened, by their
// hashes: a copy of the server's memory gives neither away.
type appAuth struct {
	mu       sync.Mutex
	codes    map[[32]byte]time.Time // until
	sessions map[[32]byte]session
	file     string // where the sessions are kept, "" for none
	// gone are the sessions signed out (here, or by another serve on the
	// same file), until they could no longer be good: written in the file
	// as such, so that a session left out of it (the file keeps the latest
	// maxSessions) is never taken for one signed out (audit 30/11)
	gone map[[32]byte]time.Time
	// floor: the sign-outs the file no longer keeps (past maxSignOuts)
	// were made before it; a session last used before, here and no longer
	// in the file, is taken for one of them: ended, never taken back (a
	// sign-in again, at worst)
	floor time.Time
	// inUse are the sessions of the request being let in, while it
	// follows the file: kept, whatever else comes in
	inUse [][32]byte
	// stamp is the file as this server last read or wrote it
	stamp os.FileInfo
	// clock is the server's (its now): the file is judged by the same time
	// as the requests.
	clock func() time.Time
}

// session is a session's end (carried on by use) and its sign-in (which
// bounds it to sessionMax).
type session struct {
	until, issued time.Time
	// used is its last use here (in memory only: until, written at most
	// every renewEvery, lags it by up to an hour)
	used time.Time
}

// last is when the session was last used, as far as this server knows:
// a session in use is the latest, whatever until has been written.
func (s session) last() time.Time {
	if from := s.until.Add(-sessionLife); from.After(s.used) {
		return from
	}
	return s.used
}

// renew carries a session used at now on: sessionLife from now, to
// sessionMax from its sign-in; at most every renewEvery, when the file is
// written. The caller holds mu.
func (a *appAuth) renew(h [32]byte, ses session, now time.Time) {
	if ses.until.Sub(now) >= sessionLife-renewEvery {
		return
	}
	was := ses.until
	ses.until = now.Add(sessionLife)
	if end := ses.issued.Add(sessionMax); ses.until.After(end) {
		ses.until = end
	}
	if ses.until.Equal(was) { // already at its cap: nothing to write
		return
	}
	a.sessions[h] = ses
	_ = a.save() // not kept: it ends a little sooner after a restart, nothing more
}

// good: the session is still on at now: sessionLife unused, sessionMax
// after its sign-in.
func (s session) good(now time.Time) bool {
	return now.Before(s.until) && now.Sub(s.issued) < sessionMax
}

func newAppAuth(file string, clock func() time.Time) *appAuth {
	a := &appAuth{clock: clock, codes: map[[32]byte]time.Time{}, sessions: map[[32]byte]session{}, file: file, gone: map[[32]byte]time.Time{}}
	a.load()
	return a
}

// savedSession is a session as its file keeps it.
type savedSession struct {
	Hash   string    `json:"hash"`
	Until  time.Time `json:"until"`
	Issued time.Time `json:"issued"`
	// Gone: signed out, Until being when it could no longer be good
	Gone bool `json:"gone,omitempty"`
}

// load reads the sessions kept, if any: a file private to the user,
// each session at most sessionLife ahead. A file that cannot be read
// signs everyone out, nothing more.
func (a *appAuth) load() {
	_ = a.sync(false, nil)
}

// latest is all with at most maxSessions in it, those used most lately.
func latest(all map[[32]byte]session) map[[32]byte]session {
	if len(all) <= maxSessions {
		return all
	}
	keys := slices.SortedFunc(maps.Keys(all), func(x, y [32]byte) int { return all[y].last().Compare(all[x].last()) })
	out := make(map[[32]byte]session, maxSessions)
	for _, h := range keys[:maxSessions] {
		out[h] = all[h]
	}
	return out
}

// sessionsFile is the file: its sessions still good, its sign-outs (until
// when they are heeded), its floor.
type sessionsFile struct {
	live  map[[32]byte]session
	gone  map[[32]byte]time.Time
	floor time.Time
	// none: there is no file of ours (not there, not trusted, not ours):
	// its lack of a session says nothing
	none bool
}

// savedFile is the file as it is written.
type savedFile struct {
	Sessions []savedSession `json:"sessions"`
	// SignedOutBefore is the floor
	SignedOutBefore time.Time `json:"signedOutBefore,omitzero"`
}

// kept is what the file holds. Nothing for a file not there, not private
// (another's to write: not trusted, written anew) or not ours (not JSON
// of ours, too big); any other error is said: a file not read is neither
// taken as seen nor written over.
func (a *appAuth) kept() (sessionsFile, error) {
	f := sessionsFile{live: map[[32]byte]session{}, gone: map[[32]byte]time.Time{}, none: true}
	data, err := readPrivateFile(a.file, sessionsFileMax)
	if err != nil {
		if untrusted(err) {
			return f, nil
		}
		return f, err
	}
	var saved savedFile
	if json.Unmarshal(data, &saved) != nil {
		return f, nil
	}
	f.none = false
	now := a.clock()
	if saved.SignedOutBefore.Before(now) {
		f.floor = saved.SignedOutBefore
	}
	for _, s := range saved.Sessions {
		if h, until, ok := s.ended(now); ok {
			f.gone[h] = until
		} else if h, ses, ok := s.read(now); ok {
			f.live[h] = ses
		}
	}
	for h := range f.gone {
		delete(f.live, h)
	}
	return f, nil
}

// errFileUntrusted: the file is not regular or may be written by someone
// else: it holds nothing, and is written anew. Distinct from
// os.ErrPermission so a real EACCES (e.g. mode 0000) fails closed.
var errFileUntrusted = errors.New("sessions file not trusted")

// untrusted: the file is not there, or not one to trust (another's to
// write, not a file, too big): it holds nothing, and is written anew.
func untrusted(err error) bool {
	// a folder not private is not one: an error, nothing read or written
	// there (a sign-out written where no serve reads it: audit 30/11)
	return os.IsNotExist(err) || errors.Is(err, errFileUntrusted) ||
		errors.Is(err, atomicfile.ErrNotRegular) // past any size ours reaches: not ours, written anew
}

// ended is a sign-out the file keeps, still to be heeded at now.
func (s savedSession) ended(now time.Time) ([32]byte, time.Time, bool) {
	var h [32]byte
	b, err := hex.DecodeString(s.Hash)
	if !s.Gone || err != nil || len(b) != 32 || !now.Before(s.Until) || s.Until.After(now.Add(sessionMax)) {
		return h, s.Until, false
	}
	copy(h[:], b)
	return h, s.Until, true
}

// read is a saved session still good at now; not one ended, nor one no
// sign-in made (planted, or from a clock gone wrong).
func (s savedSession) read(now time.Time) ([32]byte, session, bool) {
	var h [32]byte
	b, err := hex.DecodeString(s.Hash)
	ses := session{until: s.Until, issued: s.Issued}
	if s.Gone || err != nil || len(b) != 32 || !ses.good(now) || s.Until.After(now.Add(sessionLife)) || s.Issued.After(now) {
		return h, ses, false
	}
	copy(h[:], b)
	return h, ses, true
}

// save writes the sessions, when they are kept: those of the file (another
// serve's on the same folder) and this one's, less those signed out.
// The caller holds mu.
func (a *appAuth) save() error {
	return a.sync(true, nil)
}

// follow takes in what another serve on the same file wrote since this
// one last read or wrote it: its sign-outs end the sessions here at once
// (not at this server's next save, an hour away maybe), its sign-ins hold
// here too (audit 30/11). The caller holds mu.
func (a *appAuth) follow() error {
	if a.file == "" || !a.changed() {
		return nil
	}
	return a.sync(false, nil) // not read: tried again at the next request
}

// sync brings this server's sessions and the file's together, under the
// file's lock (several serves may share it): ending are signed out (their
// sign-out written when they are sessions, here or there: a cookie made
// up is not); the file's sign-outs end sessions here; its sessions hold
// here too, the latest maxSessions by their last use; one of before its
// floor no longer there is ended. With write, the file then holds the
// latest maxSessions of them all, the sign-outs and the floor. The caller
// holds mu.
func (a *appAuth) sync(write bool, ending [][32]byte) error {
	if a.file == "" {
		for _, h := range ending {
			delete(a.sessions, h)
		}
		return nil
	}
	a.endHere(ending) // here at once, whatever comes of the file
	return withFileLock(a.file, func() error {
		f, err := a.kept()
		if err != nil {
			return err
		}
		a.end(ending, f.live)
		a.signOuts(f)
		a.adopt(f)
		if write {
			a.prune(a.clock())
			all := maps.Clone(f.live)
			maps.Copy(all, a.sessions)
			data, err := json.Marshal(savedFile{Sessions: savedList(latest(all), a.gone), SignedOutBefore: a.floor})
			if err != nil {
				return err
			}
			if err := writePrivateFile(a.file, data); err != nil {
				return err
			}
		}
		a.stamp, _ = os.Stat(a.file)
		return nil
	})
}

// endHere signs out those of ending that are sessions here: ended at
// once, their sign-out kept (and written by the next sync that reaches
// the file), heeded as long as any serve could still take them. The
// caller holds mu.
func (a *appAuth) endHere(ending [][32]byte) {
	for _, h := range ending {
		if _, here := a.sessions[h]; here {
			a.gone[h] = a.clock().Add(sessionMax)
			delete(a.sessions, h)
		}
	}
}

// end signs out those of ending that are sessions of the file (another
// serve's): a cookie made up is not written. The caller holds mu.
func (a *appAuth) end(ending [][32]byte, live map[[32]byte]session) {
	for _, h := range ending {
		if _, there := live[h]; there {
			a.gone[h] = a.clock().Add(sessionMax)
		}
	}
}

// adopt takes the file's sessions in, and drops those signed out (from
// the file's too), and those last used before its floor it no longer has;
// the latest maxSessions by their last use stay, those in use now among
// them (audit 30/11). The caller holds mu.
func (a *appAuth) adopt(f sessionsFile) {
	for h := range a.gone {
		delete(f.live, h)
		delete(a.sessions, h)
	}
	a.belowFloor(f)
	for h, ses := range f.live {
		if mine, ok := a.sessions[h]; ok { // renewed elsewhere maybe: the later end; its last use here kept
			if ses.until.After(mine.until) {
				mine.until = ses.until
				a.sessions[h] = mine
			}
			continue
		}
		a.sessions[h] = ses
	}
	a.sessions = a.keepInUse(latest(a.sessions))
}

// belowFloor ends the sessions here the file no longer has, last used
// before its floor: taken for sign-outs it let go. One used since is not
// (a session signed out is not used again), but in use, only left out of
// the file's latest (audit 30/11). The caller holds mu.
func (a *appAuth) belowFloor(f sessionsFile) {
	if a.floor.IsZero() || f.none { // a.floor: the file's, and raised by this very sync's own (audit 30/11)
		return
	}
	for h, ses := range a.sessions {
		if _, there := f.live[h]; !there && !ses.last().After(a.floor) {
			delete(a.sessions, h)
		}
	}
}

// keepInUse is kept (the latest of a.sessions) with the sessions in use
// now in it, before any other. The caller holds mu.
func (a *appAuth) keepInUse(kept map[[32]byte]session) map[[32]byte]session {
	for _, h := range a.inUse {
		ses, ok := a.sessions[h]
		if _, in := kept[h]; !ok || in {
			continue
		}
		if len(kept) >= maxSessions {
			out := leastUsed(kept, a.inUse)
			if _, there := kept[out]; !there { // all in use: none more
				continue
			}
			delete(kept, out)
		}
		kept[h] = ses
	}
	return kept
}

// leastUsed is the session of all used longest ago, not one of keep.
func leastUsed(all map[[32]byte]session, keep [][32]byte) [32]byte {
	var oldest [32]byte
	var at time.Time
	for k, ses := range all {
		if !slices.Contains(keep, k) && (at.IsZero() || ses.last().Before(at)) {
			oldest, at = k, ses.last()
		}
	}
	return oldest
}

// changed: the file is not the one this server last read or wrote (another
// file in its place, or written since).
func (a *appAuth) changed() bool {
	now, err := os.Stat(a.file)
	if err != nil || a.stamp == nil {
		return err == nil || a.stamp != nil
	}
	return !os.SameFile(now, a.stamp) || !now.ModTime().Equal(a.stamp.ModTime()) || now.Size() != a.stamp.Size()
}

// fileLockWait is how long a serve waits for another's hold on the file.
var fileLockWait = 5 * time.Second

// withFileLock runs fn holding path's lock (path.lock beside it): the
// serves on one sessions file read and write it in turn, none writing
// over another's sign-out from what it read before (audit 30/11).
func withFileLock(path string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	dirInfo, err := root.Stat(".")
	if err != nil {
		return err
	}
	if err := lockfile.CheckPrivate(dirInfo); err != nil {
		return err
	}
	lock, err := lockfile.Open(root, filepath.Base(path)+".lock")
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), fileLockWait)
	defer cancel()
	if err := lockfile.Lock(ctx, lock); err != nil {
		return err
	}
	defer func() { _ = lockfile.Unlock(lock) }()
	return fn()
}

// signOuts sets this server's sign-outs: the file's and its own still to
// be heeded, the latest maxSignOuts; those let go raise the floor to when
// they were made. The caller holds mu.
func (a *appAuth) signOuts(f sessionsFile) {
	now := a.clock()
	gone := f.gone
	for h, until := range a.gone {
		if now.Before(until) && until.After(gone[h]) {
			gone[h] = until
		}
	}
	if f.floor.After(a.floor) {
		a.floor = f.floor
	}
	a.gone = gone
	if len(gone) <= maxSignOuts {
		return
	}
	keys := slices.SortedFunc(maps.Keys(gone), func(x, y [32]byte) int { return gone[y].Compare(gone[x]) })
	for _, h := range keys[maxSignOuts:] {
		if made := gone[h].Add(-sessionMax); made.After(a.floor) {
			a.floor = made
		}
		delete(gone, h)
	}
}

// savedList is the file's content: the sessions, then the sign-outs.
func savedList(live map[[32]byte]session, gone map[[32]byte]time.Time) []savedSession {
	list := make([]savedSession, 0, len(live)+len(gone))
	for h, ses := range live {
		list = append(list, savedSession{Hash: hex.EncodeToString(h[:]), Until: ses.until, Issued: ses.issued})
	}
	for h, until := range gone {
		list = append(list, savedSession{Hash: hex.EncodeToString(h[:]), Until: until, Gone: true})
	}
	return list
}

func secret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand does not fail
	return hex.EncodeToString(b)
}

// SignInPath is a path that signs a browser in to the app, once, within
// ten minutes: the host opens or prints it with its address
// ("http://127.0.0.1:8080" + path). "" when the server has no app.
func (s *Server) SignInPath() string {
	if s.cfg.App == nil {
		return ""
	}
	a := s.app
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prune(s.now())
	if len(a.codes) >= maxCodes {
		clear(a.codes) // an earlier link no longer works: ask a new one
	}
	_, path := a.newCode(s.now())
	return path
}

// newCode adds a sign-in code; the caller holds mu.
func (a *appAuth) newCode(now time.Time) ([32]byte, string) {
	code := secret()
	key := sha256.Sum256([]byte(code))
	a.codes[key] = now.Add(codeLife)
	return key, "/signin?code=" + code
}

// prune drops what has expired.
func (a *appAuth) prune(now time.Time) {
	for k, until := range a.codes {
		if now.After(until) {
			delete(a.codes, k)
		}
	}
	for k, ses := range a.sessions {
		if !ses.good(now) {
			delete(a.sessions, k)
		}
	}
}

// signIn turns a code into a session, once.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		failure(w, http.StatusMethodNotAllowed, fail("SERVE_METHOD", "sign-in uses GET"))
		return
	}
	a := s.app
	key := sha256.Sum256([]byte(r.URL.Query().Get("code")))
	now := s.now()
	a.mu.Lock()
	until, ok := a.codes[key]
	delete(a.codes, key)
	var token string
	var notKept error
	if ok && now.Before(until) {
		a.prune(now)
		if len(a.sessions) >= maxSessions {
			a.dropOldest()
		}
		token = secret()
		h := sha256.Sum256([]byte(token))
		a.sessions[h] = session{until: now.Add(sessionLife), issued: now, used: now}
		if notKept = a.save(); notKept != nil { // a session the file cannot keep would be refused at once: said (audit 30/11)
			delete(a.sessions, h)
		}
	}
	a.mu.Unlock()
	if notKept != nil {
		pageError(w, http.StatusInternalServerError, sessionsNotKeptPage, notKept)
		return
	}
	if token == "" { // a person followed it: a page, not JSON
		usedLink(w)
		return
	}
	if s.cfg.SignedIn != nil {
		go s.cfg.SignedIn(r.URL.Query().Get("code")) // a slow drive does not hold the browser up
	}
	// #nosec G124 -- loopback over plain HTTP, where Safari refuses a Secure cookie; HttpOnly, SameSite=Strict and the origin check (signedIn) guard it
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionMax / time.Second)})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// dropOldest ends the session that would expire first: the one used
// longest ago, since each use carries a session on (never the one in use,
// found 28/11: sixty-four sign-ins ended the session of the person at work).
func (a *appAuth) dropOldest() {
	delete(a.sessions, leastUsed(a.sessions, nil))
}

// endSessions signs out those of cookies that are sessions, here or in the
// file (another serve's), and writes it. The caller holds mu.
func (a *appAuth) endSessions(cookies []*http.Cookie) error {
	ending := make([][32]byte, 0, len(cookies))
	for _, c := range cookies {
		ending = append(ending, sha256.Sum256([]byte(c.Value)))
	}
	return a.sync(true, ending)
}

// signOut ends the browser's session.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	s.app.mu.Lock()
	err := s.app.endSessions(r.CookiesNamed(sessionCookie))
	s.app.mu.Unlock()
	if err != nil { // signed out here, but a restart would sign it in again: said, not hidden (audit 27/11)
		failure(w, http.StatusInternalServerError, fail("SERVE_SESSIONS", "signed out until the server restarts: its sessions file could not be written"))
		return
	}
	// #nosec G124 -- clears the cookie above, with its attributes
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// signedIn says whether r comes from the app's own page, and may use the
// API: a session, made by a sign-in link, on the person's own computer
// too. There the browser's word (Sec-Fetch-Site) is no proof: any program
// of any person on the machine writes it, and the API runs the agent as
// its owner (audit 30/11). The cookie alone is not enough: for a browser another port of the same
// address is the same site, so it gets the cookie too; the request must
// come from this very origin. Every cookie of the name is tried: a page on
// another port can set one of its own, which the browser sends first.
func (s *Server) signedIn(r *http.Request) bool {
	if s.cfg.App == nil {
		return false
	}
	if !sameOrigin(r) {
		return false
	}
	cookies := r.CookiesNamed(sessionCookie)
	if len(cookies) > 32 { // the browser's own bound is near: a page cannot push ours past it
		cookies = cookies[:32]
	}
	return s.app.anySession(cookies, s.now())
}

// anySession: one of cookies is a session still good at now (carried on
// by this use).
func (a *appAuth) anySession(cookies []*http.Cookie, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	hashes := make([][32]byte, 0, len(cookies))
	for _, c := range cookies {
		if c.Value != "" {
			hashes = append(hashes, sha256.Sum256([]byte(c.Value)))
		}
	}
	if a.followInUse(hashes) != nil { // the file changed, not read: a sign-out there may be missed (audit 30/11)
		return false
	}
	a.used(hashes, now)
	for _, h := range hashes {
		if ses, ok := a.sessions[h]; ok && ses.good(now) {
			a.renew(h, ses, now)
			return true
		}
	}
	return false
}

// used tells the sessions of hashes still good they are used at now. The
// caller holds mu.
func (a *appAuth) used(hashes [][32]byte, now time.Time) {
	for _, h := range hashes {
		if ses, ok := a.sessions[h]; ok && ses.good(now) {
			ses.used = now
			a.sessions[h] = ses
		}
	}
}

// followInUse follows the file, the sessions in use (hashes) kept whatever
// else comes in. The caller holds mu.
func (a *appAuth) followInUse(hashes [][32]byte) error {
	a.inUse = hashes
	defer func() { a.inUse = nil }()
	return a.follow()
}

// sameOrigin: the browser says the request comes from a page of this
// origin (scheme, host and port), by Sec-Fetch-Site or by Origin.
func sameOrigin(r *http.Request) bool {
	own := "http://" + r.Host
	origin := r.Header.Get("Origin")
	if origin != "" && subtle.ConstantTimeCompare([]byte(origin), []byte(own)) != 1 {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin":
		return true
	case "":
		return origin != "" // an older browser: its Origin is ours
	}
	return false
}

// appFiles serves the app's files; a path that is none of them is the
// app's own route, answered with its index.html.
func (s *Server) appFiles() http.Handler {
	files := http.FileServerFS(s.cfg.App)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			failure(w, http.StatusMethodNotAllowed, fail("SERVE_METHOD", "the app's files are read with GET"))
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		if info, err := fs.Stat(s.cfg.App, name); err != nil || (name != "." && info.IsDir()) {
			r = r.Clone(r.Context())
			r.URL.Path = "/" // the app's router takes it from there
			name = "."
		}
		h.Set("Cache-Control", appCache(name))
		if kind, ok := codeTypes[path.Ext(name)]; ok {
			h.Set("Content-Type", kind)
		}
		files.ServeHTTP(w, r)
	})
}

// hashedAsset is a file the app's build named by its content
// (assets/index-Bk7WjCEi.js): a new build gives it a new name.
var hashedAsset = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8,}\.[A-Za-z0-9]+$`)

// appCache is how long a browser may keep one of the app's files: one
// named by its content for good; the page and everything else is asked
// again each time (an update of the app is seen at the next load, never
// an old page with old code).
func appCache(name string) string {
	if hashedAsset.MatchString(name) {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
}

// readPrivateFile reads a file of the server's own, not through a link.
func readPrivateFile(path string, max int64) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	dirInfo, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	if err := lockfile.CheckPrivate(dirInfo); err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if err := lockfile.CheckPrivate(info); err != nil || !info.Mode().IsRegular() {
		return nil, errFileUntrusted // another's to write, or not a file: not ours to trust
	}
	return atomicfile.Read(root, name, max)
}

// writePrivateFile writes a file of the server's own whole, private to
// the user, in a private folder made if it is not there.
func writePrivateFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return atomicfile.Write(root, filepath.Base(path), data)
}

// usedLinkPage is what a used or expired sign-in link opens: what to do,
// in the app's colours, with nothing to load.
const usedLinkPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Ringil: sign-in link used</title><style>
:root{color-scheme:light dark;--bg:#f8faf9;--fg:#1d2522;--muted:#5b6762;--accent:#1f6b50}
@media (prefers-color-scheme:dark){:root{--bg:#171c1a;--fg:#e6ece9;--muted:#9aa8a2;--accent:#8fd9b6}}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.5 system-ui,sans-serif}
main{max-width:30rem;padding:2rem;text-align:center}h1{font-size:1.5rem;margin:0 0 .75rem}p{color:var(--muted);margin:.5rem 0}
code{font-size:.95em;color:var(--fg)}a{color:var(--accent);font-weight:600}
</style></head><body><main>` + usedLinkBody + `
</main></body></html>`

// usedLinkBody is what the used link's page says.
const usedLinkBody = `<h1>This sign-in link was used or has expired</h1>
<p>Each link opens Ringil once, within 10 minutes. If you are signed in already, <a href="/">open Ringil</a>.</p>
<p>Otherwise get a new link where Ringil runs: <code>ringil serve link</code></p>`

func usedLink(w http.ResponseWriter) {
	pageError(w, http.StatusForbidden, usedLinkPage, nil)
}

// sessionsNotKeptPage is what a sign-in link opens when the sessions'
// file cannot be used (%s: why): the sign-in would not hold.
var sessionsNotKeptPage = strings.Replace(strings.Replace(usedLinkPage,
	"<title>Ringil: sign-in link used</title>", "<title>Ringil: sign-in not kept</title>", 1),
	usedLinkBody, `<h1>Ringil cannot keep your sign-in</h1>
<p>%s</p>
<p>This link is used: once fixed, open Ringil again (its icon, or <code>ringil</code>) for a new one.</p>`, 1)

// notKeptWhy says why the sessions' file could not keep a sign-in.
func notKeptWhy(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "Another Ringil is holding its sessions file, and did not let it go."
	}
	return "The folder of its state must be yours alone and writable: " + err.Error()
}

// pageError writes page (with err in it, escaped, for its %s), in the
// sign-in pages' headers.
func pageError(w http.ResponseWriter, status int, page string, err error) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err != nil {
		page = strings.Replace(page, "%s", html.EscapeString(notKeptWhy(err)), 1)
	}
	_, _ = io.WriteString(w, page)
}

// signInNeeded tells the app's page that it signs in (always) and where a
// new link is asked: in a container, through docker exec.
func (s *Server) signInNeeded(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		failure(w, http.StatusMethodNotAllowed, fail("SERVE_METHOD", "GET only"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, map[string]bool{"needed": true, "container": s.cfg.Container})
}
