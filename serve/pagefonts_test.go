// pagefonts_test.go: tests of pagefonts.go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/fonts"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func fakeFonts(t *testing.T) *fonts.Cache {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/css2" {
			_, _ = w.Write([]byte("wOF2"))
			return
		}
		name, _, _ := strings.Cut(r.URL.Query().Get("family"), ":")
		_, _ = fmt.Fprintf(w, "@font-face {\n  font-family: '%s';\n  src: url(%s/s/a.woff2) format('woff2');\n}\n", name, srv.URL)
	}))
	t.Cleanup(srv.Close)
	return &fonts.Cache{Dir: t.TempDir(), API: srv.URL + "/css2", Files: srv.URL + "/s/", Route: fontRoute}
}

// at is where the pages of these tests find their typefaces.
const at = "http://127.0.0.1:9/k/"

func TestWithFonts(t *testing.T) {
	const google, here = "https://fonts.googleapis.com/css2?family=", at + "fonts.googleapis.com/css2?family="
	for name, c := range map[string]struct {
		page     string
		has, not []string
	}{
		"link":              {`<link rel="preconnect" href="https://fonts.googleapis.com"><link id=gf href="` + google + `Lora:wght@400;700&amp;family=Inter" rel="stylesheet"><p>x`, []string{`"https://fonts.googleapis.com"><link id=gf href="` + here + `Lora:wght@400;700&amp;family=Inter" rel="stylesheet"><p>x`}, []string{google, "<script>"}},
		"unquoted":          {`<LINK rel=stylesheet href=//fonts.googleapis.com/css?family=Lora>`, []string{`<LINK rel=stylesheet href=` + at + `fonts.googleapis.com/css?family=Lora>`}, nil},
		"an arrow before":   {`<link onload="a(()=>{this.media='all'})" title="x href='b'" href='` + google + `Lora' rel=stylesheet>`, []string{`<link onload="a(()=>{this.media='all'})" title="x href='b'" href='` + here + `Lora' rel=stylesheet>`}, nil},
		"imports":           {"<style>@import url('" + google + "Lora') screen;\n@import\"" + google + "Inter\";@import/**/url(" + google + "Jost);@import url(altro.css);b{color:red}</style><p>", []string{"<style>@import url('" + here + "Lora') screen;\n@import\"" + here + "Inter\";@import/**/url(" + here + "Jost);@import url(altro.css);b{color:red}</style><p>"}, nil},
		"no space":          {`<link rel="stylesheet"href="` + google + `Lora">`, []string{`<link rel="stylesheet"href="` + here + `Lora">`}, nil},
		"icons":             {`<link href="https://fonts.googleapis.com/icon?family=Material+Icons" rel=stylesheet>`, []string{at + "fonts.googleapis.com/icon?family=Material+Icons"}, nil},
		"a comment":         {`<style>/* @import url('` + google + `Lora') */ body{color:red}</style>`, []string{google}, []string{here}},
		"a comment, a text": {`<!-- <link href="` + google + `Lora"> --><textarea><link href="` + google + `Lora"></textarea><p>` + google + `</p>`, []string{google}, []string{here}},
		"others":            {`<link rel=stylesheet href="https://evil.example/fonts.googleapis.com/css2?family=Lora"><style>@import "b.css";</style>`, []string{`"https://evil.example/fonts`, `@import "b.css"`}, []string{here}},
		"a page within":     {`<iframe title="srcdoc='x'" srcdoc='<link rel=stylesheet href="` + google + `Lora&amp;family=Inter"><p title="a&amp;b">'></iframe><iframe srcdoc='<p title="x">'>`, []string{`srcdoc="<link rel=stylesheet href=&quot;` + here + `Lora&amp;family=Inter&quot;><p title=&quot;a&amp;b&quot;>"></iframe><iframe srcdoc='<p title="x">'>`}, []string{google}},
		"a script":          {"\ufeff<!-- x --><!doctype html>\n<html lang=it data-a='>'><head class=b>\n<script>l.href=\"" + google + "Lora\"</script>", []string{"<head class=b><script>(function pageFonts(to) {", `})("` + at + `fonts.googleapis.com/")</script>` + "\n<script>l.href=\"" + google}, nil},
		"its own policy":    {`<meta content="default-src 'none'; style-src 'unsafe-inline' https://fonts.googleapis.com;font-src https:; img-src https:" http-equiv=Content-Security-Policy><meta name=x content="style-src https:">`, []string{`https://fonts.googleapis.com ` + at + `;font-src https: ` + at + `; img-src https:" http`, `<meta name=x content="style-src https:">`}, nil},
		"a script beside":   {`<script src="data:text/javascript;base64,` + base64.StdEncoding.EncodeToString([]byte("fonts.googleapis.com")) + `"></script>`, []string{"<script>(function pageFonts"}, nil},
		"an attribute":      {`<header onclick="l.href='` + google + `'">`, []string{`</script><header onclick="l.href='` + google}, nil},
		"script of others":  {`<script>s="fonts.google.com"</script><link rel=stylesheet href="` + google + `Lora">`, []string{here}, []string{"pageFonts"}},
	} {
		got := string(withFonts([]byte(c.page), at))
		hasNot(t, name, got, c.has, c.not)
		if strings.Count(got, "\n") != strings.Count(c.page, "\n") {
			t.Errorf("%s: its lines moved", name)
		}
	}
	page := `<link rel=stylesheet href="` + google + `Lora"><script>"fonts.googleapis.com"</script>`
	if got := string(withFonts([]byte(page), "")); got != page {
		t.Errorf("no fonts kept: %s", got)
	}
}

// askingFonts is a server with fonts, asked as a page of no origin does.
func askingFonts(t *testing.T) (*Server, func(method, host, path string) *httptest.ResponseRecorder) {
	s, err := New(Config{Token: token, NoStore: true, Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Fonts: fakeFonts(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, func(method, host, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		r.Header.Set("Origin", "null")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
}

// A page finds its typefaces without a session, at its path alone, by the
// loopback's name.
func TestPageFonts(t *testing.T) {
	s, ask := askingFonts(t)
	own := s.pageFonts.path
	const lora = "fonts.googleapis.com/css2?family=Lora:wght@400;700&family=Open+Sans"
	css := ask("GET", "127.0.0.1:1", own+lora)
	file := regexp.MustCompile(`url\((` + own + `lora/[0-9a-f]+\.woff2)\)`).FindStringSubmatch(css.Body.String())
	if css.Code != 200 || file == nil || css.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(css.Body.String(), "'Open Sans'") || css.Header().Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("%d %v %s", css.Code, css.Header(), css.Body)
	}
	if f := ask("GET", "127.0.0.1:1", file[1]); f.Code != 200 || f.Header().Get("Access-Control-Allow-Origin") != "*" || f.Body.String() != "wOF2" {
		t.Errorf("its file: %d %v", f.Code, f.Header())
	}
}

func TestPageFontsWithoutTheNetwork(t *testing.T) {
	s, ask := askingFonts(t)
	own, lora := s.pageFonts.path, "fonts.googleapis.com/css2?family=Lora"
	s.pageFonts.kept = &fonts.Cache{Dir: t.TempDir(), API: "http://127.0.0.1:1/css2"}
	if w := ask("GET", "127.0.0.1", own+lora); w.Code != http.StatusBadGateway || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("no network: %d %v", w.Code, w.Header())
	}
}

// What is not its typefaces is not given.
func TestPageFontsAlone(t *testing.T) {
	s, ask := askingFonts(t)
	own, lora := s.pageFonts.path, "fonts.googleapis.com/css2?family=Lora"
	for _, x := range [][3]string{
		{"GET", "evil.example", own + lora}, {"POST", "127.0.0.1", own + lora}, {"GET", "127.0.0.1", "/v1/pagefonts/0/" + lora},
		{"GET", "127.0.0.1", own + "fonts.googleapis.com/css2?family=Nessuno"}, {"GET", "127.0.0.1", own + "lora/../../runs"},
		{"GET", "127.0.0.1", own + "runs"}, {"GET", "127.0.0.1", "/v1/runs"}, {"GET", "127.0.0.1", own},
	} {
		if w := ask(x[0], x[1], x[2]); w.Code < 400 && w.Code/100 != 3 {
			t.Errorf("%v: %d %s", x, w.Code, w.Body)
		}
	}
}

func TestPagePolicy(t *testing.T) {
	if got := pagePolicy(at); strings.Count(got, at) != 2 || !strings.Contains(got, "style-src 'unsafe-inline' "+at+";") || !strings.HasSuffix(got, "font-src data: "+at) || pagePolicy("") != pageCSP {
		t.Error(got)
	}
	s := &Server{cfg: Config{Fonts: &fonts.Cache{}}, pageFonts: NewPageFonts(nil, "/k/")}
	r := httptest.NewRequest("GET", "/", nil)
	for host, want := range map[string]string{"127.0.0.1:9": at, "[::1]:9": "http://[::1]:9/k/", "evil.example:8080": "", "x; script-src *": "", "": ""} {
		if r.Host = host; s.fontsAt(r) != want {
			t.Errorf("%q: %q", host, s.fontsAt(r))
		}
	}
}

func TestWithFontsBoundsSrcdocDepth(t *testing.T) {
	inner := `<link rel=stylesheet href="https://fonts.googleapis.com/css2?family=Lora">`
	page := inner
	for range maxSrcdocDepth + 3 {
		page = `<iframe srcdoc="` + inQuotes.Replace(page) + `"></iframe>`
	}
	got := string(withFonts([]byte(page), at))
	// Deepest iframe beyond maxSrcdocDepth keeps the original Google Fonts URL
	if !strings.Contains(got, "fonts.googleapis.com/css2?family=Lora") {
		t.Fatalf("expected nested srcdoc beyond depth limit to be left alone")
	}
	if strings.Contains(got, at+"fonts.googleapis.com/css2?family=Lora") {
		t.Fatalf("expected deepest srcdoc beyond depth limit not to be rewritten: %s", got)
	}
}

func hasNot(t *testing.T, name, got string, has, not []string) {
	t.Helper()
	for _, want := range has {
		if !strings.Contains(got, want) {
			t.Errorf("%s: no %q in %s", name, want, got)
		}
	}
	for _, bad := range not {
		if strings.Contains(got, bad) {
			t.Errorf("%s: %q in %s", name, bad, got)
		}
	}
}
