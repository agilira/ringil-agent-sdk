// fonts_test.go: the typefaces for the app's picker
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/fonts"
)

// fakeGoogle answers css2 with one file of its own, and the file.
func fakeGoogle(t *testing.T) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/css2" {
			_, _ = fmt.Fprintf(w, "@font-face {\n  font-family: 'Inter';\n  src: url(%s/s/inter.woff2) format('woff2');\n}\n", srv.URL)
			return
		}
		_, _ = w.Write([]byte("wOF2 a font"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fontAPI(t *testing.T, keep bool) *artifactServer {
	return artifactAPIWith(t, false, func(cfg *Config) {
		if keep {
			g := fakeGoogle(t)
			cfg.Fonts = &fonts.Cache{Dir: t.TempDir(), API: g.URL + "/css2", Files: g.URL + "/s/"}
		}
	})
}

// The picker lists the computer's typefaces and Google's; a family's
// CSS points at this server, whose file is the font.
func TestThePickersTypefacesAndAFamilysFiles(t *testing.T) {
	s := fontAPI(t, true)
	var list struct{ System, Google []fonts.Family }
	s.json("GET", "/v1/fonts", http.StatusOK, &list)
	if len(list.Google) < 1500 || list.System == nil {
		t.Fatalf("%d google, system %v", len(list.Google), list.System == nil)
	}
	code, css := s.do("GET", "/v1/fonts/css?family=Inter", "")
	if code != http.StatusOK || !strings.Contains(css, "url(/v1/fonts/file/inter/") {
		t.Fatal(code, css)
	}
	_, rest, _ := strings.Cut(css, "url(")
	path, _, _ := strings.Cut(rest, ")")
	code, font := s.do("GET", path, "")
	if code != http.StatusOK || font != "wOF2 a font" {
		t.Fatal(code, font)
	}
	if code, css := s.do("GET", "/v1/fonts/css?family=Inter&preview", ""); code != http.StatusOK || !strings.Contains(css, "Inter preview") {
		t.Fatal(code, css)
	}
}

// A family not Google's, or a file its CSS did not name, is not found;
// without a cache, only the computer's are listed.
func TestOnlyGooglesFamiliesAndWithoutACache(t *testing.T) {
	s := fontAPI(t, true)
	for _, p := range []string{"/v1/fonts/css?family=Comic+Sans+MS", "/v1/fonts/file/inter/000000000000000000000000.woff2", "/v1/fonts/file/inter/..%2Ffiles.json"} {
		if code, body := s.do("GET", p, ""); code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", p, code, body)
		}
	}
	bare := fontAPI(t, false)
	var list struct{ Google []fonts.Family }
	bare.json("GET", "/v1/fonts", http.StatusOK, &list)
	if len(list.Google) != 0 {
		t.Fatal("Google's listed without a cache")
	}
	if code, _ := bare.do("GET", "/v1/fonts/css?family=Inter", ""); code != http.StatusNotFound {
		t.Fatal(code)
	}
}
