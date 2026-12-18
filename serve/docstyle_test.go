// docstyle_test.go: a document's style read and written from the app
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/docstyle"
	"github.com/agilira/ringil-agent-sdk/revision"
)

type styleRead struct {
	Style   docstyle.Style `json:"style"`
	Version string         `json:"version"`
}

func (d *docServer) style() styleRead {
	d.t.Helper()
	var s styleRead
	d.json("GET", "/v1/artifacts/"+d.doc.ID+"/style", http.StatusOK, &s)
	return s
}

func (d *docServer) putStyle(body, version string) (int, string) {
	d.t.Helper()
	h := []string{"Content-Type", "application/json"}
	if version != "" {
		h = append(h, "If-Match", version)
	}
	return d.do("PUT", "/v1/artifacts/"+d.doc.ID+"/style", body, h...)
}

func (d *docServer) styleFile() string {
	d.t.Helper()
	data, err := os.ReadFile(revision.StyleOf(d.doc.Path))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		d.t.Fatal(err)
	}
	return string(data)
}

// A document with no style is laid out with the default.
func TestADocumentWithNoStyleHasTheDefault(t *testing.T) {
	d := docAPI(t)
	s := d.style()
	if s.Style != docstyle.Default() || s.Version == "" {
		t.Fatalf("%+v", s)
	}
}

// What the app changes is written over what the style says, the rest
// kept as it was (the agent's colours stay; no default written in), as
// a step of the person's, which Back takes away.
func TestTheAppChangesOnlyWhatItSays(t *testing.T) {
	d := docAPI(t)
	if err := os.WriteFile(revision.StyleOf(d.doc.Path), []byte(`{"colors":{"accent":"#8a3b12"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := d.style()
	code, body := d.putStyle(`{"fonts":{"body":"Inter","size":11}}`, before.Version)
	if code != http.StatusOK {
		t.Fatal(code, body)
	}
	var got struct{ Version string }
	_ = json.Unmarshal([]byte(body), &got)
	after := d.style()
	if after.Style.Fonts.Body != "Inter" || after.Style.Fonts.Size != 11 || after.Style.Colors.Accent != "#8a3b12" || after.Version != got.Version {
		t.Fatalf("%+v %q", after, body)
	}
	onlyWhatWasSaid(t, d.styleFile())
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/back", http.StatusOK, nil)
	if s := d.style(); s.Style.Fonts.Body != docstyle.DefaultTypeface || s.Style.Colors.Accent != "#8a3b12" {
		t.Fatalf("back kept the change: %+v", s.Style.Fonts)
	}
}

// onlyWhatWasSaid: the file holds the agent's colour and the two fonts'
// values the app sent, no default written in.
func onlyWhatWasSaid(t *testing.T, file string) {
	t.Helper()
	var raw map[string]map[string]any
	if err := json.Unmarshal([]byte(file), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 2 || len(raw["fonts"]) != 2 || raw["colors"]["accent"] != "#8a3b12" {
		t.Fatalf("more than was said written: %s", file)
	}
}

// The first change makes the style's file; the text is never touched.
func TestTheFirstChangeMakesTheStyle(t *testing.T) {
	d := docAPI(t)
	text := d.text()
	if code, body := d.putStyle(`{"fonts":{"code":"JetBrains Mono"}}`, d.style().Version); code != http.StatusOK {
		t.Fatal(code, body)
	}
	if !strings.Contains(d.styleFile(), `"JetBrains Mono"`) || d.text() != text {
		t.Fatalf("%q %q", d.styleFile(), d.text())
	}
}

// A change over a style changed since it was read (the agent's) is
// refused with the version now; without the version read, it is asked.
func TestAChangeOverANewerStyleIsRefused(t *testing.T) {
	d := docAPI(t)
	old := d.style().Version
	if err := os.WriteFile(revision.StyleOf(d.doc.Path), []byte(`{"fonts":{"body":"Lora"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, body := d.putStyle(`{"fonts":{"body":"Inter"}}`, old)
	var c struct{ Version string }
	_ = json.Unmarshal([]byte(body), &c)
	if code != http.StatusConflict || c.Version != d.style().Version {
		t.Fatal(code, body)
	}
	if code, _ := d.putStyle(`{"fonts":{"body":"Inter"}}`, ""); code != http.StatusPreconditionRequired {
		t.Fatal(code)
	}
	if d.style().Style.Fonts.Body != "Lora" {
		t.Fatal("overwritten")
	}
}

// A value the style refuses is said by its place, nothing written.
func TestAWrongStyleIsRefused(t *testing.T) {
	d := docAPI(t)
	v := d.style().Version
	for _, bad := range []string{`{"fonts":{"size":40}}`, `{"fonts":{"bodi":"Inter"}}`, `[]`, `not json`, `{"fonts":{"size":{"x":null}}}`, `{"fonts":{"size":11}} {"fonts":{"size":12}}`} {
		code, body := d.putStyle(bad, v)
		if code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, code, body)
		}
	}
	big := `{"fonts":{"body":"` + strings.Repeat("a", maxStylePatch) + `"}}`
	if code, body := d.putStyle(big, v); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a change too large: %d %s", code, body)
	}
	if d.styleFile() != "" {
		t.Fatalf("written: %s", d.styleFile())
	}
}

// A setting put back to null is the default's again, gone from the file
// (a JSON merge patch, RFC 7386).
func TestNullPutsTheDefaultBack(t *testing.T) {
	d := docAPI(t)
	if code, body := d.putStyle(`{"fonts":{"body":"Inter","code":"Fira Code"}}`, d.style().Version); code != http.StatusOK {
		t.Fatal(code, body)
	}
	if code, body := d.putStyle(`{"fonts":{"body":null}}`, d.style().Version); code != http.StatusOK {
		t.Fatal(code, body)
	}
	if s := d.style().Style.Fonts; s.Body != docstyle.DefaultTypeface || s.Code != "Fira Code" || strings.Contains(d.styleFile(), "Inter") {
		t.Fatalf("%+v %s", s, d.styleFile())
	}
}

// Each change from the bar is its own step: Back takes the last alone,
// never the writing before it.
func TestBackTakesOneStyleChangeAway(t *testing.T) {
	d := docAPI(t)
	if code, body := d.put("# Preventivo\n\nscritto\n", d.version()); code != http.StatusOK {
		t.Fatal(code, body)
	}
	for _, p := range []string{`{"fonts":{"body":"Inter"}}`, `{"fonts":{"size":11}}`} {
		if code, body := d.putStyle(p, d.style().Version); code != http.StatusOK {
			t.Fatal(code, body)
		}
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/back", http.StatusOK, nil)
	if f := d.style().Style.Fonts; f.Body != "Inter" || f.Size != 12 || !strings.Contains(d.text(), "scritto") {
		t.Fatalf("%+v %q", f, d.text())
	}
	d.json("POST", "/v1/artifacts/"+d.doc.ID+"/back", http.StatusOK, nil)
	if f := d.style().Style.Fonts; f.Body != docstyle.DefaultTypeface || !strings.Contains(d.text(), "scritto") {
		t.Fatalf("%+v %q", f, d.text())
	}
}
