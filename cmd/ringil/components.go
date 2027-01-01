// components.go: the programs ringil runs beside itself, fetched by serve
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"embed"
	"encoding/json"
	stderrors "errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/component"
)

// ffmpegManifest names our ffmpeg (components/ffmpeg): as the release's
// workflow wrote it, so a new version is this file replaced.
//
//go:embed component-ffmpeg.json
var ffmpegManifest []byte

// pythonManifest names the Python the skills' scripts are for
// (components/python writes it).
//
//go:embed component-python.json
var pythonManifest []byte

// officeManifest names the library pages show Word, Excel and PowerPoint
// files with, our fork's (components/office writes it).
//
//go:embed component-office.json
var officeManifest []byte

// componentDocs are each component's README and changelog, its project's
// own at the version installed (components/docs.py writes them): read with
// no network, and never another version's.
//
//go:embed extensions
var componentDocs embed.FS

// componentAbout says where a component comes from.
type componentAbout struct {
	// Author answers for it; Verified says we know who that is: ourselves,
	// a known foundation or company, or one we checked by hand. Said here
	// alone, never by an extension of itself (22/12, Antonio).
	Author   string `json:"author"`
	Verified bool   `json:"verified"`
	// Project is its site, Source where the program is built.
	Project string `json:"project"`
	Source  string `json:"source"`
	License string `json:"license"`
}

var componentAbouts = map[string]componentAbout{
	"ffmpeg": {
		Author: "Ringil Technologies", Verified: true,
		Project: "https://ffmpeg.org",
		Source:  "https://github.com/agilira/ringil-agent-sdk/tree/main/components/ffmpeg",
		License: "LGPL-2.1-or-later",
	},
	"python": {
		Author: "Python Software Foundation", Verified: true,
		Project: "https://www.python.org",
		Source:  "https://github.com/agilira/ringil-agent-sdk/tree/main/components/python",
		License: "PSF-2.0, and its libraries' own",
	},
	"office": {
		Author: "Ringil Technologies", Verified: true,
		Project: "https://github.com/yukiyokotani/office-open-xml-viewer",
		Source:  "https://github.com/agilira/office-viewer",
		License: "MIT",
	},
}

// componentDetails is a component's page.
type componentDetails struct {
	componentAbout
	Readme    string `json:"readme"`
	Changelog string `json:"changelog"`
}

// detailsOf is the page of the component name, one of the list.
func (k *components) detailsOf(name string) (componentDetails, bool) {
	for _, i := range k.states() {
		if i.Name != name {
			continue
		}
		readme, _ := componentDocs.ReadFile("extensions/" + name + "/README.md")
		changelog, _ := componentDocs.ReadFile("extensions/" + name + "/CHANGELOG.md")
		return componentDetails{componentAbouts[name], string(readme), string(changelog)}, true
	}
	return componentDetails{}, false
}

// componentCategories are what each component is for, by the categories'
// names (the app says them in the person's language); it may be in many.
// "required" are those ringil installs by itself.
var componentCategories = map[string][]string{
	"ffmpeg": {"required"},
	"python": {"required"},
	"office": {"required"},
}

// A component's states, as GET /v1/components says them.
const (
	componentChecking  = "checking"  // is it there, whole?
	componentFetching  = "fetching"  // on its way
	componentWaiting   = "waiting"   // not fetched (no network?): tried again by itself
	componentInstalled = "installed" // there, verified
	componentMissing   = "missing"   // not made for this system
)

// componentInfo is a component as the app shows it.
type componentInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Categories are what it is for (componentCategories).
	Categories []string `json:"categories"`
	State      string   `json:"state"`
	// Size is its length in bytes, Done how much of it has come.
	Size int64 `json:"size"`
	Done int64 `json:"done"`
}

// components fetches ringil's components in the background: nothing waits
// for them, a failure is tried again by itself (21/12, Antonio).
type components struct {
	list  []component.Component
	store *component.Store
	dir   func() (string, error)
	retry func(failed int) time.Duration

	placed sync.Once // the store's folder
	// turns has one at a time install a component, its state only that
	// one's to say; broken tells the background one is no longer there.
	turns, broken map[string]chan struct{}

	mu    sync.Mutex
	infos []componentInfo // as list
}

// ownComponents are ringil's, kept in its data folder.
func ownComponents(dataDir func() (string, error)) *components {
	manifests := [][]byte{ffmpegManifest, pythonManifest, officeManifest}
	list := make([]component.Component, len(manifests))
	for i, manifest := range manifests {
		if err := json.Unmarshal(manifest, &list[i]); err != nil {
			panic("a component's manifest: " + err.Error()) // in the binary: a test reads it
		}
	}
	return newComponents(dataDir, &component.Store{}, list...)
}

func newComponents(dataDir func() (string, error), store *component.Store, list ...component.Component) *components {
	k := &components{list: list, store: store, dir: dataDir, retry: componentRetry,
		turns: map[string]chan struct{}{}, broken: map[string]chan struct{}{}}
	for _, c := range list {
		here, _ := c.Here()
		k.turns[c.Name], k.broken[c.Name] = make(chan struct{}, 1), make(chan struct{}, 1)
		k.infos = append(k.infos, componentInfo{Name: c.Name, Version: c.Version, State: componentChecking,
			Categories: append([]string{}, componentCategories[c.Name]...), Size: here.Size})
	}
	store.Progress = func(name string, done, _ int64) {
		k.set(name, func(i *componentInfo) { i.State, i.Done = componentFetching, done })
	}
	return k
}

// componentRetry is the wait after so many failures in a row: half a
// minute, doubled each time, half an hour at most.
func componentRetry(failed int) time.Duration {
	return min(30*time.Second<<min(failed-1, 6), 30*time.Minute)
}

// start fetches the components in the background until run ends; stop
// waits for it to have ended.
func (k *components) start(run context.Context, log *slog.Logger) (stop func()) {
	if k == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(run)
	done := make(chan struct{})
	go func() {
		defer close(done)
		k.fetchAll(ctx, log)
	}()
	return func() { cancel(); <-done }
}

// fetchAll has each component installed, none waiting for another.
func (k *components) fetchAll(ctx context.Context, log *slog.Logger) {
	data, err := k.dir()
	for failed := 1; err != nil; failed++ {
		log.Warn("components not installed, tried again later", "error", err)
		for _, c := range k.list {
			k.set(c.Name, func(i *componentInfo) { i.State = componentWaiting })
		}
		if !k.wait(ctx, failed) {
			return
		}
		data, err = k.dir()
	}
	k.place(data)
	var all sync.WaitGroup
	for _, c := range k.list {
		all.Go(func() { k.fetch(ctx, log, c) })
	}
	all.Wait()
}

// place says where the components are, once.
func (k *components) place(data string) {
	k.placed.Do(func() { k.store.Dir = filepath.Join(data, "components") })
}

// componentWait bounds how long who needs a component waits for it.
const componentWait = 5 * time.Minute

// python is ringil's own Python (skills.Options.Python), as exe.
func (k *components) python(ctx context.Context, need bool) (string, error) {
	return k.exe(ctx, "python", need)
}

// exe is the component name's executable: with need, waited for or fetched
// at once, whatever the background's next try.
func (k *components) exe(ctx context.Context, name string, need bool) (string, error) {
	data, err := k.dir()
	if err != nil {
		return "", err
	}
	k.place(data)
	at := slices.IndexFunc(k.list, func(c component.Component) bool { return c.Name == name })
	if at < 0 {
		return "", errors.New(component.ErrPlatform, "no "+name+" among the components")
	}
	if !need {
		if exe, ok := k.store.Path(k.list[at]); ok {
			return exe, nil
		}
		return "", nil
	}
	bound, cancel := context.WithTimeout(ctx, componentWait)
	defer cancel()
	exe, err := k.ensure(bound, k.list[at])
	if err != nil && ctx.Err() == nil && !never(err) {
		select {
		case k.broken[name] <- struct{}{}:
		default:
		}
	}
	return exe, err
}

// never says err is one no later try changes.
func never(err error) bool {
	return errors.HasCode(err, component.ErrPlatform) || errors.HasCode(err, component.ErrManifest)
}

// ensure has c installed, and its state say so or that it is not; one that
// leaves while another installs it says nothing.
func (k *components) ensure(ctx context.Context, c component.Component) (string, error) {
	select {
	case k.turns[c.Name] <- struct{}{}:
		defer func() { <-k.turns[c.Name] }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	exe, err := k.store.Ensure(ctx, c)
	k.set(c.Name, func(i *componentInfo) {
		switch {
		case err == nil:
			i.State, i.Done = componentInstalled, i.Size
		case never(err):
			i.State = componentMissing
		case ctx.Err() != nil && i.State != componentFetching:
			// stopped before it fetched anything: nothing new to say
		default:
			i.State, i.Done = componentWaiting, 0
		}
	})
	return exe, err
}

// fetch has c installed, trying again until it is, and once more when it
// is found broken, until ctx ends.
func (k *components) fetch(ctx context.Context, log *slog.Logger, c component.Component) {
	for failed := 1; ; failed++ {
		_, err := k.ensure(ctx, c)
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			if !k.untilBroken(ctx, c.Name) {
				return
			}
			failed = 0
			continue
		case errors.HasCode(err, component.ErrPlatform):
			log.Warn("component not made for this system", "component", c.Name, "system", component.Platform())
			return
		case errors.HasCode(err, component.ErrManifest):
			log.Warn("component manifest refused", "component", c.Name, "error", err)
			return
		}
		log.Warn("component not installed, tried again later", "component", c.Name, "error", err, "cause", rootCause(err))
		if !k.wait(ctx, failed) {
			return
		}
	}
}

// untilBroken waits for the component name, just installed, to be found
// broken; false when ctx ended. What was said before the install is stale.
func (k *components) untilBroken(ctx context.Context, name string) bool {
	select {
	case <-k.broken[name]:
	default:
	}
	select {
	case <-ctx.Done():
		return false
	case <-k.broken[name]:
		return true
	}
}

// wait waits to try again after so many failures; false when ctx ended.
func (k *components) wait(ctx context.Context, failed int) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(k.retry(failed)):
		return true
	}
}

// rootCause is the first error err came from: no network, a proxy's no.
func rootCause(err error) error {
	for next := err; next != nil; next = stderrors.Unwrap(next) {
		err = next
	}
	return err
}

// set changes what is said of the component name.
func (k *components) set(name string, change func(*componentInfo)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i := range k.infos {
		if k.infos[i].Name == name {
			change(&k.infos[i])
		}
	}
}

// states are the components as they are now.
func (k *components) states() []componentInfo {
	if k == nil {
		return []componentInfo{}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]componentInfo{}, k.infos...)
}

// The components' API:
//
//	GET /v1/components   [{"name","version","categories","state","size","done"}] what ringil runs beside itself
//	GET /v1/components/{name}   {"author","verified","project","source","license","readme","changelog"} one's page
func (c *cli) mountComponents(srv interface {
	Mount(pattern string, h http.Handler)
}) {
	srv.Mount("GET /v1/components", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.components.states())
	}))
	srv.Mount("GET /v1/components/{name}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := c.components.detailsOf(r.PathValue("name"))
		if !ok {
			fail(w, http.StatusNotFound, "COMPONENT_NOT_FOUND", "no component "+r.PathValue("name"))
			return
		}
		writeJSON(w, http.StatusOK, page)
	}))
}
