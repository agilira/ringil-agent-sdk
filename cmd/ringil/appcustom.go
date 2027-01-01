// appcustom.go: the providers of one's own the app remembers, to add again
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
)

// customProvider is an OpenAI-compatible provider one made: its name, the
// name people read, where it is and its key's name (never the key). The
// app lists it beside the natives, to add again in one click, whether it
// is in the list or not.
type customProvider struct {
	Name  string `json:"name"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Base  string `json:"base"`
	Key   string `json:"key,omitempty"`
}

// maxCustom bounds the providers remembered.
const maxCustom = 256

var customMu sync.Mutex

// customPath is where they are kept: the data directory, which outlives
// updates.
func (c *cli) customPath() (string, bool) {
	dir, err := c.dataDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, "providers-custom.json"), true
}

// customProviders are those remembered, each checked as an entry of
// ringil.yaml would be (a file changed by hand cannot send a vendor's key
// elsewhere: what fails is left out).
func (c *cli) customProviders() []customProvider {
	path, ok := c.customPath()
	if !ok {
		return nil
	}
	b, err := os.ReadFile(path) // #nosec G304 -- the data directory
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	var list []customProvider
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := make([]customProvider, 0, min(len(list), maxCustom))
	for _, p := range list {
		if len(out) == maxCustom {
			break
		}
		if _, isNative := providers.Native(p.Name); isNative || providers.CheckEntry(p.entry()) != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (p customProvider) entry() providers.Entry {
	return providers.Entry{Name: p.Name, Title: p.Title, Kind: p.Kind, Base: p.Base, Key: p.Key}
}

// rememberCustom keeps e (one's own provider) for the add list, in place
// of one of the same name.
func (c *cli) rememberCustom(e providers.Entry) {
	if _, isNative := providers.Native(e.Name); isNative {
		return
	}
	customMu.Lock()
	defer customMu.Unlock()
	list := c.customProviders()
	p := customProvider{Name: e.Name, Title: e.Title, Kind: e.Kind, Base: e.Base, Key: e.Key}
	if i := slices.IndexFunc(list, func(x customProvider) bool { return x.Name == e.Name }); i >= 0 {
		list[i] = p
	} else if len(list) < maxCustom {
		list = append(list, p)
	}
	c.writeCustom(list)
}

func (c *cli) writeCustom(list []customProvider) {
	path, ok := c.customPath()
	if !ok {
		return
	}
	if b, err := json.MarshalIndent(list, "", "  "); err == nil {
		_ = writePrivateFile(path, b) // not kept, it is not offered again: nothing else is lost
	}
}

// forgetCustom takes a provider off the add list (DELETE
// /v1/catalog/custom/{name}); the providers list keeps it if it is there.
func (c *cli) forgetCustom(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	customMu.Lock()
	defer customMu.Unlock()
	list := c.customProviders()
	i := slices.IndexFunc(list, func(x customProvider) bool { return x.Name == name })
	if i < 0 {
		fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", "no provider "+name+" remembered")
		return
	}
	c.writeCustom(slices.Delete(list, i, i+1))
	w.WriteHeader(http.StatusNoContent)
}
