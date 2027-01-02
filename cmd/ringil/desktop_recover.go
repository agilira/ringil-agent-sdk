//go:build desktop

// desktop_recover.go: the window's door: the one address it opens, and what
// it finds there, at the start and when its page fell
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/pagewatch"
)

// The window never opens the app itself, whose sign-in link works once, but
// a door of this process. The door's page asks for the app and goes to it;
// until the app's page comes, it is what the person sees. Whoever brings the
// window back after a fall (Wails on Windows, pagewatch elsewhere) brings it
// to the door, and an opening nobody here asked for is a fall: one rule, in
// one place.
//
// A page that falls comes back by itself where it was. Falls are counted in
// time, whatever loaded between them: fallen again within sameFileIn with the
// same file open, it comes back with that file closed; maxFalls of them
// within fallsIn, it does not come back by itself (the door asks): time for
// pages that stop as they are opened too, a minute each (pageIn).
const (
	maxFalls   = 3
	fallsIn    = 5 * time.Minute
	sameFileIn = 10 * time.Minute
)

// The page's messages, the window's key after each: where it is (then its
// pagePlace), and the door's Close.
const (
	herePrefix  = "ringil:here:"
	closePrefix = "ringil:close:"
)

// pagePlace is where the page is: its address, and the file open in it.
type pagePlace struct {
	Path string `json:"path"`
	File string `json:"file"`
	Kind string `json:"kind"`           // the file's: its extension
	Said string `json:"said,omitempty"` // which message this is (order)
}

// knownKinds are the files' kinds written down as they are (fallNote).
var knownKinds = []string{"pdf", "docx", "xlsx", "pptx", "doc", "xls", "ppt", "odt", "ods", "odp", "csv", "html", "md", "txt", "json",
	"svg", "png", "jpg", "jpeg", "webp", "gif", "mp4", "webm", "mp3", "wav"}

type pageFall struct {
	At   time.Time `json:"at"`
	File string    `json:"file"`
}

// door is the window's.
type door struct {
	key    string
	now    func() time.Time
	app    string                      // the app's address
	relink func() (string, error)      // a sign-in link to it
	looks  func() (lang, theme string) // light, dark, else the system's
	close  func()                      // the window
	fallen func(pagePlace)             // told of each fall

	mu     sync.Mutex
	order  order
	place  pagePlace
	falls  []pageFall
	due    bool // the next opening was asked for here
	closed bool // the page comes back with its file closed
	noted  bool // the fall to come was told already, by the program before
}

// serve opens the door beside the app; its address, and how to shut it. An
// address of its own, as the app may be another process's, or not answer.
func (d *door) serve() (string, func(), error) {
	u, err := url.Parse(d.app)
	if err != nil {
		return "", nil, err
	}
	l, err := net.Listen("tcp", net.JoinHostPort(u.Hostname(), "0"))
	if err != nil {
		return "", nil, err
	}
	mux := http.NewServeMux()
	at := "/" + d.key + "/"
	mux.HandleFunc("GET "+at+"{$}", d.page)
	mux.HandleFunc("GET "+at+"ready", d.ready)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	return "http://" + l.Addr().String() + at, func() { _ = srv.Close() }, nil
}

// expect says that the next opening is asked for here: no fall.
func (d *door) expect() {
	d.mu.Lock()
	d.due = true
	d.mu.Unlock()
}

// watch has the page of w brought back to the door, at link; gone is told
// first.
func (d *door) watch(wa *application.App, w *application.WebviewWindow, link string, gone func()) {
	pagewatch.Watch(w, func() {
		gone()
		if wa.Context().Err() == nil { // not the window closing
			go w.SetURL(link)
		}
	})
}

// asked takes the page's messages, its key's only: an artifact's frame
// reaches the channel too.
func (d *door) asked(m string) {
	if said, ok := d.mine(m, herePrefix); ok {
		d.here(said)
	}
	if _, ok := d.mine(m, closePrefix); ok {
		d.close()
	}
}

func (d *door) mine(m, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(m, prefix)
	if !ok || d.key == "" || len(rest) < len(d.key) || subtle.ConstantTimeCompare([]byte(rest[:len(d.key)]), []byte(d.key)) != 1 {
		return "", false
	}
	return rest[len(d.key):], true
}

// here keeps the page's place: a path of the app's own only.
func (d *door) here(said string) {
	var p pagePlace
	if json.Unmarshal([]byte(said), &p) != nil {
		return
	}
	u, err := url.Parse(p.Path)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") {
		return
	}
	p.Path = u.EscapedPath()
	if p.Kind != "" && !slices.Contains(knownKinds, p.Kind) {
		p.Kind = "other" // what follows a name's last point may be its words
	}
	d.mu.Lock()
	if d.order.next(p.Said) {
		d.place = p
	}
	d.mu.Unlock()
}

// opened counts an opening of the door: false when the page fell too often
// to go on by itself.
func (d *door) opened() bool {
	d.mu.Lock()
	d.closed = false
	due, noted, place := d.due, d.noted, d.place
	d.due, d.noted = false, false
	if !due && !noted {
		d.fell()
	}
	goesOn := due || d.judged()
	d.mu.Unlock()
	if !due && !noted && d.fallen != nil {
		d.fallen(place)
	}
	return goesOn
}

// fell adds a fall now, to the place it was in.
func (d *door) fell() {
	d.falls = append(d.falls, pageFall{At: d.now(), File: d.place.File})
	if len(d.falls) > 2*maxFalls { // the older ones say nothing more
		d.falls = d.falls[1:]
	}
}

// judged says what follows the last fall: its file closed when it is not
// its first, and false when they were too many.
func (d *door) judged() bool {
	now, last, recent := d.now(), len(d.falls)-1, 1
	file := d.falls[last].File
	for _, f := range d.falls[:last] {
		if file != "" && f.File == file && now.Sub(f.At) < sameFileIn {
			d.closed = true
		}
		if now.Sub(f.At) < fallsIn {
			recent++
		}
	}
	return recent < maxFalls
}

// often is whether it fell too many times just now, whatever was done.
func (d *door) often() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	recent := 0
	for _, f := range d.falls {
		if d.now().Sub(f.At) < fallsIn {
			recent++
		}
	}
	return recent >= maxFalls
}

// fragment is what the app's page finds in its address (desktop.ts): the
// window's key, and where it was.
func (d *door) fragment() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	to := d.place.Path
	if to == "" { // the start: nothing to come back to
		return "#ringil-desktop=" + d.key
	}
	if d.closed {
		to += "?file=closed" // place.ts
	}
	return "#ringil-desktop=" + d.key + "&to=" + url.QueryEscape(to)
}

// ready answers the door's page once the app does, with the link to it.
func (d *door) ready(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	err := d.answering(r.Context())
	var link string
	if err == nil {
		link, err = d.relink()
	}
	if err != nil {
		if r.Context().Err() == nil { // not a page gone, or asking again
			fmt.Fprintln(os.Stderr, "ringil: the app's page did not open:", err)
		}
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_, _ = w.Write([]byte(link + d.fragment()))
}

// answering waits for the app's page, as long as the person does.
func (d *door) answering(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.app+"/", nil)
	if err != nil {
		return err
	}
	resp, err := doorHTTP.Do(req) // #nosec G704 -- the app on this machine's loopback
	if err != nil {
		return err
	}
	closeQuietly(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the app answered %s", resp.Status)
	}
	return nil
}

// doorHTTP asks the app with no deadline (a slow computer is no error) and
// through no proxy.
var doorHTTP = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// doorPage is the door's page: the program's own, it needs nothing else.
//
//go:embed door.html
var doorPage string

var doorTemplate = template.Must(template.New("door").Parse(doorPage))

// doorWords are its words, in the app's two languages.
var doorWords = map[string]struct{ Slow, Failed, Retry, Close string }{
	"it": {"Ringil ci sta mettendo più del solito.", "Ringil non si è aperto.", "Riprova", "Chiudi"},
	"en": {"Ringil is taking longer than usual.", "Ringil did not open.", "Try again", "Close"},
}

// page is the door: it asks for the app at once, or, the page fallen too
// often, waits for the person.
func (d *door) page(w http.ResponseWriter, _ *http.Request) {
	lang, theme := d.looks()
	if _, ok := doorWords[lang]; !ok { // the system's, until the app says its own
		lang = "en"
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer") // its address has the key
	_ = doorTemplate.Execute(w, map[string]any{"Lang": lang, "Words": doorWords[lang], "Theme": theme,
		"Goes": d.opened(), "Close": closePrefix + d.key,
		"Opening": openingPrefix + d.key, "Quiet": quietPrefix + d.key}) // the window gone meanwhile
}
