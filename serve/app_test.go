// app_test.go: the browser app and its sign-in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

var appFS = fstest.MapFS{
	"index.html":    {Data: []byte("<html>the app</html>")},
	"assets/app.js": {Data: []byte("console.log(1)")},
}

// appAPI serves the app as in a container, where it signs in with links
// (on one's own computer it needs none: TestAppOwnComputerNeedsNoSignIn).
func appAPI(t *testing.T) *api {
	t.Helper()
	return newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS, Container: true})
}

// raw sends a request with exactly the headers given: no token unless
// asked.
func (a *api) raw(method, path string, headers ...string) *http.Response {
	a.t.Helper()
	req, err := http.NewRequest(method, a.url+path, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
			continue
		}
		req.Header.Set(headers[i], headers[i+1])
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func body(r *http.Response) string {
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

// signedIn signs in with a fresh link and returns the session cookie.
func (a *api) signedIn() string {
	a.t.Helper()
	resp := a.raw("GET", a.srv.SignInPath())
	c := resp.Header.Get("Set-Cookie")
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Strict") {
		a.t.Fatalf("sign-in %d %q", resp.StatusCode, c)
	}
	return strings.SplitN(c, ";", 2)[0]
}

// The app's files and its routes are served without a token, with
// headers that keep it out of other pages' frames.
func TestAppFiles(t *testing.T) {
	a := appAPI(t)
	for path, want := range map[string]string{"/": "the app", "/assets/app.js": "console.log", "/chat/abc": "the app"} {
		resp := a.raw("GET", path)
		if got := body(resp); resp.StatusCode != http.StatusOK || !strings.Contains(got, want) {
			t.Errorf("%s: %d %q", path, resp.StatusCode, got)
		}
		if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", path, csp)
		}
	}
	if resp := a.raw("GET", "/", "Host", "evil.example.com"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("another host: %d", resp.StatusCode)
	}
	if resp := a.raw("POST", "/"); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST to the app: %d", resp.StatusCode)
	}
}

// The page is asked again at each load (an update is seen at once); only
// a file named by its content is kept for good.
func TestAppCache(t *testing.T) {
	a := appAPI(t)
	for path, want := range map[string]string{"/": "no-cache", "/chat/abc": "no-cache", "/assets/app.js": "no-cache"} {
		if got := a.raw("GET", path).Header.Get("Cache-Control"); got != want {
			t.Errorf("%s: Cache-Control %q", path, got)
		}
	}
	for name, want := range map[string]string{
		"assets/index-Bk7WjCEi.js":  "public, max-age=31536000, immutable",
		"assets/style-a1B2c3D4.css": "public, max-age=31536000, immutable",
		"assets/app.js":             "no-cache",
		"index.html":                "no-cache",
		"assets/x-short.js":         "no-cache",
	} {
		if got := appCache(name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// A link signs in once, within its time; the session lets the app's own
// page call the API, and signing out ends it.
func TestAppSignIn(t *testing.T) {
	a := appAPI(t)
	link := a.srv.SignInPath()
	if resp := a.raw("GET", link); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("first use %d", resp.StatusCode)
	}
	if resp := a.raw("GET", link); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("second use %d", resp.StatusCode)
	}
	old := a.srv.SignInPath()
	a.srv.now = func() time.Time { return time.Now().Add(codeLife + time.Minute) }
	if resp := a.raw("GET", old); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired %d", resp.StatusCode)
	}
	a.srv.now = time.Now
	usedLinkIsAPage(t, a)

	cookie := a.signedIn()
	if resp := a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusOK {
		t.Fatalf("signed in: %d %s", resp.StatusCode, body(resp))
	}
	if resp := a.raw("POST", "/v1/signout", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("sign out %d", resp.StatusCode)
	}
	if resp := a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after sign out: %d", resp.StatusCode)
	}
}

// The cookie is not enough: a request must come from the app's own
// origin. Another port of 127.0.0.1 is the same site for a browser and
// gets the cookie: it is refused.
func TestAppCookieNeedsTheOrigin(t *testing.T) {
	a := appAPI(t)
	cookie := a.signedIn()
	own := "http://" + strings.TrimPrefix(a.url, "http://")
	for name, headers := range map[string][]string{
		"another port":       {"Cookie", cookie, "Origin", "http://127.0.0.1:1", "Sec-Fetch-Site", "same-site"},
		"same site, no orig": {"Cookie", cookie, "Sec-Fetch-Site", "same-site"},
		"cross site":         {"Cookie", cookie, "Origin", "https://evil.example.com", "Sec-Fetch-Site", "cross-site"},
		"no signal":          {"Cookie", cookie},
		"forged cookie":      {"Cookie", sessionCookie + "=" + strings.Repeat("a", 64), "Sec-Fetch-Site", "same-origin"},
	} {
		if resp := a.raw("POST", "/v1/runs", headers...); resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	if resp := a.raw("GET", "/v1/profiles", "Cookie", cookie, "Origin", own); resp.StatusCode != http.StatusOK {
		t.Errorf("an older browser with our Origin: %d", resp.StatusCode)
	}
}

// The token works as before; a page still cannot use it. A server without
// an app has no sign-in and no files.
func TestAppKeepsTheToken(t *testing.T) {
	a := appAPI(t)
	if resp := a.raw("GET", "/v1/profiles", "Authorization", "Bearer "+token); resp.StatusCode != http.StatusOK {
		t.Fatalf("token %d", resp.StatusCode)
	}
	if resp := a.raw("GET", "/v1/profiles", "Authorization", "Bearer "+token, "Origin", "http://127.0.0.1:1"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("token from a page %d", resp.StatusCode)
	}
	if code, out := a.do("POST", "/v1/signin-links", ""); code != http.StatusCreated || !strings.Contains(out, "/signin?code=") {
		t.Fatalf("link %d %s", code, out)
	}
	plain := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}})
	if plain.srv.SignInPath() != "" {
		t.Fatal("a link without an app")
	}
	if resp := plain.raw("GET", "/signin?code=x"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sign-in without an app: %d", resp.StatusCode)
	}
	if resp := plain.raw("GET", "/"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("files without an app: %d", resp.StatusCode)
	}
}

func TestAppSecurityHardening(t *testing.T) {
	a := appAPI(t)
	if csp := a.raw("GET", "/").Header.Get("Content-Security-Policy"); !strings.Contains(csp, "media-src 'self' blob:") {
		t.Errorf("CSP missing media-src: %q", csp)
	}
	if dirResp := a.raw("GET", "/assets"); dirResp.StatusCode != http.StatusOK || !strings.Contains(body(dirResp), "the app") {
		t.Errorf("dir listing leaked or failed: %d %q", dirResp.StatusCode, body(dirResp))
	}
	link := a.srv.SignInPath()
	if head := a.raw("HEAD", link); head.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("HEAD /signin = %d, want 405", head.StatusCode)
	}
	if get := a.raw("GET", link); get.StatusCode != http.StatusSeeOther || get.Header.Get("Cache-Control") != "no-store" || get.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("GET /signin = %d cc=%q ref=%q", get.StatusCode, get.Header.Get("Cache-Control"), get.Header.Get("Referrer-Policy"))
	}
}

func TestAppSignInLinkAndMountedGuard(t *testing.T) {
	a := appAPI(t)
	cookie := a.signedIn()
	if linkResp := a.raw("POST", "/v1/signin-links", "Cookie", cookie, "Sec-Fetch-Site", "same-origin"); linkResp.StatusCode != http.StatusForbidden {
		t.Errorf("browser cookie minted signin-link: %d", linkResp.StatusCode)
	}
	mounted := mustMountedAppServer(t)
	defer mounted.Close()
	resp, err := http.Get(mounted.URL + "/a2a")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauth GET /a2a = %d, want 401", resp.StatusCode)
	}
}

func mustMountedAppServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv, err := New(Config{Token: token, Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, App: appFS})
	if err != nil {
		t.Fatal(err)
	}
	srv.Mount("POST /a2a", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(srv.Close)
	return httptest.NewServer(srv.Handler())
}

// usedLinkIsAPage: a person following a used or guessed link gets a page
// that says what to do, not JSON.
func usedLinkIsAPage(t *testing.T, a *api) {
	t.Helper()
	resp := a.raw("GET", "/signin?code=guess")
	if resp.StatusCode != http.StatusForbidden || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") || !strings.Contains(body(resp), "ringil serve link") {
		t.Fatalf("guessed %d", resp.StatusCode)
	}
}

// In a container a session lasts sessionLife from its last use, not from
// its sign-in; unused that long, it ends.
func TestAppSessionCarriedOnByUse(t *testing.T) {
	a := appAPI(t)
	start := time.Now()
	cookie := a.signedIn()
	at := func(d time.Duration) int {
		a.srv.now = func() time.Time { return start.Add(d) }
		return a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin").StatusCode
	}
	for _, day := range []int{6, 12, 18} { // used every six days: still in
		if code := at(time.Duration(day) * 24 * time.Hour); code != http.StatusOK {
			t.Fatalf("used on day %d: %d", day, code)
		}
	}
	if code := at(18*24*time.Hour + sessionLife + time.Minute); code != http.StatusUnauthorized {
		t.Fatalf("unused for longer than a session lasts: %d", code)
	}
}

// With the sessions full, a sign-in ends the session used longest ago,
// never the one in use (found 28/11: test sign-ins ended the person's).
func TestAppEndsTheLeastUsedSession(t *testing.T) {
	a := appAPI(t)
	start := time.Now()
	a.srv.now = func() time.Time { return start }
	mine := a.signedIn() // the first: by age alone, the first to go
	a.srv.now = func() time.Time { return start.Add(time.Minute) }
	others := []string{}
	for range maxSessions - 1 {
		others = append(others, a.signedIn())
	}
	use := func(c string) int {
		return a.raw("GET", "/v1/profiles", "Cookie", c, "Sec-Fetch-Site", "same-origin").StatusCode
	}
	a.srv.now = func() time.Time { return start.Add(2 * renewEvery) }
	if use(mine) != http.StatusOK {
		t.Fatal("mine before the others")
	}
	for range 8 {
		a.signedIn()
	}
	if use(mine) != http.StatusOK {
		t.Fatal("the session in use was ended for new ones")
	}
	ended := 0
	for _, c := range others {
		if use(c) == http.StatusUnauthorized {
			ended++
		}
	}
	if ended != 8 {
		t.Fatalf("%d unused sessions ended for 8 sign-ins", ended)
	}
}

// At its 30-day cap a session used again is not written again.
func TestAppSessionAtItsCapNotRewritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sessions.json")
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS, Sessions: file, Container: true})
	start := time.Now()
	cookie := a.signedIn()
	use := func(d time.Duration) {
		a.srv.now = func() time.Time { return start.Add(d) }
		if code := a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin").StatusCode; code != http.StatusOK {
			t.Fatalf("day %v: %d", d/(24*time.Hour), code)
		}
	}
	for d := 6 * 24 * time.Hour; d < sessionMax-3*24*time.Hour; d += 6 * 24 * time.Hour {
		use(d) // used every six days
	}
	use(sessionMax - 3*24*time.Hour) // carried on to its cap
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	use(sessionMax - 3*24*time.Hour + 2*renewEvery)
	after, _ := os.Stat(file)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("a session at its cap was written again")
	}
}

// However much it is used, a session ends sessionMax after its sign-in:
// a cookie taken does not live for ever.
func TestAppSessionCapped(t *testing.T) {
	a := appAPI(t)
	start := time.Now()
	cookie := a.signedIn()
	code := 0
	for d := 6 * 24 * time.Hour; d < sessionMax+7*24*time.Hour; d += 6 * 24 * time.Hour {
		a.srv.now = func() time.Time { return start.Add(d) }
		code = a.raw("GET", "/v1/profiles", "Cookie", cookie, "Sec-Fetch-Site", "same-origin").StatusCode
		if d < sessionMax && code != http.StatusOK {
			t.Fatalf("used on day %v: %d", d/(24*time.Hour), code)
		}
	}
	if code != http.StatusUnauthorized {
		t.Fatalf("past sessionMax: %d", code)
	}
}

// 30/11: on one's own computer too the app needs a session: the browser's
// word (Sec-Fetch-Site) is written by any program of any person here.
func TestAppOwnComputerNeedsASession(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, App: appFS})
	for _, h := range [][]string{
		{"Sec-Fetch-Site", "same-origin"},
		{"Sec-Fetch-Site", "same-origin", "Origin", a.url},
		{"Origin", a.url},
		nil,
	} {
		if code := a.raw("GET", "/v1/profiles", h...).StatusCode; code != http.StatusUnauthorized {
			t.Errorf("%v: %d, want 401", h, code)
		}
	}
	if got := body(a.raw("GET", "/v1/signin")); !strings.Contains(got, `"needed":true`) || !strings.Contains(got, `"container":false`) {
		t.Fatalf("on one's own computer: %s", got)
	}
	if got := body(appAPI(t).raw("GET", "/v1/signin")); !strings.Contains(got, `"container":true`) {
		t.Fatalf("in a container: %s", got)
	}
}

// 30/11: a code spent calls Config.SignedIn with it (once); a code
// refused, never.
func TestAppSignedInCalled(t *testing.T) {
	got := make(chan string, 2)
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, App: appFS, SignedIn: func(code string) { got <- code }})
	link := a.srv.SignInPath()
	if resp := a.raw("GET", link); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("%d", resp.StatusCode)
	}
	select {
	case code := <-got:
		if "/signin?code="+code != link {
			t.Fatalf("%q for %q", code, link)
		}
	case <-time.After(runWait):
		t.Fatal("not called")
	}
	if resp := a.raw("GET", link); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("spent: %d", resp.StatusCode)
	}
	select {
	case code := <-got:
		t.Fatalf("called for a spent code %q", code)
	case <-time.After(100 * time.Millisecond):
	}
}

// The app's code has its type from the server, not from the computer:
// Windows' registry may give .mjs another, and a browser told not to guess
// (nosniff) then opens no PDF, whose engine is an .mjs.
func TestAppCodeTypeIsNotTheComputers(t *testing.T) {
	for _, ext := range []string{".mjs", ".css"} {
		was := mime.TypeByExtension(ext)
		if err := mime.AddExtensionType(ext, "text/plain"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = mime.AddExtensionType(ext, was) })
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Container: true, App: fstest.MapFS{
		"index.html":        {Data: []byte("<html>the app</html>")},
		"assets/worker.mjs": {Data: []byte("export {}")},
		"assets/app.js":     {Data: []byte("1")},
		"assets/app.css":    {Data: []byte("a{}")},
	}})
	for at, want := range map[string]string{
		"/assets/worker.mjs": "text/javascript; charset=utf-8",
		"/assets/app.js":     "text/javascript; charset=utf-8",
		"/assets/app.css":    "text/css; charset=utf-8",
		"/":                  "text/html; charset=utf-8",
		"/assets/gone.mjs":   "text/html; charset=utf-8", // none of its files: the page
	} {
		r := a.raw("GET", at)
		if got := r.Header.Get("Content-Type"); r.StatusCode != http.StatusOK || got != want {
			t.Errorf("%s: %d %q, want %q", at, r.StatusCode, got, want)
		}
	}
}
