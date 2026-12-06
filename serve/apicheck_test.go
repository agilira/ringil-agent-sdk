// apicheck_test.go: what the app's reference found uneven, 27/11
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// A session kept in its file outlives the server: a restart does not
// sign the browser out.
func TestSessionsOutliveARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state", "app-sessions.json")
	cfg := Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS, Sessions: file, Container: true}
	a := newAPI(t, cfg)
	cookie := a.signedIn()
	b := newAPI(t, cfg) // the server started again
	if resp := b.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusOK {
		t.Fatalf("after a restart: %d %s", resp.StatusCode, body(resp))
	}
	if resp := b.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatal("sign out")
	}
	c := newAPI(t, cfg)
	if resp := c.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("signed out, then a restart: %d", resp.StatusCode)
	}
}

// The app's page without a session gets one answer, 401 signed out,
// whatever the method.
func TestSignedOutIsOneAnswer(t *testing.T) {
	a := appAPI(t)
	for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
		resp := a.raw(method, "/v1/conversations", "Origin", a.url, "Sec-Fetch-Site", "same-origin")
		if b := body(resp); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(b, string(ErrSignedOut)) {
			t.Errorf("%s: %d %s", method, resp.StatusCode, b)
		}
	}
	if resp := a.raw("POST", "/v1/runs", "Origin", "https://evil.example.com", "Sec-Fetch-Site", "cross-site"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("another page: %d", resp.StatusCode)
	}
}

// What no route answers under /v1 is JSON; a bad conversation ID says why.
func TestErrorsSayWhy(t *testing.T) {
	a := storedAPI(t)
	code, out := a.do("GET", "/v1/no-such-thing", "")
	if code != http.StatusNotFound || !strings.Contains(out, `"error"`) {
		t.Fatalf("%d %s", code, out)
	}
	code, out = a.do("GET", "/v1/conversations/bad%20id/messages", "")
	if code != http.StatusBadRequest || !strings.Contains(out, "session ID must be") {
		t.Fatalf("%d %s", code, out)
	}
}

// The host refuses a run on a project it has not, at once.
func TestCheckProject(t *testing.T) {
	cfg := Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})},
		CheckProject: func(_ context.Context, p string) error {
			if p != "q1" {
				return errors.New("PROJECT", "no project "+p).WithUserMessage("no project " + p)
			}
			return nil
		}}
	a := newAPI(t, cfg)
	if _, err := a.srv.StartFrom(Request{Profile: "default", Project: "nope", Input: agent.UserText("x")}); status(err) != http.StatusBadRequest || !strings.Contains(userMessage(err), "no project nope") {
		t.Fatalf("%v", err)
	}
	if _, err := a.srv.StartFrom(Request{Profile: "default", Project: "q1", Input: agent.UserText("x")}); err != nil {
		t.Fatal(err)
	}
}

// A model event names the model that answered.
func TestWireNamesTheModel(t *testing.T) {
	if w := wire(agent.Event{Kind: agent.EventModel, Model: "nemotron"}); w.Model != "nemotron" {
		t.Fatalf("%+v", w)
	}
}

// A follow-up run on a conversation whose project is later rejected
// is refused at once, even when the request omits the project.
func TestCheckProjectFollowUp(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	allow := true
	cfg := Config{
		Store:    store,
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})},
		CheckProject: func(_ context.Context, p string) error {
			if !allow {
				return errors.New("PROJECT", "archived "+p).WithUserMessage("archived " + p)
			}
			return nil
		},
	}
	a := newAPI(t, cfg)
	snap, err := a.srv.StartFrom(Request{Profile: "default", Conversation: "c1", Project: "q1", Input: agent.UserText("hi")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.srv.Wait(context.Background(), snap.ID); err != nil {
		t.Fatal(err)
	}
	allow = false
	if _, err := a.srv.StartFrom(Request{Profile: "default", Conversation: "c1", Input: agent.UserText("again")}); status(err) != http.StatusBadRequest || !strings.Contains(userMessage(err), "archived q1") {
		t.Fatalf("follow-up not refused: %v", err)
	}
}

// Sessions kept in a folder open to other users are refused at restart.
func TestSessionsRefuseOpenDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	dir := filepath.Join(t.TempDir(), "state")
	file := filepath.Join(dir, "app-sessions.json")
	cfg := Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS, Sessions: file, Container: true}
	a := newAPI(t, cfg)
	cookie := a.signedIn()
	if err := os.Chmod(dir, 0o777); err != nil { // #nosec G302 -- intentional test for open-directory refusal
		t.Fatal(err)
	}
	b := newAPI(t, cfg)
	if resp := b.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("loaded session from open dir: %d", resp.StatusCode)
	}
}

func sessionsCfg(t *testing.T, file string) Config {
	return Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS, Sessions: file, Container: true}
}

func (a *api) withCookie(cookie string) int {
	a.t.Helper()
	return a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin").StatusCode
}

// Two servers on one sessions file: a sign-out on one is not undone by a
// sign-in on the other.
func TestSessionsOfTwoServers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s", "app-sessions.json")
	a, b := newAPI(t, sessionsCfg(t, file)), newAPI(t, sessionsCfg(t, file))
	c1 := a.signedIn()
	b2 := newAPI(t, sessionsCfg(t, file)) // sees c1 at its start
	if resp := b2.raw("POST", "/v1/signout", "Cookie", c1, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatal("sign out")
	}
	_ = a.signedIn() // a writes the file again
	_ = b
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(c1); code != http.StatusUnauthorized {
		t.Fatalf("a session signed out came back: %d", code)
	}
}

// A sign-out that cannot be kept is said.
func TestSignOutNotKeptIsSaid(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folder modes")
	}
	dir := filepath.Join(t.TempDir(), "s")
	a := newAPI(t, sessionsCfg(t, filepath.Join(dir, "app-sessions.json")))
	cookie := a.signedIn()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Skip("no modes")
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	if resp := a.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("a sign-out not kept answered %d", resp.StatusCode)
	}
	if code := a.withCookie(cookie); code != http.StatusUnauthorized { // the file not reached: signed out here all the same
		t.Fatalf("a sign-out not kept, still in here: %d", code)
	}
}

// A session no sign-in made (too far ahead), or a file others may write,
// gives no access; the same session in a file of ours does.
func TestSessionsFileTrusted(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app-sessions.json")
	token := strings.Repeat("ab", 32)
	h := sha256.Sum256([]byte(token))
	far := `{"sessions":[{"hash":"` + hex.EncodeToString(h[:]) + `","until":"2126-01-01T00:00:00Z","issued":"` + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) + `"}]}`
	if err := os.WriteFile(file, []byte(far), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(sessionCookie + "=" + token); code != http.StatusUnauthorized {
		t.Fatalf("a session 100 years ahead: %d", code)
	}
	near := `{"sessions":[{"hash":"` + hex.EncodeToString(h[:]) + `","until":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `","issued":"` + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) + `"}]}`
	if err := os.WriteFile(file, []byte(near), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(sessionCookie + "=" + token); code != http.StatusOK { // the same, in a file of ours: read
		t.Fatalf("a session of a private file: %d", code)
	}
	if runtime.GOOS == "windows" {
		return
	}
	_ = os.Chmod(file, 0o646)
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(sessionCookie + "=" + token); code != http.StatusUnauthorized {
		t.Fatalf("a file others may write: %d", code)
	}
}

// The token's holder gets in whatever Sec-Fetch-Site says; a wrong method
// is a JSON 405 with Allow; a host may mount /v1/ itself.
func TestTokenMethodsAndMounts(t *testing.T) {
	a := appAPI(t)
	if code, out := a.do("GET", "/v1/profiles", "", "Sec-Fetch-Site", "same-origin"); code != http.StatusOK {
		t.Fatalf("the token with Sec-Fetch-Site: %d %s", code, out)
	}
	resp := a.raw("POST", "/v1/profiles", "Authorization", "Bearer "+token)
	if b := body(resp); resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") == "" || !strings.Contains(b, `"error"`) {
		t.Fatalf("%d %q %s", resp.StatusCode, resp.Header.Get("Allow"), b)
	}
	b := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}})
	b.srv.Mount("/v1/", http.NotFoundHandler())
	_ = b.srv.Handler() // no panic
}

// The sessions file holds at most maxSessions, the latest: it does not
// grow with every sign-in, and a restart keeps the newest session, never
// a random 64 of them (found 30/11: 108 in the file, the person's own
// left out after a restart).
func TestSessionsFileBounded(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	now := time.Now()
	var list []savedSession
	for i := range 2 * maxSessions {
		h := sha256.Sum256([]byte{byte(i), byte(i >> 8)})
		list = append(list, savedSession{Hash: hex.EncodeToString(h[:]), Until: now.Add(time.Hour), Issued: now.Add(-time.Hour)})
	}
	data, _ := json.Marshal(savedFile{Sessions: list})
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cookie := newAPI(t, sessionsCfg(t, file)).signedIn()
	for range 8 {
		if code := newAPI(t, sessionsCfg(t, file)).withCookie(cookie); code != http.StatusOK {
			t.Fatalf("the newest session after a restart: %d", code)
		}
	}
	data, _ = os.ReadFile(file)
	var saved savedFile
	if err := json.Unmarshal(data, &saved); err != nil || len(saved.Sessions) != maxSessions { // the file read: full
		t.Fatalf("%d sessions in the file: %v", len(saved.Sessions), err)
	}
	h := sha256.Sum256([]byte(strings.TrimPrefix(cookie, sessionCookie+"=")))
	if !slices.ContainsFunc(saved.Sessions, func(s savedSession) bool { return s.Hash == hex.EncodeToString(h[:]) }) {
		t.Fatal("the newest session left out of the file")
	}
}

// A session another serve left out of the file (it keeps the latest
// maxSessions) is not signed out: only a sign-out is (audit 30/11).
func TestSessionsTrimmedByAnotherServe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	mine := a.signedIn()
	b := newAPI(t, sessionsCfg(t, file))
	for range maxSessions + 1 { // b's sign-ins push a's out of the file
		_ = b.signedIn()
	}
	if code := a.withCookie(mine); code != http.StatusOK { // in use
		t.Fatal(code)
	}
	_ = a.signedIn() // a writes the file again
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatalf("a session trimmed by another serve ended: %d", code)
	}
	// signed out: the sign-out is written, for every serve
	if resp := a.raw("POST", "/v1/signout", "Cookie", mine, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatal("sign out")
	}
	h := sha256.Sum256([]byte(strings.TrimPrefix(mine, sessionCookie+"=")))
	data, _ := os.ReadFile(file)
	var saved savedFile
	if err := json.Unmarshal(data, &saved); err != nil || len(saved.Sessions) > maxSessions+1 { // the latest sessions, and the one sign-out
		t.Fatalf("%d in the file: %v", len(saved.Sessions), err)
	}
	if !slices.ContainsFunc(saved.Sessions, func(s savedSession) bool { return s.Gone && s.Hash == hex.EncodeToString(h[:]) }) {
		t.Fatal("the sign-out of a session out of the file was not written")
	}
}

// A sign-out on one serve holds at once on another on the same file, and
// a sign-in too: neither waits for the other's next write (audit 30/11).
func TestSessionsFollowAnotherServe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	mine := a.signedIn()
	b := newAPI(t, sessionsCfg(t, file))
	if code := a.withCookie(b.signedIn()); code != http.StatusOK {
		t.Fatalf("signed in on another serve: %d", code)
	}
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatal(code)
	}
	if resp := b.raw("POST", "/v1/signout", "Cookie", mine, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatal("sign out")
	}
	if code := a.withCookie(mine); code != http.StatusUnauthorized {
		t.Fatalf("signed out on another serve, still in here: %d", code)
	}
}

// The serves on one file write it in turn: one waits for the other's lock.
func TestSessionsFileLocked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	auth := newAppAuth(file, time.Now)
	held := make(chan struct{})
	release := make(chan struct{})
	go func() {
		_ = withFileLock(file, func() error { close(held); <-release; return nil })
	}()
	<-held
	done := make(chan error, 1)
	go func() {
		auth.mu.Lock()
		defer auth.mu.Unlock()
		done <- auth.save()
	}()
	select {
	case err := <-done:
		t.Fatalf("saved while another held the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// The session in use here outlasts another serve's sign-ins, however many
// came after this one last wrote the file; and a sign-in there holds here
// even when this one writes the file first (audit 30/11).
func TestSessionsInUseOutlastAnotherServe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	mine := a.signedIn()
	b := newAPI(t, sessionsCfg(t, file))
	for range maxSessions {
		_ = b.signedIn()
	}
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatalf("the session in use, after another serve's sign-ins: %d", code)
	}
	_ = a.signedIn()
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatalf("the session in use, after a write here: %d", code)
	}
	theirs := b.signedIn()
	_ = a.signedIn() // a writes before it is asked for theirs
	if code := a.withCookie(theirs); code != http.StatusOK {
		t.Fatalf("a sign-in on another serve: %d", code)
	}
}

// A session used only on another serve, renewed there, holds here too:
// the later end of the two wins (audit 30/11).
func TestSessionsRenewedOnAnotherServe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	b := newAPI(t, sessionsCfg(t, file))
	cookie := a.signedIn()
	start := time.Now()
	for day := 1; day <= 8; day++ {
		at := start.Add(time.Duration(day) * 24 * time.Hour)
		b.srv.now = func() time.Time { return at }
		if code := b.withCookie(cookie); code != http.StatusOK {
			t.Fatalf("on b, day %d: %d", day, code)
		}
	}
	at := start.Add(8*24*time.Hour + time.Minute)
	a.srv.now = func() time.Time { return at }
	if code := a.withCookie(cookie); code != http.StatusOK {
		t.Fatalf("on a, renewed on b: %d", code)
	}
}

// A file past any size of ours is taken for none and written anew: a
// sign-out holds, and sign-ins are kept again, not a block for good
// (audit 30/11). A file not reached: TestSignOutNotKeptIsSaid.
func TestSessionsFileUnreadable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	cookie := a.signedIn()
	if err := os.WriteFile(file, []byte("["+strings.Repeat(" ", sessionsFileMax+1)+"]"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = a.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin")
	if code := a.withCookie(cookie); code != http.StatusUnauthorized {
		t.Fatalf("signed out, still in: %d", code)
	}
	again := newAPI(t, sessionsCfg(t, file)).signedIn()
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(again); code != http.StatusOK {
		t.Fatalf("sign-ins kept no more: %d", code)
	}
}

// Past maxSignOuts sign-outs on one serve, the oldest let go, a session
// signed out there is not taken back by a serve idle meanwhile, nor by
// one started after: the floor ends it; a session of after holds.
func TestSessionsSignOutsPastTheBound(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	b := newAPI(t, sessionsCfg(t, file))
	first := b.signedIn()
	a := newAPI(t, sessionsCfg(t, file)) // holds first, then idle
	if code := a.withCookie(first); code != http.StatusOK {
		t.Fatal(code)
	}
	signOut := func(cookie string) {
		t.Helper()
		if resp := b.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out: %d", resp.StatusCode)
		}
	}
	signOut(first)
	for range maxSignOuts {
		signOut(b.signedIn())
	}
	later := b.signedIn()
	if code := a.withCookie(first); code != http.StatusUnauthorized {
		t.Fatalf("signed out, its sign-out let go, back on an idle serve: %d", code)
	}
	_ = a.signedIn()
	if code := newAPI(t, sessionsCfg(t, file)).withCookie(first); code != http.StatusUnauthorized {
		t.Fatalf("and after a restart: %d", code)
	}
	if code := a.withCookie(later); code != http.StatusOK {
		t.Fatalf("a session of after the floor: %d", code)
	}
}

// The floor does not end a session in use here that the file only left
// out of its latest (another serve's sign-ins): used after the floor, it
// is not one of the sign-outs let go (audit 30/11).
func TestSessionsFloorSparesTheOneInUse(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	mine := a.signedIn()
	b := newAPI(t, sessionsCfg(t, file))
	for range maxSignOuts + 1 { // the floor past mine's sign-in
		if resp := b.raw("POST", "/v1/signout", "Cookie", b.signedIn(), "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
			t.Fatal("sign out")
		}
	}
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatal(code)
	}
	for range maxSessions + 1 { // mine out of the file's latest
		_ = b.signedIn()
	}
	if code := a.withCookie(mine); code != http.StatusOK {
		t.Fatalf("in use, ended by the floor: %d", code)
	}
}

// A sign-out this serve lets go itself (its own, not yet written, past the
// file's maxSignOuts) raises the floor at once: the session signed out
// that it still holds is ended, not written back as live (audit 30/11).
func TestSessionsOwnSignOutRaisesTheFloor(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	now := time.Now()
	signedOut := sha256.Sum256([]byte("signed out elsewhere"))
	list := []savedSession{{Hash: hex.EncodeToString(signedOut[:]), Until: now.Add(-time.Hour).Add(sessionMax), Gone: true}}
	for i := range maxSignOuts - 1 {
		h := sha256.Sum256([]byte{byte(i), byte(i >> 8)})
		list = append(list, savedSession{Hash: hex.EncodeToString(h[:]), Until: now.Add(-time.Minute).Add(sessionMax), Gone: true})
	}
	data, _ := json.Marshal(savedFile{Sessions: list})
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	a := newAppAuth("", time.Now)
	a.file = file // as a serve that has held it since before its sign-out
	a.sessions[signedOut] = session{until: now.Add(-2 * time.Hour).Add(sessionLife), issued: now.Add(-3 * time.Hour), used: now.Add(-90 * time.Minute)}
	a.gone[sha256.Sum256([]byte("its own"))] = now.Add(sessionMax) // a sign-out of its own, not written yet
	a.mu.Lock()
	err := a.sync(true, nil)
	_, held := a.sessions[signedOut]
	a.mu.Unlock()
	if err != nil || held {
		t.Fatalf("held after its sign-out was let go: %v %v", held, err)
	}
	data, _ = os.ReadFile(file)
	var saved savedFile
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(saved.Sessions, func(s savedSession) bool { return !s.Gone && s.Hash == hex.EncodeToString(signedOut[:]) }) {
		t.Fatal("written back as live")
	}
}

// A file changed and not read (its lock held past the wait) lets no one
// in: a sign-out there may be in it (audit 30/11).
func TestSessionsFileNotReadLetsNoOneIn(t *testing.T) {
	was := fileLockWait
	fileLockWait = 50 * time.Millisecond
	defer func() { fileLockWait = was }()
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	b := newAPI(t, sessionsCfg(t, file))
	cookie := a.signedIn()
	if code := b.withCookie(cookie); code != http.StatusOK {
		t.Fatal(code)
	}
	if resp := b.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatal("sign out")
	}
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = withFileLock(file, func() error { close(held); <-release; return nil })
	}()
	<-held
	code := a.withCookie(cookie)
	close(release)
	if code != http.StatusUnauthorized {
		t.Fatalf("signed out on another serve, its file not read here: %d", code)
	}
}

// A folder others may write is no place for sessions: a sign-out there is
// said not kept, and no serve takes a session from it (audit 30/11).
func TestSessionsOpenFolderKeepsNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	dir := filepath.Join(t.TempDir(), "state")
	file := filepath.Join(dir, "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	cookie := a.signedIn()
	if err := os.Chmod(dir, 0o777); err != nil { // #nosec G302 -- the open folder under test
		t.Fatal(err)
	}
	if resp := a.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("a sign-out in an open folder answered %d", resp.StatusCode)
	}
	if code := a.withCookie(cookie); code != http.StatusUnauthorized {
		t.Fatalf("still in here: %d", code)
	}
}

// A sign-in the sessions' file cannot keep is said, not a cookie refused
// at the next request: a folder made open, then a restart (audit 30/11).
func TestSignInNotKeptIsSaid(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	dir := filepath.Join(t.TempDir(), "state")
	file := filepath.Join(dir, "app-sessions.json")
	_ = newAPI(t, sessionsCfg(t, file)).signedIn()
	if err := os.Chmod(dir, 0o777); err != nil { // #nosec G302 -- the open folder under test
		t.Fatal(err)
	}
	a := newAPI(t, sessionsCfg(t, file))
	resp := a.raw("GET", a.srv.SignInPath())
	page := body(resp)
	if resp.StatusCode != http.StatusInternalServerError || resp.Header.Get("Set-Cookie") != "" || !strings.Contains(page, "cannot keep your sign-in") || !strings.Contains(page, "yours alone") || strings.Contains(page, "%s") || strings.Contains(page, "was used") {
		t.Fatalf("%d %q %s", resp.StatusCode, resp.Header.Get("Set-Cookie"), page)
	}
}

// A sessions file changed by another serve that becomes unreadable
// (EACCES, mode 0000) fails closed on follow instead of treating the
// permission error as a missing/untrusted file.
func TestSessionsFileEACCESFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("Unix non-root permissions")
	}
	file := filepath.Join(t.TempDir(), "app-sessions.json")
	a := newAPI(t, sessionsCfg(t, file))
	cookie := a.signedIn()
	b := newAPI(t, sessionsCfg(t, file))
	_ = b.signedIn() // file changed on disk; cookie is still valid in it
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(file, 0o600) }()
	if code := a.withCookie(cookie); code != http.StatusUnauthorized {
		t.Fatalf("unreadable sessions file still let session in: %d", code)
	}
}

// A provider's failure without a sentence of its own still says what
// happened (02/12: "The run failed." told nothing); one with a sentence
// keeps it.
func TestFailureSaysWhatHappened(t *testing.T) {
	if got := userMessage(errors.New(agent.ErrProviderAuth, "credential refused (401)")); got != "The provider refused the key." {
		t.Fatalf("%q", got)
	}
	own := errors.New(agent.ErrProviderRate, "payment required (402)").WithUserMessage("pay")
	if got := userMessage(errors.Wrap(own, agent.ErrProviderInput, "x")); got != "pay" {
		t.Fatalf("%q", got)
	}
}

// A refusal shows why, in the provider's words, to the person: the run's
// error says it (06/12: "refused (400)" hid OpenAI's reason).
func TestFailureShowsWhyTheProviderRefused(t *testing.T) {
	err := agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithUserMessage("The provider refused the request (400)."), "Unsupported parameter: 'temperature'.")
	if got := errorInfo(err).Message; got != "The provider refused the request (400). Unsupported parameter: 'temperature'." {
		t.Fatalf("%q", got)
	}
	if got := errorInfo(errors.New(agent.ErrProviderInput, "x")).Message; got != "The provider refused the request." {
		t.Fatalf("%q", got)
	}
}
