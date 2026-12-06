// catalog.go: the prices downloaded and kept on disk
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package price

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/dirs"
	"github.com/agilira/ringil-agent-sdk/internal/fetchcache"
	"github.com/agilira/ringil-agent-sdk/internal/modelname"
)

// ErrCatalog: the prices could not be downloaded or read.
const ErrCatalog errors.ErrorCode = "PRICE_CATALOG"

// OpenRouterURL is OpenRouter's public list of every kind of model, with
// their prices in dollars per token. It needs no key. The same document,
// in the same file (File), gives the catalog package what models can do:
// one download for both.
const OpenRouterURL = "https://openrouter.ai/api/v1/models?output_modalities=all"

// File is the list's file in the program's state directory.
const File = "openrouter-models.json"

// maxCatalog bounds the download: the list is about 1 MB.
const maxCatalog = 32 << 20

// Catalog keeps a downloaded price list on disk and downloads it again
// when it is older than MaxAge.
type Catalog struct {
	// Path is the file; default <state>/openrouter-models.json of the
	// program's places (dirs.Program).
	Path string
	// MaxAge is how long a download is used; default 24 hours.
	MaxAge time.Duration
	// URL is the list, in OpenRouter's format; default OpenRouterURL.
	URL string
	// Client makes the request; default http.DefaultClient. Every client
	// is limited to HTTPS and to the size of a list.
	Client *http.Client
	// Now is the clock; default time.Now.
	Now func() time.Time
}

// Load returns the prices: the file while it is newer than MaxAge, else a
// new download, saved. When the download fails and the file is there,
// its table comes back with the error: old prices are better than none,
// and the host says so if it wants.
func (c *Catalog) Load(ctx context.Context) (Table, error) {
	fc, err := c.cache()
	if err != nil {
		return nil, err
	}
	body, err := fc.Load(ctx, checkList)
	if body == nil {
		return nil, err
	}
	t, perr := Parse(body)
	if perr != nil {
		return nil, perr
	}
	return t, err
}

// Fetch downloads the list and returns its table, without the file.
func (c *Catalog) Fetch(ctx context.Context) (Table, error) {
	body, err := c.fetcher("").Fetch(ctx)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

// checkList: the document is a price list with prices that are amounts.
func checkList(body []byte) error {
	t, err := Parse(body)
	if err != nil {
		return err
	}
	if !validTable(t) {
		return errors.New(ErrCatalog, "the price list has prices that are not amounts")
	}
	return nil
}

func (c *Catalog) cache() (*fetchcache.Cache, error) {
	path := c.Path
	if path == "" {
		d, err := dirs.Program()
		if err != nil {
			return nil, errors.Wrap(err, ErrCatalog, "no place for the price list")
		}
		path = filepath.Join(d.State, File)
	}
	return c.fetcher(path), nil
}

func (c *Catalog) fetcher(path string) *fetchcache.Cache {
	return &fetchcache.Cache{
		Path: path, URL: cmp.Or(c.URL, OpenRouterURL), MaxAge: c.MaxAge, Max: maxCatalog,
		Code: ErrCatalog, What: "the price list", Client: c.Client, Now: c.Now,
	}
}

// wireModel is a model of OpenRouter's list; prices are dollars per
// token, as text.
type wireModel struct {
	ID      string      `json:"id"`
	Pricing wirePricing `json:"pricing"`
}

type wirePricing struct {
	Prompt     string        `json:"prompt"`
	Completion string        `json:"completion"`
	CacheRead  string        `json:"input_cache_read"`
	CacheWrite string        `json:"input_cache_write"`
	WebSearch  string        `json:"web_search"` // dollars per search
	Images     string        `json:"image_output"`
	MinPrompt  int           `json:"min_prompt_tokens"`
	Overrides  []wirePricing `json:"overrides"`
}

// Parse reads a list in OpenRouter's format. A model is stored by its
// full name ("x-ai/grok-4-7") and by its own ("grok-4-7"), in the normal
// form of Lookup; an own name two vendors share at different prices is
// left out, never guessed. Variants (":free", ":batch") and models
// without a fixed price (routers) are left out.
func Parse(body []byte) (Table, error) {
	var list struct {
		Data []wireModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, errors.Wrap(err, ErrCatalog, "the price list is not in the expected format")
	}
	t, shared := Table{}, map[string]bool{}
	for _, m := range list.Data {
		t.add(m, shared)
	}
	if len(t) == 0 {
		return nil, errors.New(ErrCatalog, "the price list has no models")
	}
	return t, nil
}

// add stores m under its full and its own name; shared holds the own
// names two vendors give different prices.
func (t Table) add(m wireModel, shared map[string]bool) {
	if m.ID == "" || strings.Contains(m.ID, ":") {
		return
	}
	p, ok := m.Pricing.price()
	if !ok {
		return
	}
	own := modelname.Normal(modelname.Own(m.ID))
	if full := modelname.Normal(m.ID); full != own {
		t[full] = p
	}
	if q, seen := t[own]; seen && !same(p, q) || shared[own] {
		shared[own] = true
		delete(t, own)
		return
	}
	t[own] = p
}

func same(a, b Price) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// price converts dollars per token to dollars per million, with the
// longer prompts' tiers. A cache price the list lacks is the input price.
func (w wirePricing) price() (Price, bool) {
	in, ok1 := perMillion(w.Prompt)
	out, ok2 := perMillion(w.Completion)
	if !ok1 || !ok2 {
		return Price{}, false
	}
	p := Price{Input: in, Output: out, CacheRead: orRate(w.CacheRead, in), CacheWrite: orRate(w.CacheWrite, in), ImageOutput: orRate(w.Images, 0)}
	if v, ok := perMillion(w.WebSearch); ok {
		p.Search = v / 1e6
		// a list that says its searches cost nothing is believed, not
		// taken for one that does not say (audit 03/12)
		p.FreeSearch = v == 0
	}
	tiers := append([]wirePricing(nil), w.Overrides...)
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinPrompt < tiers[j].MinPrompt })
	cur, from := &p, 0
	for _, tier := range tiers { // shortest first: each tier leads to the next
		if tier.MinPrompt <= from {
			continue
		}
		long, ok := tier.inherit(w).price()
		if !ok {
			continue
		}
		cur.LongFrom, cur.Long = tier.MinPrompt, &long
		cur, from = cur.Long, tier.MinPrompt
	}
	return p, true
}

// orRate is s per million tokens, else or.
func orRate(s string, or float64) float64 {
	if v, ok := perMillion(s); ok {
		return v
	}
	return or
}

// inherit fills a tier's missing prices from the base.
func (w wirePricing) inherit(base wirePricing) wirePricing {
	if w.Prompt == "" {
		w.Prompt = base.Prompt
	}
	if w.Completion == "" {
		w.Completion = base.Completion
	}
	w.Images = cmp.Or(w.Images, base.Images)
	w.Overrides = nil
	return w
}

// perMillion reads a price per token; a missing, negative or absurd one
// is not a price.
func perMillion(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) || v > 1 {
		return 0, false
	}
	return v * 1e6, true
}

func validTable(t Table) bool {
	if len(t) == 0 {
		return false
	}
	for _, p := range t {
		if !validPrice(p) {
			return false
		}
	}
	return true
}
