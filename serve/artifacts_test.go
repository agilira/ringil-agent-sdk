// artifacts_test.go: the files agents make, as the app sees them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	goerrors "github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
	"github.com/agilira/ringil-agent-sdk/trash"
)

// artifactServer is a server whose agent, in its first turn, adds
// page.html of dir (the only folder its host reads) as an artifact;
// opened records what Config.Open was asked.
type artifactServer struct {
	*api
	arts   *artifact.Local
	dir    string
	opened []string
	// deleted: the files Config.Delete took; deleteFails makes it fail
	deleted     []string
	deleteFails bool
	// noTrash: Config.Delete answers trash.ErrTrash; erased: the files
	// Config.Erase deleted for good
	noTrash bool
	erased  []string
}

func artifactAPI(t *testing.T, opens bool) *artifactServer {
	t.Helper()
	return artifactAPIWith(t, opens, nil)
}

// artifactAPIWith is artifactAPI with set changing its Config, given the
// working folder.
func artifactAPIWith(t *testing.T, opens bool, set func(cfg *Config)) *artifactServer {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	arts, err := artifact.NewLocal(filepath.Join(t.TempDir(), "artifacts"))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte("<script>alert(1)</script><h1>Hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	reads := func(_ context.Context, p string) (artifact.Made, error) {
		at := filepath.Join(dir, filepath.Base(p))
		data, err := os.ReadFile(at)
		return artifact.Made{Data: data, MediaType: "text/html", Path: at}, err
	}
	tools, err := agent.NewRegistry(artifact.Tools(arts, artifact.Access{Files: reads})...)
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(map[string]string{"path": "page.html", "title": "Landing"})
	model := fake.New(fake.Step{Calls: []agent.ToolCall{{Name: "add_artifact", Input: input}}}, fake.Reply("made it"))
	s := &artifactServer{arts: arts, dir: dir}
	cfg := Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model, Tools: tools})}, Store: store, Artifacts: arts, Workdir: dir}
	if opens {
		s.withLocalOps(&cfg)
	}
	if set != nil {
		set(&cfg)
	}
	s.api = newAPI(t, cfg)
	return s
}

func (s *artifactServer) withLocalOps(cfg *Config) {
	cfg.Open = func(path string, folder bool) error {
		if folder {
			path += " (folder)"
		}
		s.opened = append(s.opened, path)
		return nil
	}
	cfg.Delete = func(path string) error {
		if s.deleteFails {
			return errors.New("the trash is full")
		}
		if s.noTrash {
			return goerrors.New(trash.ErrNoTrash, "this disk has no trash")
		}
		s.deleted = append(s.deleted, path)
		return os.Remove(path)
	}
	cfg.Erase = func(path string) error {
		s.erased = append(s.erased, path)
		return os.Remove(path)
	}
}

// list is GET path's artifacts.
func (s *artifactServer) list(path string) Artifacts {
	var out Artifacts
	s.json("GET", path, http.StatusOK, &out)
	return out
}

// A run's file is an event of the run and an artifact of its
// conversation, present, with the conversation's title; the agent asks
// nobody to add it.
func TestArtifactsOfAConversation(t *testing.T) {
	s := artifactAPI(t, false)
	body, _ := json.Marshal(map[string]string{"profile": "default", "conversation": "chat1", "input": "make a page"})
	run := s.start(string(body))
	s.until(run.ID, func(x Snapshot) bool { return x.State != Running && x.State != Waiting })
	if kinds, _ := s.events(run.ID); !slices.Contains(kinds, "artifact") {
		t.Fatalf("no artifact event in %v", kinds)
	}
	checkListed(t, s)
}

// checkListed: chat1's page is listed, everywhere and in chat1, and only
// with the token.
func checkListed(t *testing.T, s *artifactServer) {
	t.Helper()
	all := s.list("/v1/artifacts")
	if all.Open || len(all.Artifacts) != 1 {
		t.Fatalf("%+v", all)
	}
	a := all.Artifacts[0]
	// a page with no style has no look: its card is the page itself (14/12)
	want := Artifact{Artifact: a.Artifact, ConversationTitle: "make a page", State: artifact.Present, Version: a.Version, Category: "web"}
	want.Title, want.Kind, want.Scope, want.Path = "Landing", artifact.HTML, "chat1", filepath.Join(s.dir, "page.html")
	if !reflect.DeepEqual(a, want) || a.Version == "" { // in the working folder itself: alone, no work
		t.Fatalf("%+v", a)
	}
	if mine := s.list("/v1/conversations/chat1/artifacts"); len(mine.Artifacts) != 1 || mine.Artifacts[0].Look != nil {
		t.Fatalf("of chat1, with no look (a chat reads no file for it): %+v", mine)
	}
	if code, _ := s.do("GET", "/v1/artifacts", "", "Authorization", ""); code != http.StatusUnauthorized {
		t.Errorf("without the token: %d", code)
	}
}

// The file reads back never as a page of this origin: a page as text,
// or with ?view in a sandbox of no origin that reaches nothing; with
// ?download as a download.
func TestArtifactContent(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	id := s.list("/v1/artifacts").Artifacts[0].ID
	for query, want := range map[string]string{
		"":          "text/plain; charset=utf-8",
		"?view":     "text/html; charset=utf-8",
		"?download": "application/octet-stream",
	} {
		resp := s.raw("GET", "/v1/artifacts/"+id+"/content"+query, "Authorization", "Bearer "+token)
		got, csp := body(resp), resp.Header.Get("Content-Security-Policy")
		cache := map[bool]string{true: "no-cache", false: "no-store"}[query == "?view"]
		if resp.Header.Get("Content-Type") != want || resp.Header.Get("Cache-Control") != cache || !strings.HasPrefix(csp, "sandbox") || strings.Contains(csp, "allow-same-origin") || !strings.Contains(got, "<h1>Hi</h1>") {
			t.Errorf("%q: %q %q %q", query, resp.Header.Get("Content-Type"), csp, got)
		}
	}
	resp := s.raw("GET", "/v1/artifacts/"+id+"/content?view", "Authorization", "Bearer "+token)
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "connect-src") {
		t.Errorf("the page reaches out: %q", csp)
	}
}

// A file edited under an open view changes its version, so that the view
// reads it again; the content is the file as it is now.
func TestArtifactVersionFollowsTheFile(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	before := s.list("/v1/artifacts").Artifacts[0]
	if err := os.WriteFile(filepath.Join(s.dir, "page.html"), []byte("<h1>Edited, a longer page</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	after := s.list("/v1/artifacts").Artifacts[0]
	if after.Version == before.Version || after.Version == "" || after.State != artifact.Changed {
		t.Fatalf("%q then %q (%s)", before.Version, after.Version, after.State)
	}
	resp := s.raw("GET", "/v1/artifacts/"+after.ID+"/content?view", "Authorization", "Bearer "+token)
	if got := body(resp); !strings.Contains(got, "Edited") {
		t.Fatalf("%q", got)
	}
}

// A page's view is kept by the app while what it shows is the same: its
// tag is the page as shown, its site's files in it, so a style edited
// beside it is another tag (20/12, Antonio: the Artifacts page drew each
// card's page again at each visit); asked again with its tag, nothing is
// sent. Its file is never kept (no ?view): it is read as it is.
func TestArtifactViewRevalidated(t *testing.T) {
	s := artifactAPI(t, false)
	writeIn(t, s.dir, "style.css", "h1{color:red}")
	writeIn(t, s.dir, "page.html", `<link rel="stylesheet" href="style.css"><h1>Hi</h1>`)
	s.ran("chat1", "make a page")
	id := s.list("/v1/artifacts").Artifacts[0].ID
	tag := viewWith(s, id, "?view", "").Header.Get("ETag")
	if first := viewWith(s, id, "?view", ""); tag == "" || first.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("first: %d %q %q", first.StatusCode, tag, first.Header.Get("Cache-Control"))
	}
	if again := viewWith(s, id, "?view", tag); again.StatusCode != http.StatusNotModified || body(again) != "" {
		t.Fatalf("the same page sent again: %d", again.StatusCode)
	}
	writeIn(t, s.dir, "style.css", "h1{color:blue}")
	if styled := viewWith(s, id, "?view", tag); styled.StatusCode != http.StatusOK || styled.Header.Get("ETag") == tag {
		t.Fatalf("its style edited, the old page kept: %d", styled.StatusCode)
	}
	if plain := viewWith(s, id, "", tag); plain.StatusCode != http.StatusOK || plain.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("its file kept: %d %q", plain.StatusCode, plain.Header.Get("Cache-Control"))
	}
}

// Regression: an HTML page's version covers its folder's assets so ?view&v=<cur>
// is cached with private, max-age=86400; editing a sibling stylesheet changes
// the listed version, downgrades the old ?v= to no-cache, and serves the new
// page under the new version.
func TestArtifactHTMLPageVersionAndKept(t *testing.T) {
	s := artifactAPI(t, false)
	writeIn(t, s.dir, "style.css", "h1{color:red}")
	writeIn(t, s.dir, "page.html", `<link rel="stylesheet" href="style.css"><h1>Hi</h1>`)
	s.ran("chat1", "make a page")
	a1 := s.list("/v1/artifacts").Artifacts[0]
	if a1.Version == "" {
		t.Fatalf("expected non-empty version")
	}
	v1 := a1.Version
	wantKept(t, s, a1.ID, v1, "color:red")
	wantAskedAgain(t, s, a1.ID, "?view", "?view&v=old")
	writeIn(t, s.dir, "style.css", "h1{color:blue}")
	a2 := s.list("/v1/artifacts").Artifacts[0]
	if a2.Version == "" || a2.Version == v1 {
		t.Fatalf("expected version to change after editing style.css: v1=%q v2=%q", v1, a2.Version)
	}
	wantAskedAgain(t, s, a2.ID, "?view&v="+v1)
	wantKept(t, s, a2.ID, a2.Version, "color:blue")
}

// wantKept: the view of version v is kept a day, with has in it.
func wantKept(t *testing.T, s *artifactServer, id, v, has string) {
	t.Helper()
	r := viewWith(s, id, "?view&v="+v, "")
	if r.StatusCode != http.StatusOK || r.Header.Get("Cache-Control") != "private, max-age=86400" || r.Header.Get("ETag") == "" {
		t.Fatalf("v %s: status=%d cache=%q etag=%q", v, r.StatusCode, r.Header.Get("Cache-Control"), r.Header.Get("ETag"))
	}
	if b := body(r); !strings.Contains(b, has) {
		t.Fatalf("v %s: %q not in %q", v, has, b)
	}
}

// wantAskedAgain: the views asked with qs (no version, an old one) are
// never kept.
func wantAskedAgain(t *testing.T, s *artifactServer, id string, qs ...string) {
	t.Helper()
	for _, q := range qs {
		if c := viewWith(s, id, q, "").Header.Get("Cache-Control"); c != "no-cache" {
			t.Errorf("%s: got Cache-Control %q, want no-cache", q, c)
		}
	}
}

// If-None-Match is read as RFC 9110 says: a weak tag, a list of tags and
// "*" match; another tag does not.
func TestMatchesTag(t *testing.T) {
	tag := `"abc"`
	for header, want := range map[string]bool{
		tag: true, "W/" + tag: true, `"x", ` + tag: true, `"x" , W/` + tag: true, "*": true,
		"": false, `"x"`: false, `"abcd"`: false,
	} {
		if matchesTag(header, tag) != want {
			t.Errorf("%q: %v", header, !want)
		}
	}
}

// A view's tag is the digest etag gives the same text: a document's view
// and its file carry one tag.
func TestViewTagIsTheTextsTag(t *testing.T) {
	for _, text := range []string{"", "# Titolo\n\nTesto.", strings.Repeat("x", 1<<16)} {
		if viewTag([]byte(text)) != etag(text) {
			t.Fatalf("%q: %s, %s", text[:min(len(text), 8)], viewTag([]byte(text)), etag(text))
		}
	}
}

// writeIn writes a file named name in dir.
func writeIn(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// viewWith asks an artifact's content (query), with the tag kept if any.
func viewWith(s *artifactServer, id, query, tag string) *http.Response {
	h := []string{"Authorization", "Bearer " + token}
	if tag != "" {
		h = append(h, "If-None-Match", tag)
	}
	return s.raw("GET", "/v1/artifacts/"+id+"/content"+query, h...)
}

// Taking an artifact off the list leaves its file.
func TestArtifactForgotten(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	s.json("DELETE", "/v1/artifacts/"+a.ID, http.StatusNoContent, nil)
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatal("the file went with its anchor")
	}
	if code, _ := s.do("GET", "/v1/artifacts/"+a.ID+"/content", ""); code != http.StatusNotFound {
		t.Errorf("forgotten: %d", code)
	}
}

// An artifact renamed (alone, in the working folder itself: no work)
// renames its file (Antonio 18/12: a title is its file's name), in its
// folder, its extension kept; an empty title is refused.
func TestArtifactRenamed(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	if code, body := s.do("PATCH", "/v1/artifacts/"+a.ID, `{"title":"Menu di Natale"}`); code != http.StatusOK || !strings.Contains(body, `"title":"Menu di Natale"`) {
		t.Fatalf("%d %s", code, body)
	}
	got := s.list("/v1/artifacts").Artifacts[0]
	if got.Title != "Menu di Natale" || got.Path != filepath.Join(filepath.Dir(a.Path), "Menu di Natale.html") {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) {
		t.Fatalf("the old name: %v", err)
	}
	if code, _ := s.do("PATCH", "/v1/artifacts/"+got.ID, `{"title":"  "}`); code != http.StatusBadRequest {
		t.Errorf("empty title: %d", code)
	}
	if code, _ := s.do("PATCH", "/v1/artifacts/nope", `{"title":"x"}`); code != http.StatusNotFound {
		t.Errorf("unknown: %d", code)
	}
}

// Deleting an artifact takes its file away with Config.Delete; a file
// gone is only forgotten; a delete that fails keeps the artifact listed.
func TestArtifactDeletedWithItsFile(t *testing.T) {
	s := artifactAPI(t, true)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	s.deleteFails = true
	if code, _ := s.do("DELETE", "/v1/artifacts/"+a.ID, ""); code != http.StatusConflict {
		t.Fatalf("failed delete: %d", code)
	}
	if len(s.list("/v1/artifacts").Artifacts) != 1 {
		t.Fatal("forgotten though its file stayed")
	}
	s.deleteFails = false
	s.json("DELETE", "/v1/artifacts/"+a.ID, http.StatusNoContent, nil)
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) || len(s.deleted) != 1 || s.deleted[0] != a.Path {
		t.Fatalf("%v %v", err, s.deleted)
	}
}

// An artifact whose file is gone is only forgotten: nothing is deleted.
func TestArtifactGoneOnlyForgotten(t *testing.T) {
	s := artifactAPI(t, true)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	if err := os.Remove(a.Path); err != nil {
		t.Fatal(err)
	}
	s.json("DELETE", "/v1/artifacts/"+a.ID, http.StatusNoContent, nil)
	if len(s.deleted) != 0 || len(s.list("/v1/artifacts").Artifacts) != 0 {
		t.Fatalf("%v", s.deleted)
	}
}

// A file gone is missing in its chat, off the library, and reads nothing;
// deleting the conversation forgets it.
func TestArtifactGone(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	if err := os.Remove(a.Path); err != nil {
		t.Fatal(err)
	}
	if again := s.list("/v1/conversations/chat1/artifacts").Artifacts[0]; again.State != artifact.Missing {
		t.Fatalf("%+v", again)
	}
	if left := s.list("/v1/artifacts"); len(left.Artifacts) != 0 {
		t.Fatalf("in the library: %+v", left)
	}
	if code, _ := s.do("GET", "/v1/artifacts/"+a.ID+"/content", ""); code != http.StatusNotFound {
		t.Errorf("missing: %d", code)
	}
	s.json("DELETE", "/v1/conversations/chat1", http.StatusNoContent, nil)
	if code, _ := s.do("GET", "/v1/artifacts/"+a.ID, ""); code != http.StatusNotFound {
		t.Fatalf("left: %d", code)
	}
}

// Open asks the host to open the file or its folder, and not a file
// gone.
func TestArtifactOpen(t *testing.T) {
	s := artifactAPI(t, true)
	s.ran("chat1", "make a page")
	all := s.list("/v1/artifacts")
	id := all.Artifacts[0].ID
	s.json("POST", "/v1/artifacts/"+id+"/open", http.StatusNoContent, nil)
	if code, out := s.do("POST", "/v1/artifacts/"+id+"/open", `{"folder":true}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	page := filepath.Join(s.dir, "page.html")
	if !all.Open || !slices.Equal(s.opened, []string{page, page + " (folder)"}) {
		t.Fatalf("%v %v", all.Open, s.opened)
	}
	_ = os.Remove(page)
	if code, _ := s.do("POST", "/v1/artifacts/"+id+"/open", ""); code != http.StatusNotFound || len(s.opened) != 2 {
		t.Errorf("a file gone opened: %d", code)
	}
}

func TestArtifactSVGViewAndStrictOpenBody(t *testing.T) {
	s := artifactAPI(t, true)
	svgPath := filepath.Join(s.dir, "chart.svg")
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><circle r="5"/></svg>`
	if err := os.WriteFile(svgPath, []byte(svg), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := s.arts.Add(t.Context(), artifact.Artifact{Path: svgPath, Kind: artifact.SVG, MediaType: "image/svg+xml", Scope: "chat1", Size: int64(len(svg)), SHA256: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.raw("GET", "/v1/artifacts/"+a.ID+"/content?view", "Authorization", "Bearer "+token)
	if resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(resp.Header.Get("Content-Security-Policy"), "sandbox;") || strings.Contains(resp.Header.Get("Content-Security-Policy"), "allow-scripts") {
		t.Fatalf("svg ?view: ct=%q csp=%q", resp.Header.Get("Content-Type"), resp.Header.Get("Content-Security-Policy"))
	}
	if code, _ := s.do("POST", "/v1/artifacts/"+a.ID+"/open", `{"open_folder":true}`); code != http.StatusBadRequest {
		t.Fatalf("unknown field accepted: %d", code)
	}
	checkChunkedEmptyOpen(t, s, a.ID)
}

// An email shows (?view) as the page it reads as, in a sandbox that runs
// nothing and loads nothing; without ?view it is its source, as text.
func TestArtifactEmailView(t *testing.T) {
	s := artifactAPI(t, true)
	eml := "Subject: Natale\r\nContent-Type: text/html\r\n\r\n<p>Auguri</p><script>x()</script>"
	id := addEmail(t, s, eml)
	resp := s.raw("GET", "/v1/artifacts/"+id+"/content?view", "Authorization", "Bearer "+token)
	page := body(resp)
	if csp := resp.Header.Get("Content-Security-Policy"); resp.Header.Get("Content-Type") != "text/html; charset=utf-8" || csp != emailCSP {
		t.Fatalf("ct=%q csp=%q", resp.Header.Get("Content-Type"), csp)
	}
	if strings.Contains(page, "Natale") || !strings.Contains(page, "<p>Auguri</p>") { // the head is the app's
		t.Fatalf("%s", page)
	}
	resp = s.raw("GET", "/v1/artifacts/"+id+"/content", "Authorization", "Bearer "+token)
	if source := body(resp); resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" || source != eml {
		t.Fatalf("source: %q %q", resp.Header.Get("Content-Type"), source)
	}
}

// An email's head comes as JSON, its date in RFC 3339; its page is kept by
// the app under the version of the file it was made of, else asked again
// by its tag (revalidated).
func TestArtifactEmailHeadAndKept(t *testing.T) {
	s := artifactAPI(t, true)
	id := addEmail(t, s, "Subject: =?utf-8?q?Bon_Natale?=\r\nFrom: a@x\r\nDate: Thu, 11 Dec 2026 10:00:00 +0100\r\n\r\nhi")
	var head artifact.EmailHead
	s.json("GET", "/v1/artifacts/"+id+"/content?headers", http.StatusOK, &head)
	if head != (artifact.EmailHead{Subject: "Bon Natale", From: "a@x", Date: "2026-12-11T10:00:00+01:00"}) {
		t.Fatalf("%+v", head)
	}
	a, _ := s.arts.Get(t.Context(), id)
	for v, want := range map[string]string{artifact.VersionOf(a): "private, max-age=86400", "old": "no-cache", "": "no-cache"} {
		resp := s.raw("GET", "/v1/artifacts/"+id+"/content?view&v="+v, "Authorization", "Bearer "+token)
		if got := resp.Header.Get("Cache-Control"); got != want || resp.Header.Get("X-DNS-Prefetch-Control") != "off" {
			t.Errorf("v=%q: %q", v, got)
		}
	}
}

// An email's sandbox runs no script and loads nothing but its own
// pictures and fonts.
func TestEmailCSPRunsNothing(t *testing.T) {
	if !strings.HasPrefix(emailCSP, "sandbox;") || strings.Contains(emailCSP, "allow-") || strings.Contains(emailCSP, "script-src") || !strings.Contains(emailCSP, "default-src 'none'") {
		t.Fatalf("an email may run or load: %q", emailCSP)
	}
}

// addEmail is an email artifact of eml, in s's folder.
func addEmail(t *testing.T, s *artifactServer, eml string) string {
	t.Helper()
	p := filepath.Join(s.dir, "news.eml")
	if err := os.WriteFile(p, []byte(eml), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := s.arts.Add(t.Context(), artifact.Artifact{Path: p, Kind: artifact.Email, MediaType: "message/rfc822", Scope: "chat1", Size: int64(len(eml)), SHA256: strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func checkChunkedEmptyOpen(t *testing.T, s *artifactServer, id string) {
	t.Helper()
	req, err := http.NewRequest("POST", s.url+"/v1/artifacts/"+id+"/open", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("chunked empty open: %d", resp.StatusCode)
	}
}

// A server without Config.Open (a container) opens nothing.
func TestArtifactNotOpenedInAContainer(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	if code, _ := s.do("POST", "/v1/artifacts/"+s.list("/v1/artifacts").Artifacts[0].ID+"/open", ""); code != http.StatusNotFound {
		t.Errorf("opened without Config.Open: %d", code)
	}
}

// A run without a conversation adds no artifacts.
func TestArtifactsNeedAConversation(t *testing.T) {
	s := artifactAPI(t, false)
	run := s.start(`{"profile":"default","input":"make a page"}`)
	s.until(run.ID, func(x Snapshot) bool { return x.State != Running && x.State != Waiting })
	if kinds, _ := s.events(run.ID); slices.Contains(kinds, "artifact") {
		t.Fatal("an artifact without a conversation")
	}
	if list, _ := s.arts.List(t.Context(), ""); len(list) != 0 {
		t.Fatal("kept somewhere")
	}
}

// A video plays from the app: as itself, in a sandbox, and in ranges so
// it can seek.
func TestArtifactVideoPlaysInRanges(t *testing.T) {
	s := artifactAPI(t, false)
	data := []byte("0123456789video")
	path := filepath.Join(s.dir, "reel.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	a, err := s.arts.Add(context.Background(), artifact.Artifact{Path: path, Kind: artifact.Video, MediaType: "video/mp4", Scope: "chat1",
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.raw("GET", "/v1/artifacts/"+a.ID+"/content", "Authorization", "Bearer "+token, "Range", "bytes=2-5")
	if got := body(resp); resp.StatusCode != http.StatusPartialContent || got != "2345" || resp.Header.Get("Content-Type") != "video/mp4" ||
		!strings.HasPrefix(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("%d %q %v", resp.StatusCode, got, resp.Header)
	}
	checkDownload(t, s, a.ID, string(data))
}

// A picture is sent from its file in ranges too; kept by the browser at
// the version it was listed at (?v), never at another (edited since).
func TestArtifactMediaKeptAtItsVersion(t *testing.T) {
	s := artifactAPI(t, false)
	data := []byte("\x89PNG-not-really")
	path := filepath.Join(s.dir, "a.png")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	a, err := s.arts.Add(context.Background(), artifact.Artifact{Path: path, Kind: artifact.Image, MediaType: "image/png", Scope: "chat1",
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	url := "/v1/artifacts/" + a.ID + "/content"
	part := s.raw("GET", url, "Authorization", "Bearer "+token, "Range", "bytes=1-3")
	if got := body(part); part.StatusCode != http.StatusPartialContent || got != "PNG" || part.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %q %v", part.StatusCode, got, part.Header)
	}
	v := artifact.VersionOf(a)
	for q, want := range map[string]string{"?v=" + v: "private, max-age=86400", "?v=old": "no-store", "?v=" + v + "&download": "no-store"} {
		checkKept(t, s, url+q, string(data), want)
	}
}

// checkKept: url is the whole file, kept by the browser as want says.
func checkKept(t *testing.T, s *artifactServer, url, data, want string) {
	t.Helper()
	resp := s.raw("GET", url, "Authorization", "Bearer "+token)
	if got := body(resp); resp.StatusCode != http.StatusOK || got != data || resp.Header.Get("Cache-Control") != want {
		t.Fatalf("%s: %d %q %v", url, resp.StatusCode, got, resp.Header)
	}
}

// checkDownload: ?download is the whole file, as an attachment.
func checkDownload(t *testing.T, s *artifactServer, id, want string) {
	t.Helper()
	dl := s.raw("GET", "/v1/artifacts/"+id+"/content?download", "Authorization", "Bearer "+token)
	if got := body(dl); dl.StatusCode != http.StatusOK || dl.Header.Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(dl.Header.Get("Content-Disposition"), "attachment;") || got != want {
		t.Fatalf("download %d %q %v", dl.StatusCode, got, dl.Header)
	}
}

// A file the trash cannot take is answered ErrNoTrash, the artifact kept;
// asked for good, Config.Erase deletes it.
func TestArtifactDeletedForGood(t *testing.T) {
	s := artifactAPI(t, true)
	s.ran("chat1", "make a page")
	a := s.list("/v1/artifacts").Artifacts[0]
	s.noTrash = true
	code, body := s.do("DELETE", "/v1/artifacts/"+a.ID, "")
	if code != http.StatusConflict || !strings.Contains(body, string(ErrNoTrash)) {
		t.Fatalf("%d %s", code, body)
	}
	if len(s.list("/v1/artifacts").Artifacts) != 1 {
		t.Fatal("forgotten though its file stayed")
	}
	s.json("DELETE", "/v1/artifacts/"+a.ID+"?forever=true", http.StatusNoContent, nil)
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) || len(s.erased) != 1 || len(s.deleted) != 0 {
		t.Fatalf("%v %v %v", err, s.erased, s.deleted)
	}
}

// fileArtifact is name of dir as an artifact of chat1, its file written.
func fileArtifact(t *testing.T, dir, name, kind, title string) artifact.Artifact {
	t.Helper()
	// each its own work, its own folder (13/12: a folder's texts are one)
	dir = filepath.Join(dir, strings.TrimSuffix(name, filepath.Ext(name)))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		data = []byte(name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sum := sha256.Sum256(data)
	return artifact.Artifact{Path: path, Kind: kind, Title: title, Scope: "chat1", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// listedArtifacts is the titles of GET /v1/artifacts?query and its
// X-Total-Count.
func (s *artifactServer) listedArtifacts(query string) string {
	s.t.Helper()
	resp := s.raw("GET", "/v1/artifacts?"+query, "Authorization", "Bearer "+token)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		s.t.Fatalf("%s: %d", query, resp.StatusCode)
	}
	var out Artifacts
	_ = json.NewDecoder(resp.Body).Decode(&out)
	titles := make([]string, len(out.Artifacts))
	for i, a := range out.Artifacts {
		titles[i] = a.Named() + ":" + a.Category
	}
	return resp.Header.Get("X-Total-Count") + " " + strings.Join(titles, ",")
}

// The list is sorted, filtered by category and paged by the server: the
// order and the filter hold over every artifact, not a page. It holds
// documents only: the media are the chats' and the gallery's (11/12,
// still listed 12/12); a diagram is a document.
func TestArtifactsSortedFilteredPaged(t *testing.T) {
	s := artifactAPI(t, false)
	add := func(name, kind, title string) {
		t.Helper()
		if _, err := s.arts.Add(context.Background(), fileArtifact(t, s.dir, name, kind, title)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	add("a.html", artifact.HTML, "Zeta")
	add("b.png", "image", "alfa")
	add("c.md", "markdown", "Èlite")
	add("d.mp4", "video", "spot")
	add("e.mp3", "audio", "voce")
	add("f.mmd", artifact.Mermaid, "flusso")
	add("a.html", artifact.HTML, "Zeta") // changed again: the latest
	for query, want := range map[string]string{
		"":                           "3 Zeta:web,flusso:document,Èlite:document",
		"sort=created":               "3 flusso:document,Èlite:document,Zeta:web",
		"sort=name":                  "3 Èlite:document,flusso:document,Zeta:web",
		"sort=name&limit=2":          "3 Èlite:document,flusso:document",
		"sort=name&offset=2&limit=2": "3 Zeta:web",
		"type=document&sort=name":    "2 Èlite:document,flusso:document",
		"type=web&sort=name":         "1 Zeta:web",
	} {
		if got := s.listedArtifacts(query); got != want {
			t.Errorf("%q: %s, want %s", query, got, want)
		}
	}
	for _, bad := range []string{"sort=type", "type=image", "type=media", "type=video", "type=audio", "type=folder", "limit=0", "offset=-1"} {
		if code, _ := s.do("GET", "/v1/artifacts?"+bad, ""); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

// The files are read for the rows asked, each with its state and version;
// the others are listed unread (28/12: one row asked read them all).
func TestOnlyTheRowsShownAreRead(t *testing.T) {
	s := artifactAPI(t, false)
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		if _, err := s.arts.Add(t.Context(), fileArtifact(t, s.dir, name, "markdown", name)); err != nil {
			t.Fatal(err)
		}
	}
	var got Artifacts
	_, body := s.do("GET", "/v1/artifacts?sort=name&limit=2", "")
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got.Artifacts) != 2 {
		t.Fatalf("%v: %s", err, body)
	}
	all, _, err := s.srv.unreadArtifacts(t.Context(), "")
	if err != nil || len(all.Artifacts) != 3 {
		t.Fatalf("%d, %v", len(all.Artifacts), err)
	}
	if n := readRows(got.Artifacts); n != 2 {
		t.Errorf("%d of the 2 shown were read", n)
	}
	if n := readRows(all.Artifacts); n != 0 {
		t.Errorf("%d were read, none shown", n)
	}
}

// readRows counts those of list whose file was read.
func readRows(list []Artifact) int {
	n := 0
	for _, a := range list {
		if a.State == artifact.Present && a.Version != "" {
			n++
		}
	}
	return n
}

// One artifact reads by its id, as the list has it; another is 404.
func TestArtifactByID(t *testing.T) {
	s := artifactAPI(t, false)
	made, err := s.arts.Add(context.Background(), fileArtifact(t, s.dir, "page.html", artifact.HTML, "Landing"))
	if err != nil {
		t.Fatal(err)
	}
	var one Artifact
	s.json("GET", "/v1/artifacts/"+made.ID, http.StatusOK, &one)
	if one.ID != made.ID || one.Category != "web" || one.State != artifact.Present || one.Version == "" {
		t.Fatalf("%+v", one)
	}
	if code, _ := s.do("GET", "/v1/artifacts/nope", ""); code != http.StatusNotFound {
		t.Errorf("another: %d", code)
	}
}

// One made in a project's chat says its project: a chat started from it
// opens there, with the project's wiki (13/12).
func TestArtifactSaysItsProject(t *testing.T) {
	s := artifactAPI(t, false)
	body, _ := json.Marshal(map[string]string{"profile": "default", "conversation": "chat1", "project": "natale", "input": "make a page"})
	run := s.start(string(body))
	s.until(run.ID, func(x Snapshot) bool { return x.State != Running && x.State != Waiting })
	all := s.list("/v1/artifacts")
	if len(all.Artifacts) != 1 || all.Artifacts[0].Project != "natale" {
		t.Fatalf("%+v", all)
	}
	var one Artifact
	s.json("GET", "/v1/artifacts/"+all.Artifacts[0].ID, http.StatusOK, &one)
	if one.Project != "natale" {
		t.Fatalf("one: %+v", one)
	}
}

// Audit 21/12: a page's version is the files its view takes in, no more,
// no less: a picture it names in a folder below changes it (it went stale
// a day), a file of the folder it does not name leaves it (every preview
// there loaded again for any file written beside).
func TestArtifactHTMLVersionIsWhatItTakesIn(t *testing.T) {
	s := artifactAPI(t, false)
	if err := os.MkdirAll(filepath.Join(s.dir, "img"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeIn(t, s.dir, "img/logo.png", "png-1")
	writeIn(t, s.dir, "page.html", `<img src="img/logo.png"><h1>Hi</h1>`)
	s.ran("chat1", "make a page")
	v1 := s.list("/v1/artifacts").Artifacts[0].Version
	writeIn(t, s.dir, "notes.txt", "not the page's")
	if v := s.list("/v1/artifacts").Artifacts[0].Version; v != v1 {
		t.Fatalf("a file the page does not name changed its version: %q -> %q", v1, v)
	}
	future := time.Now().Add(time.Minute)
	writeIn(t, s.dir, "img/logo.png", "png-2, longer")
	if err := os.Chtimes(filepath.Join(s.dir, "img/logo.png"), future, future); err != nil {
		t.Fatal(err)
	}
	if v := s.list("/v1/artifacts").Artifacts[0].Version; v == v1 {
		t.Fatalf("the picture it names changed, its version stayed %q", v)
	}
}

// Regression: readPage refuses symlinks and FIFOs without blocking or
// following links outside the page's folder.
func TestReadPageRejectsSymlinkAndFIFO(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.html")
	writeIn(t, filepath.Dir(outside), "secret.html", "<h1>secret</h1>")
	dir := t.TempDir()
	link := filepath.Join(dir, "link.html")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, ok := readPage(link); ok {
		t.Fatalf("readPage followed a symlink")
	}
	fifo := filepath.Join(dir, "pipe.html")
	if err := syscallMkfifo(fifo); err != nil {
		t.Skipf("FIFOs unavailable: %v", err)
	}
	done := make(chan bool, 1)
	go func() {
		_, ok := readPage(fifo)
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatalf("readPage opened a FIFO")
		}
	case <-time.After(time.Second):
		t.Fatalf("readPage blocked on a FIFO")
	}
}

// Regression: an HTML page referencing a stylesheet and image that do not
// exist yet still records them in pageTakes so creating them later changes
// pageVersion and invalidates keptPage's max-age cache.
func TestArtifactHTMLVersionTracksMissingAssets(t *testing.T) {
	s := artifactAPI(t, false)
	writeIn(t, s.dir, "page.html", `<link rel="stylesheet" href="style.css"><img src="pic.png"><h1>Hi</h1>`)
	s.ran("chat1", "make a page")
	a1 := s.list("/v1/artifacts").Artifacts[0]
	v1 := a1.Version
	if r := viewWith(s, a1.ID, "?view&v="+v1, ""); r.Header.Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("expected cacheable v1, got %q", r.Header.Get("Cache-Control"))
	}
	writeIn(t, s.dir, "style.css", "h1{color:green}")
	v2 := s.list("/v1/artifacts").Artifacts[0].Version
	if v2 == v1 {
		t.Fatalf("creating style.css did not change pageVersion: %q", v2)
	}
	if r := viewWith(s, a1.ID, "?view&v="+v1, ""); r.Header.Get("Cache-Control") == "private, max-age=86400" {
		t.Fatalf("stale v1 stayed max-age after style.css appeared: %q", r.Header.Get("Cache-Control"))
	}
	writeIn(t, s.dir, "pic.png", "png-data")
	v3 := s.list("/v1/artifacts").Artifacts[0].Version
	if v3 == v2 || v3 == v1 {
		t.Fatalf("creating pic.png did not change pageVersion: v1=%q v2=%q v3=%q", v1, v2, v3)
	}
}

// Regression: artifact ?view responses deny microphone, camera, and
// geolocation via Permissions-Policy as defense in depth.
func TestArtifactViewPermissionsPolicy(t *testing.T) {
	s := artifactAPI(t, false)
	s.ran("chat1", "make a page")
	id := s.list("/v1/artifacts").Artifacts[0].ID
	resp := s.raw("GET", "/v1/artifacts/"+id+"/content?view", "Authorization", "Bearer "+token)
	pp := resp.Header.Get("Permissions-Policy")
	if !strings.Contains(pp, "microphone=()") || !strings.Contains(pp, "camera=()") || !strings.Contains(pp, "geolocation=()") {
		t.Fatalf("missing Permissions-Policy directives: %q", pp)
	}
}

func TestLooksChecksMethod(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/v1/artifacts/1/content", true},
		{http.MethodHead, "/v1/artifacts/1/content", true},
		{http.MethodPost, "/v1/artifacts/1/viewed", true},
		{http.MethodPost, "/v1/artifacts/1/open", true},
		{http.MethodPost, "/v1/artifacts/1/preview", true},
		{http.MethodDelete, "/v1/artifacts/1/preview", false},
		{http.MethodPatch, "/v1/artifacts/1/viewed", false},
		{http.MethodPut, "/v1/artifacts/1/open", false},
		{http.MethodPost, "/v1/artifacts/1", false},
	} {
		r, _ := http.NewRequest(tc.method, tc.path, nil)
		if got := looks(r); got != tc.want {
			t.Errorf("looks(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
