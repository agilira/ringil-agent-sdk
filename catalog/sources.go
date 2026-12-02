// sources.go: OpenRouter's list and the rules, downloaded and kept on disk
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"cmp"
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/internal/fetchcache"
	"github.com/agilira/ringil-agent-sdk/price"
)

// Bounds of the downloads: OpenRouter's list is about 1.2 MB, the rules
// a few KB.
const (
	maxList      = 32 << 20
	maxRulesFile = 1 << 20
)

// Sources downloads OpenRouter's list, models.dev's catalog and the rules, keeps them in Dir
// and downloads them again when they are older than MaxAge.
type Sources struct {
	// Dir holds the copies; default the program's state directory.
	Dir string
	// OpenRouterURL, ModelsDevURL and RulesURL default to the package's.
	OpenRouterURL string
	ModelsDevURL  string
	RulesURL      string
	// MaxAge is how long a download is used; default 24 hours.
	MaxAge time.Duration
	// Client makes the requests; default http.DefaultClient.
	Client *http.Client
	// Now is the clock; default time.Now.
	Now func() time.Time
}

// OpenRouter is OpenRouter's list: the saved copy while fresh, else a new
// download. When the download fails the old copy comes back with the
// error; with no copy, nil and the error: capabilities then come from the
// providers' lists and the rules only.
func (s *Sources) OpenRouter(ctx context.Context) (Modalities, error) {
	c, err := s.cache(price.File, cmp.Or(s.OpenRouterURL, OpenRouterURL), maxList, "OpenRouter's list of models")
	if err != nil {
		return nil, err
	}
	body, err := c.Load(ctx, func(b []byte) error { _, err := ParseOpenRouter(b); return err })
	if body == nil {
		return nil, err
	}
	m, perr := ParseOpenRouter(body)
	if perr != nil {
		return nil, perr
	}
	return m, err
}

// SavedOpenRouter is the saved copy of OpenRouter's list, whatever its
// age, without the network; nil when there is none (or it is damaged).
func (s *Sources) SavedOpenRouter() Modalities {
	c, err := s.cache(price.File, cmp.Or(s.OpenRouterURL, OpenRouterURL), maxList, "OpenRouter's list of models")
	if err != nil {
		return nil
	}
	body, err := c.Saved(func(b []byte) error { _, err := ParseOpenRouter(b); return err })
	if err != nil {
		return nil
	}
	m, _ := ParseOpenRouter(body)
	return m
}

// ModelsDev is models.dev's catalog: the saved copy while fresh, else a
// new download. When the download fails the old copy comes back with the
// error; with none, an empty catalog and the error.
func (s *Sources) ModelsDev(ctx context.Context) (ModelsDev, error) {
	c, err := s.cache(devFile, cmp.Or(s.ModelsDevURL, ModelsDevURL), maxDevFile, "models.dev's catalog")
	if err != nil {
		return ModelsDev{}, err
	}
	body, err := c.Load(ctx, func(b []byte) error { _, err := ParseModelsDev(b); return err })
	if body == nil {
		return ModelsDev{}, err
	}
	d, perr := ParseModelsDev(body)
	if perr != nil {
		return ModelsDev{}, perr
	}
	return d, err
}

// SavedModelsDev is the saved copy of models.dev's catalog, whatever its
// age, without the network; empty when there is none (or it is damaged).
func (s *Sources) SavedModelsDev() ModelsDev {
	c, err := s.cache(devFile, cmp.Or(s.ModelsDevURL, ModelsDevURL), maxDevFile, "models.dev's catalog")
	if err != nil {
		return ModelsDev{}
	}
	body, err := c.Saved(func(b []byte) error { _, err := ParseModelsDev(b); return err })
	if err != nil {
		return ModelsDev{}
	}
	d, _ := ParseModelsDev(body)
	return d
}

// devFile is models.dev's catalog in the directory.
const devFile = "modelsdev-models.json"

// Rules are the rules: the saved copy while fresh, else a new download,
// pinned to the built-in providers' access ([Rules.Pinned]). When neither
// is there, the built-in ones, with the error. Never nil.
func (s *Sources) Rules(ctx context.Context) (*Rules, error) {
	c, err := s.cache("model-rules.json", cmp.Or(s.RulesURL, RulesURL), maxRulesFile, "the model rules")
	if err != nil {
		return BuiltIn(), err
	}
	body, err := c.Load(ctx, func(b []byte) error { _, err := ParseRules(b); return err })
	if body == nil {
		return BuiltIn(), err
	}
	r, perr := ParseRules(body)
	if perr != nil {
		return BuiltIn(), perr
	}
	return r.Pinned(BuiltIn()), err
}

func (s *Sources) cache(file, url string, limit int64, what string) (*fetchcache.Cache, error) {
	dir := s.Dir
	if dir == "" {
		d, err := dirs.Program()
		if err != nil {
			return nil, errors.Wrap(err, ErrCatalog, "no place for "+what)
		}
		dir = d.State
	}
	return &fetchcache.Cache{
		Path: filepath.Join(dir, file), URL: url, MaxAge: s.MaxAge, Max: limit,
		Code: ErrCatalog, What: what, Client: s.Client, Now: s.Now,
	}, nil
}
