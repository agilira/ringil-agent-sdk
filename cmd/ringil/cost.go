// cost.go: what the model calls cost, and the dollar limits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"math"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/price"
)

// priceEntry is a model's price in ringil.yaml, US dollars per million
// tokens. A cache price left out is the input price: no discount is
// assumed that the vendor does not give.
type priceEntry struct {
	Input      float64 `argus:"input"`
	Output     float64 `argus:"output"`
	CacheRead  float64 `argus:"cache_read"`
	CacheWrite float64 `argus:"cache_write"`
	// ImageOutput is the price of output tokens that are images; left
	// out, the downloaded list's (an image model's are many times Output)
	ImageOutput float64 `argus:"image_output"`
}

func (e priceEntry) price() price.Price {
	p := price.Price{Input: e.Input, Output: e.Output, CacheRead: e.CacheRead, CacheWrite: e.CacheWrite, ImageOutput: e.ImageOutput}
	if p.CacheRead == 0 {
		p.CacheRead = p.Input
	}
	if p.CacheWrite == 0 {
		p.CacheWrite = p.Input
	}
	return p
}

func (e priceEntry) check(name string) error {
	switch {
	case name == "" || !dollars(e.Input) || !dollars(e.Output) || !dollars(e.CacheRead) || !dollars(e.CacheWrite) || !dollars(e.ImageOutput):
		return errors.New(clierr.Usage, "prices."+name+": prices are US dollars per million tokens, not below zero")
	case e.Input > 0 && e.Output == 0:
		return errors.New(clierr.Usage, "prices."+name+": output is missing (0 only for a free model)")
	}
	return nil
}

// dollars says whether v is a usable amount: a number, not below zero.
func dollars(v float64) bool { return v >= 0 && !math.IsInf(v, 0) }

func (f *config) checkCosts() error {
	if !dollars(f.MaxCost) || !dollars(f.WorkflowCost) || !dollars(f.MonthlyLimit) {
		return errors.New(clierr.Usage, "max_cost, workflow_cost and monthly_limit are amounts in US dollars, not below zero")
	}
	for _, name := range slices.Sorted(maps.Keys(f.Prices)) {
		if err := f.Prices[name].check(name); err != nil {
			return err
		}
	}
	if len(f.priceTable()) != len(f.Prices) {
		return errors.New(clierr.Usage, "prices: two names of the same model (case, . and - are the same)")
	}
	return nil
}

// priceTable is ringil.yaml's prices, named as Lookup looks them up (lower
// case, dots as dashes): GPT-4.1 there was never found (audit 27/11).
func (f *config) priceTable() price.Table {
	mine := price.Table{}
	for name, e := range f.Prices {
		mine[name] = e.price()
	}
	return price.Table{}.Over(mine)
}

// priceList is the downloaded list of prices (price.Catalog), refreshed
// once a day; ringil.yaml's prices go over it.
func (c *cli) priceList(ctx context.Context) (price.Table, error) {
	dir, err := c.dataDir()
	if err != nil {
		return nil, err
	}
	return (&price.Catalog{Path: filepath.Join(dir, price.File)}).Load(ctx)
}

// priceOf is the price of model: ringil.yaml's, else the downloaded
// list's. A list that cannot be had is said once, and the model's own
// price in ringil.yaml still counts.
func (c *cli) priceOf(ctx context.Context, model string) (price.Price, bool) {
	own, mine := c.conf().priceTable().Lookup(model)
	if mine && own.ImageOutput > 0 {
		return own, true
	}
	list, listed := c.listedPrice(ctx, model)
	if mine {
		// a price written for an image model, its images left out: the
		// list's, never the words' (audit 06/12: twenty times less)
		own.ImageOutput = list.ImageOutput
		return own, true
	}
	return list, listed
}

// listedPrice is model's price in the downloaded list.
func (c *cli) listedPrice(ctx context.Context, model string) (price.Price, bool) {
	load := c.prices
	if load == nil {
		load = c.priceList
	}
	list, err := load(ctx)
	if err != nil && c.priceWarned.CompareAndSwap(false, true) {
		_ = c.line("  * prices: " + describe(err) + (map[bool]string{true: " (using the saved list)", false: ""})[len(list) > 0])
	}
	return list.Lookup(model)
}

// priced puts the cost on p's answers. A ChatGPT sign-in is paid by
// subscription, and a model on this machine costs nothing: both are
// priced at zero. OpenRouter states each call's cost, which wins; a model
// with no price is remembered, for the dollar limits.
func (c *cli) priced(ctx context.Context, p agent.Provider, ep providers.Endpoint, model string) agent.Provider {
	if ep.Kind == providers.ChatGPT || local(ep.Base) {
		return price.Wrap(p, price.Price{})
	}
	pr, ok := c.priceOf(ctx, model)
	if !ok {
		c.unpriced.Store(&model)
		return p
	}
	// the Gemini API's own searches: the first 5,000 a month are free
	// (03/12), which most accounts stay under
	pr.FreeSearch = ep.Kind == providers.Gemini
	return price.Wrap(p, pr)
}

// local says whether base is on this machine (Ollama, llama.cpp, vLLM).
func local(base string) bool {
	u, err := url.Parse(base)
	return err == nil && (u.Hostname() == "localhost" || loopback(u.Hostname()))
}

// cloudStall is how long a model in the cloud may stay silent (no text,
// no call, no thinking: keep-alives do not count) before its call is cut
// and the router hands over to the next model (03/12: Bedrock kept a run
// waiting with keep-alives, and nothing came). A model on this machine
// or this network keeps the provider's own wait (5 minutes): a large
// prompt on a CPU may take that long before its first word.
const cloudStall = time.Minute

// stallFor is the silence a model at base may keep: 0 (the provider's
// own) on the premises, cloudStall elsewhere.
func stallFor(base string) time.Duration {
	if onPremises(base) {
		return 0
	}
	return cloudStall
}

// onPremises says whether base is on this machine or this network: a
// loopback, private or link-local address, a name of the local network
// (.local, .lan, .internal, .home.arpa, localhost) or one without a dot
// (a container's service). "" is a provider's own address, in the cloud.
func onPremises(base string) bool {
	u, err := url.Parse(base)
	if err != nil || base == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	return localName(host)
}

// localName: host is a name of the local network, or one without a dot.
func localName(host string) bool {
	if host == "" {
		return false
	}
	if !strings.Contains(host, ".") {
		return true
	}
	return slices.ContainsFunc([]string{".local", ".lan", ".internal", ".home.arpa", ".localhost"}, func(suffix string) bool {
		return strings.HasSuffix(host, suffix)
	})
}

// readsPDF: the API takes PDFs as files in Chat Completions (OpenAI's,
// and OpenRouter's for every model). Others are told a PDF is there.
func readsPDF(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" {
		return false
	}
	return u.Hostname() == "api.openai.com" || u.Hostname() == "openrouter.ai"
}

// takesVideo: ep's API takes a video sent inline, as ringil sends it:
// Google's (its video block, inline data), and OpenRouter's video_url
// data URL (20/12: GLM saw one). Z.ai's own API documents only links,
// which a model cannot fetch from this computer.
func takesVideo(ep providers.Endpoint) bool {
	if ep.Kind == providers.Gemini || ep.Kind == providers.Vertex {
		return true
	}
	if ep.Kind != providers.OpenAI {
		return false
	}
	u, err := url.Parse(ep.Base)
	return err == nil && u.Scheme == "https" && u.Hostname() == "openrouter.ai"
}

// audioFormats are the formats of the sounds ep's API takes inline as
// input_audio, as ringil sends them: OpenAI's Responses API WAV, MP3, M4A
// and Ogg (its guide: GPT-6.3 Astra), OpenRouter whatever its provider
// takes, of the formats it names. Google's APIs take sounds as their adapter says (nil here), the
// others none.
func audioFormats(ep providers.Endpoint) []string {
	if ep.Kind != providers.OpenAI {
		return nil
	}
	u, err := url.Parse(ep.Base)
	if err != nil || u.Scheme != "https" {
		return nil
	}
	switch strings.ToLower(u.Hostname()) {
	case "api.openai.com":
		return []string{"wav", "mp3", "m4a", "ogg"} // the Responses API (GPT-6.3 Astra)
	case "openrouter.ai":
		return []string{"wav", "mp3", "aiff", "aac", "ogg", "flac", "m4a"}
	}
	return nil
}

// takesAudio: ep's API takes a sound sent inline: Google's (its audio
// block, inline data), and those audioFormats names.
func takesAudio(ep providers.Endpoint) bool {
	return ep.Kind == providers.Gemini || ep.Kind == providers.Vertex || len(audioFormats(ep)) > 0
}

// statesCost: OpenRouter puts each call's cost in its answer.
func statesCost(base string) bool {
	u, err := url.Parse(base)
	return err == nil && u.Scheme == "https" && u.Hostname() == "openrouter.ai"
}

// wantsCacheMarks: OpenRouter keeps in the prompt cache only what is marked
// for Claude and for the Qwen that have an explicit cache: those it asks
// more to write there. Every other model is cached by itself, or not at all.
func (c *cli) wantsCacheMarks(ctx context.Context, ep providers.Endpoint, model string) bool {
	maker, _, _ := strings.Cut(strings.TrimPrefix(model, "~"), "/")
	if !statesCost(ep.Base) || maker != "anthropic" && maker != "qwen" {
		return false
	}
	p, ok := c.priceOf(ctx, model)
	return ok && p.CacheWrite > p.Input
}

// routedSession names the chat to OpenRouter, which then sends each of its
// requests to the same server, where the cache is: a digest, never the ID.
func (c *cli) routedSession(base string) string {
	if c.runConversation == "" || !statesCost(base) {
		return ""
	}
	sum := sha256.Sum256([]byte("ringil session " + c.runConversation))
	return hex.EncodeToString(sum[:16])
}

// checkLimits refuses a dollar limit on a model with no price: it would
// never stop anything.
func (c *cli) checkLimits(name string, usd float64) error {
	if m := c.unpriced.Load(); usd > 0 && m != nil { // the person's spend: said, not refused
		_ = c.line("  * --" + name + ": " + *m + " has no price, its calls count nothing against the limit; give it one under prices: in ringil.yaml")
	}
	return nil
}

// runModel is the run's model, and what a prompt may cost with it.
func (c *cli) runModel(ctx *orpheus.Context) (agent.Provider, error) {
	maxCost, err := c.flagDollars(ctx, "max-cost")
	if err != nil {
		return nil, err
	}
	if c.server != nil {
		maxCost = 0 // the app's runs answer to the monthly limit alone (spend.go)
	}
	c.maxCost = maxCost
	p, err := c.provider(ctx)
	if err != nil {
		return nil, err
	}
	return p, c.checkLimits("max-cost", maxCost)
}

// flagDollars is a dollar setting: the flag, else ringil.yaml's value.
func (c *cli) flagDollars(ctx *orpheus.Context, name string) (float64, error) {
	if !ctx.GlobalFlagChanged(name) {
		return c.conf().floatOf(name), nil
	}
	s := strings.TrimPrefix(strings.TrimSpace(ctx.GetGlobalFlagString(name)), "$")
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !dollars(v) {
		return 0, errors.New(clierr.Usage, "--"+name+" is an amount in US dollars, such as 0.50")
	}
	return v, nil
}

func (f *config) floatOf(name string) float64 {
	return map[string]float64{"max-cost": f.MaxCost, "workflow-cost": f.WorkflowCost}[name]
}

// usd is an amount for the terminal: cents, and for what costs less
// than a cent its first two significant digits.
func usd(v float64) string {
	decimals := 2
	if v > 0 && v < 0.01 {
		decimals = min(1-int(math.Floor(math.Log10(v))), 10)
	}
	return "$" + strconv.FormatFloat(v, 'f', decimals, 64)
}
