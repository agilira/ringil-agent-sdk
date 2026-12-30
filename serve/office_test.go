// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"

	spreadsheets "github.com/agilira/go-spreadsheets"
)

// officeLibrary is a library's folder, a file of someone's beside it.
func officeLibrary(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "files")
	for name, data := range map[string]string{"docx.mjs": "export{}", "assets/a.js": "1", "x.wasm": "w", "notes.txt": "n", "../secret.mjs": "s"} {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOfficeFilesGivesTheLibraryAlone(t *testing.T) {
	dir := officeLibrary(t)
	if err := os.Symlink(filepath.Join(dir, "..", "secret.mjs"), filepath.Join(dir, "link.mjs")); err != nil {
		t.Skip(err)
	}
	h := NewOfficeFiles(func() string { return dir }, "/o/")
	for path, want := range map[string]int{
		"/o/docx.mjs": 200, "/o/assets/a.js": 200, "/o/x.wasm": 200, "/o/" + officeScript: 200,
		"/o/notes.txt": 404, "/o/": 404, "/o/assets": 404, "/o/none.mjs": 404, "/else/docx.mjs": 404,
		"/o/../secret.mjs": 404, "/o/link.mjs": 404, "/o//docx.mjs": 404,
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = path
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", path, w.Code, want)
		}
		if want == 200 && (w.Header().Get("Access-Control-Allow-Origin") != "*" || w.Header().Get("X-Content-Type-Options") != "nosniff") {
			t.Errorf("%s: %v", path, w.Header())
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/o/docx.mjs", nil))
	if w.Code != 404 {
		t.Errorf("POST: %d", w.Code)
	}
	w = httptest.NewRecorder()
	NewOfficeFiles(func() string { return "" }, "/o/").ServeHTTP(w, httptest.NewRequest("GET", "/o/docx.mjs", nil))
	if w.Code != 404 {
		t.Errorf("not installed: %d", w.Code)
	}
}

// The page holds the file, reaches the library and the typefaces, and has
// no origin; what the file says ends no element of it.
func TestOfficePage(t *testing.T) {
	data := []byte("</script><script>evil()</script>")
	page := string(officePage(`a"b.XLSX`, data, nil, "http://127.0.0.1:1/o/", "http://127.0.0.1:1/p/", 0))
	assertContainsAll(t, page, `data-kind="xlsx"`, base64.StdEncoding.EncodeToString(data), `src="http://127.0.0.1:1/o/`+officeScript+`"`)
	if strings.Contains(page, "evil") || strings.Contains(page, "data-pages") {
		t.Error("the file is in the page as itself, or it is read as a picture")
	}
	if !strings.Contains(string(officePage("a.docx", data, nil, "/o/", "", 3)), `data-pages="3"`) {
		t.Error("no pages")
	}
	if none := string(officePage("a.docx", data, nil, "", "", 0)); !strings.Contains(none, "missing") {
		t.Error(none)
	}
	if large := string(officePage("a.docx", make([]byte, MaxOffice+1), nil, "/o/", "", 0)); !strings.Contains(large, "large") || len(large) > 1000 {
		t.Error("a file too large is in its page")
	}
}

func assertContainsAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestOfficePolicy(t *testing.T) {
	policy := officePolicy("http://127.0.0.1:1/o/", "http://127.0.0.1:1/p/", "")
	assertContainsAll(t, policy, "sandbox allow-scripts;", "default-src 'none'")
	if strings.Contains(policy, "allow-same-origin") || strings.Contains(strings.Split(policy, "script-src")[1], "'unsafe-inline' 'wasm") {
		t.Error(policy)
	}
}

// When Office Viewer is installed and the file exceeds MaxOffice, the CSP
// must allow the inline script in officeSays("large") instead of stalling on Loading.
func TestOfficeViewLargeAllowsInlineScript(t *testing.T) {
	dir := officeLibrary(t)
	s := &Server{office: NewOfficeFiles(func() string { return dir }, "/o/"), pageFonts: NewPageFonts(nil, "/p/")}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "http://127.0.0.1:1/x?view", nil)
	page := string(s.officeView(w.Header(), r, "big.docx", make([]byte, MaxOffice+1)))
	csp := w.Header().Get("Content-Security-Policy")
	assertContainsAll(t, csp, "sandbox allow-scripts;", "script-src 'unsafe-inline'")
	assertContainsAll(t, page, "{large:true}")
}

func TestOfficeFormat(t *testing.T) {
	for name, want := range map[string]string{"a.docx": "docx", "A.DOCM": "docx", "a.xlsx": "xlsx", "a.xlsm": "xlsx", "a.pptx": "pptx", "a.pptm": "pptx", "a.doc": "", "docx": ""} {
		kind, _ := artifact.KindOf(name, "")
		if got := officeFormat(name); got != want || (want != "") != (kind == artifact.Office) {
			t.Errorf("%s: %q, kind %s", name, got, kind)
		}
	}
}

// An Office file is shown in its page, and downloaded as itself; the
// library is given without a session, on this computer's name alone.
func TestOfficeArtifact(t *testing.T) {
	dir := officeLibrary(t)
	s := artifactAPIWith(t, false, func(cfg *Config) { cfg.Office = func() string { return dir } })
	a := addOfficeArtifact(t, s, "list.xlsx", "List")
	view := s.raw("GET", "/v1/artifacts/"+a.ID+"/content?view", "Authorization", "Bearer "+token)
	page := body2(view)
	assertContainsAll(t, view.Header.Get("Content-Security-Policy"), "sandbox allow-scripts;")
	assertContainsAll(t, page, base64.StdEncoding.EncodeToString([]byte("list.xlsx")))
	if view.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("content-type: %v", view.Header)
	}
	if got := s.raw("GET", officePath(token)+"docx.mjs"); got.StatusCode != http.StatusOK || body2(got) != "export{}" {
		t.Error("the library is not given", got.StatusCode)
	}
	down := s.raw("GET", "/v1/artifacts/"+a.ID+"/content?download", "Authorization", "Bearer "+token)
	if body2(down) != "list.xlsx" || !strings.HasPrefix(down.Header.Get("Content-Disposition"), "attachment") {
		t.Error("not downloaded as itself")
	}
}

func addOfficeArtifact(t *testing.T, s *artifactServer, name, title string) artifact.Artifact {
	t.Helper()
	a := fileArtifact(t, s.dir, name, artifact.Office, title)
	a.Scope = "c1"
	a, err := s.arts.Add(t.Context(), a)
	if err != nil || a.Kind != artifact.Office {
		t.Fatal(a, err)
	}
	return a
}

// A missing Office artifact requested with ?view returns the HTML
// postMessage page instead of raw JSON behind a stuck Loading overlay.
func TestOfficeArtifactMissingView(t *testing.T) {
	dir := officeLibrary(t)
	s := artifactAPIWith(t, false, func(cfg *Config) { cfg.Office = func() string { return dir } })
	a := addOfficeArtifact(t, s, "gone.docx", "Gone")
	if err := os.Remove(a.Path); err != nil {
		t.Fatal(err)
	}
	view := s.raw("GET", "/v1/artifacts/"+a.ID+"/content?view", "Authorization", "Bearer "+token)
	body := body2(view)
	if view.StatusCode != http.StatusNotFound || view.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("got %d %v %s", view.StatusCode, view.Header, body)
	}
	assertContainsAll(t, view.Header.Get("Content-Security-Policy"), "sandbox allow-scripts;", "script-src 'unsafe-inline'")
	assertContainsAll(t, body, "{gone:true}")
}

// drawPreview rejects an Office file over MaxOffice without calling Draw.
func TestOfficePreviewTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.docx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxOffice + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	called := false
	s := &Server{cfg: Config{Draw: func(context.Context, ToDraw) (image.Image, error) {
		called = true
		return nil, nil
	}}}
	a := artifact.Artifact{Path: path, Kind: artifact.Office}
	if _, err := s.drawPreview(t.Context(), a, ""); err == nil {
		t.Fatal("expected error for oversized Office file")
	}
	if called {
		t.Fatal("Draw was called for oversized Office file")
	}
}

func newSentTest(t *testing.T) (*Server, string, string, func(string) agent.Part, func(agent.Part) *httptest.ResponseRecorder) {
	t.Helper()
	dir := officeLibrary(t)
	uploads := t.TempDir()
	s := &Server{cfg: Config{Uploads: uploads, Office: func() string { return dir }}, office: NewOfficeFiles(func() string { return dir }, "/o/"), pageFonts: NewPageFonts(nil, "/p/")}
	batch := newBatch()
	sent := func(name string) agent.Part {
		at := filepath.Join(uploads, batch, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("PK "+name), 0o600); err != nil {
			t.Fatal(err)
		}
		return agent.Part{Type: agent.PartContext, Source: attachedFile, Text: "The user attached a file.\nPath: " + at + "\nSize: 3 bytes"}
	}
	view := func(p agent.Part) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1:1/x?view", nil)
		s.viewSent(w, r, p)
		return w
	}
	return s, dir, filepath.Join(uploads, batch), sent, view
}

// A file sent is shown when it is a PDF or an Office file, still where it
// was sent; nothing else is.
func TestViewSent(t *testing.T) {
	_, _, _, sent, view := newSentTest(t)
	w := view(sent("a.docx"))
	assertContainsAll(t, w.Body.String(), `data-kind="docx"`)
	assertContainsAll(t, w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;")
	if w.Code != 200 {
		t.Errorf("docx: %d %v", w.Code, w.Header())
	}
	if w := view(sent("a.pdf")); w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || w.Body.String() != "PK a.pdf" {
		t.Errorf("pdf: %d %v", w.Code, w.Header())
	}
	if w := view(agent.Part{Type: agent.PartDocument, MIME: "application/pdf", Data: []byte("%PDF")}); w.Code != 200 || w.Body.String() != "%PDF" {
		t.Errorf("pdf in the message: %d", w.Code)
	}
}

func TestViewSentRefused(t *testing.T) {
	_, dir, batchDir, sent, view := newSentTest(t)
	gone := sent("b.docx")
	if err := os.Remove(filepath.Join(batchDir, "b.docx")); err != nil {
		t.Fatal(err)
	}
	outside := agent.Part{Type: agent.PartContext, Source: attachedFile, Text: "x\nPath: " + filepath.Join(dir, "docx.mjs")}
	for name, p := range map[string]agent.Part{
		"html": sent("a.html"), "zip": sent("a.zip"), "gone": gone, "outside": outside,
		"video": {Type: agent.PartVideo, MIME: "video/mp4", Data: []byte("x")},
	} {
		if w := view(p); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}

// Chrome's engine, the app's on Windows, starts no module worker in a page
// of no origin (29/12: no Office file opened there): each is a plain one
// that imports the library's, and the policy lets it.
func TestOfficeWorkersStartInChrome(t *testing.T) {
	if !strings.Contains(officeJS, `super(own, { ...how, type: "classic" })`) || !strings.Contains(officeJS, "import(${JSON.stringify(url)})") {
		t.Error("a worker that is a module of its own")
	}
	if p := officePolicy("http://a/o/", "http://a/p/", "n"); !strings.Contains(p, "script-src 'nonce-n' blob: http://a/o/ ") || !strings.Contains(p, "worker-src blob:") {
		t.Error(p)
	}
}

// The folder files are sent to may be reached by a link (a Mac's temporary
// one, a Documents moved elsewhere): they are shown all the same (CI 29/12).
func TestViewSentThroughALinkedFolder(t *testing.T) {
	s, _, batchDir, sent, view := newSentTest(t)
	uploads := filepath.Dir(batchDir)
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(uploads, linked); err != nil {
		t.Skip("no links here:", err)
	}
	p := sent("a.pdf")
	p.Text = strings.ReplaceAll(p.Text, uploads, linked)
	s.cfg.Uploads = linked
	if w := view(p); w.Code != http.StatusOK || w.Body.String() != "PK a.pdf" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
}

func sampleWorkbook(t *testing.T) []byte {
	t.Helper()
	f := spreadsheets.NewFile()
	if err := f.SetSheetCol("Sheet1", "A1", &[]int{40, 2}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellFormula("Sheet1", "A3", "SUM(A1:A2)"); err != nil {
		t.Fatal(err)
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A workbook written with no result is shown with its totals (the library
// works out none); one that is whole, or no workbook, is as it is.
func TestOfficeShowsTheTotals(t *testing.T) {
	raw := sampleWorkbook(t)
	out := withResults(t.Context(), "conti.xlsx", raw)
	g, err := spreadsheets.OpenReader(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := g.GetCellValue("Sheet1", "A3"); v != "42" {
		t.Errorf("total %q", v)
	}
	if !bytes.Equal(withResults(t.Context(), "conti.xlsx", out), out) || !bytes.Equal(withResults(t.Context(), "conti.docx", raw), raw) || string(withResults(t.Context(), "conti.xlsx", []byte("no"))) != "no" {
		t.Error("a file that needs nothing is changed")
	}
}

func TestOfficeWithResultsCanceledAndMissing(t *testing.T) {
	raw := sampleWorkbook(t)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := withResults(canceled, "conti.xlsx", raw); !bytes.Equal(got, raw) {
		t.Error("canceled context still recalculated workbook")
	}
	if none := string(officePage("conti.xlsx", raw, nil, "", "", 0)); !strings.Contains(none, "missing") {
		t.Errorf("missing office viewer: %s", none)
	}
}
