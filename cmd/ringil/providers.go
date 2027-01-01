// providers.go: the model's provider, by name, and the key that goes to it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// The APIs a provider speaks: OpenAI-compatible chat completions,
// Anthropic's Messages API, Google's Gemini API, or ChatGPT's with a
// subscription.
const (
	providerOpenAI    = "openai"
	providerAnthropic = "anthropic"
	providerGemini    = "gemini"
	providerVertex    = "vertex"
	providerReplicate = "replicate" // images alone
	// providerOllama is an Ollama server of one's own (another than the
	// native's address): OpenAI-compatible, and its own API for embeddings.
	providerOllama = "ollama"
)

// providerEntry is one of ringil.yaml's providers, in order: the order
// is the rule, for each capability the first that has it answers and the
// others stand in. A provider the app knows (catalog.Rules' natives) needs
// its name only; one's own its kind, base and key. Its key goes to its
// base and nowhere else.
type providerEntry struct {
	Name string `argus:"name"`
	// Kind is the API: openai (OpenAI-compatible, the default), anthropic,
	// or ollama (an Ollama server). A native keeps its own.
	Kind string `argus:"kind"`
	// Base is the endpoint; for an OpenAI-compatible one, what comes
	// before /chat/completions.
	Base string `argus:"base"`
	// Key names the secret holding the key; "" sends none.
	Key string `argus:"key"`
	// Params are a native's parts of its address that are one's own
	// (Azure's resource: params: {resource: my-res}).
	Params map[string]string `argus:"params"`
	// Voice is the voice its speech model reads with.
	Voice string `argus:"voice"`
	// Title is the name people read ("RouterHub"); Name is its id.
	Title string `argus:"title"`
	// Models are the ones in use, in order: the first that has a
	// capability is the provider's model for it.
	Models []modelEntry `argus:"models"`
}

// modelEntry is a model of a provider, with its capabilities when they
// are said; else the catalog's (its rules and the saved model list,
// never the network), else text.
type modelEntry struct {
	ID   string   `argus:"id"`
	Caps []string `argus:"caps"`
	// OnlyChosen: it answers only for the profiles that list it, never
	// in Automatic (a model one agent keeps to itself).
	OnlyChosen bool `argus:"only_chosen"`
}

// endpoint is a provider resolved: where requests go, and with which key.
type endpoint struct {
	name    string
	kind    string
	base    string
	keyName string // "" for none
	// ollama: an Ollama server, whose own API embeds (with prefixes and
	// dimensions); its kind is openai for everything else.
	ollama bool
	// listURL is a native's own list, at its own base with its parts in
	// place; "" at another base, or with no list of its own.
	listURL string
}

// natives are the providers the app knows, ready without an entry of
// their own: anthropic and the key in ANTHROPIC_API_KEY is all they need.
// An entry of the same name changes their base or key (a regional
// endpoint, another secret). Their addresses are in catalog/rules.json,
// built into the program.
var natives = catalog.BuiltIn()

func native(name string) (catalog.Native, bool) { return natives.Native(name) }

// nativeKey: name is the key of a native provider, or the generic
// RINGIL_API_KEY of earlier versions, which people still have set.
func nativeKey(name string) bool {
	return name != "" && (strings.EqualFold(name, "RINGIL_API_KEY") || keyOwner(name) != "")
}

// keyOwner is the native whose key name is, "" for none.
func keyOwner(name string) string {
	for _, p := range natives.Providers {
		if name != "" && strings.EqualFold(p.Key, name) { // Windows reads variables in any case
			return p.Name
		}
	}
	return ""
}

// ownKeyRefused says why an own provider cannot hold a native's key, and
// what to do: an entry written before that native existed (my-azure with
// AZURE_OPENAI_API_KEY) moves to the native, or names its own key.
func ownKeyRefused(p providerEntry) error {
	msg := "providers." + p.Name + ": key " + p.Key + " is a native provider's key; give this one's its own name"
	if owner := keyOwner(p.Key); owner != "" {
		msg = "providers." + p.Name + ": key " + p.Key + " is a native provider's key (" + owner + "'s): use " + owner +
			", or give this one's key its own name"
	}
	return errors.New(clierr.Usage, msg)
}

// nativeNames are the natives' names, sorted.
func nativeNames() []string {
	out := make([]string, 0, len(natives.Providers))
	for _, p := range natives.Providers {
		out = append(out, p.Name)
	}
	slices.Sort(out)
	return out
}

// ollamaBase is Ollama's local address.
const ollamaBase = "http://127.0.0.1:11434/v1"

var providerName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Bounds of the providers section.
const (
	maxProviderEntries = 64
	maxModelEntries    = 64
)

// checkProviders: valid and distinct names, kinds, addresses and key
// names (a native keeps its kind, and ChatGPT's sign-in is not a key),
// and valid models and capabilities.
func (f *config) checkProviders() error {
	if len(f.Providers) > maxProviderEntries {
		return errors.New(clierr.Usage, "providers: at most 64")
	}
	seen := map[string]bool{}
	for _, p := range f.Providers {
		if seen[p.Name] {
			return errors.New(clierr.Usage, "providers: "+p.Name+" twice")
		}
		seen[p.Name] = true
		if err := checkProvider(p); err != nil {
			return err
		}
	}
	return nil
}

func checkProvider(p providerEntry) error {
	if !providerName.MatchString(p.Name) {
		return errors.New(clierr.Usage, "provider names are 1-64 lowercase letters, digits, - _: "+p.Name)
	}
	if err := checkKind(p); err != nil {
		return err
	}
	if p.Key != "" && secrets.ValidateName(p.Key) != nil {
		return errors.New(clierr.Usage, "providers."+p.Name+": key is not a valid variable name")
	}
	if err := checkParams(p); err != nil {
		return err
	}
	if p.Base != "" {
		if _, err := parseBase(p.Base); err != nil {
			return errors.New(clierr.Usage, "providers."+p.Name+": base is "+clierr.Said(err))
		}
	}
	if err := checkModelEntries(p); err != nil {
		return err
	}
	return checkAudioKind(p)
}

// openAIOnly are what ringil asks of an OpenAI-compatible API or
// Google's alone.
var openAIOnly = catalog.SetOf(catalog.Embed, catalog.Transcribe, catalog.Speech)

// checkAudioKind: a model said to embed, transcribe or speak is at an
// OpenAI-compatible provider or Google's (the APIs ringil has for them).
func checkAudioKind(p providerEntry) error {
	kind := cmp.Or(p.Kind, providerOpenAI)
	if n, ok := native(p.Name); ok {
		kind = n.Kind
	}
	if hearsAndSpeaks(kind) {
		return nil
	}
	for _, m := range p.Models {
		if capsSet(m.Caps)&openAIOnly != 0 {
			return errors.New(clierr.Usage, "providers."+p.Name+": "+m.ID+": "+p.Name+" speaks "+kind+", which has no embedding or audio models here")
		}
	}
	return nil
}

// hearsAndSpeaks: ringil embeds, transcribes and speaks with the models
// of a provider of kind.
func hearsAndSpeaks(kind string) bool {
	return kind == providerOpenAI || kind == providerOllama || kind == providerGemini
}

func checkModelEntries(p providerEntry) error {
	if len(p.Title) > 64 || strings.ContainsFunc(p.Title, unicode.IsControl) {
		return errors.New(clierr.Usage, "providers."+p.Name+": a title is at most 64 bytes of text")
	}
	return checkModelList(p)
}

func checkModelList(p providerEntry) error {
	if len(p.Models) > maxModelEntries || len(p.Voice) > 128 {
		return errors.New(clierr.Usage, "providers."+p.Name+": at most 64 models, and a voice name of at most 128 bytes")
	}
	seen := map[string]bool{}
	for _, m := range p.Models {
		if err := checkModelID(m.ID); err != nil {
			return errors.New(clierr.Usage, "providers."+p.Name+": "+clierr.Said(err))
		}
		if seen[m.ID] {
			return errors.New(clierr.Usage, "providers."+p.Name+": "+m.ID+" twice")
		}
		seen[m.ID] = true
		for _, c := range m.Caps {
			if _, ok := catalog.ParseCapability(c); !ok {
				return errors.New(clierr.Usage, "providers."+p.Name+": "+m.ID+": no capability "+c+" (text, images, video, audio, pdf, web_search, image_gen, video_gen, transcribe, speech, audio_gen, embed)")
			}
		}
	}
	return nil
}

// checkParams: parts of an address are a native's, given all and as
// names, unless another base replaces its own.
func checkParams(p providerEntry) error {
	n, _ := native(p.Name) // one's own: no params wanted
	switch {
	case len(p.Params) > 0 && len(n.Params()) == 0:
		return errors.New(clierr.Usage, "providers."+p.Name+": params are the parts of a native's address (cloudflare, azure, bedrock)")
	case len(p.Params) > 0 && p.Base != "":
		return errors.New(clierr.Usage, "providers."+p.Name+": a base of its own, or its params; not both")
	case p.Base != "":
		return nil
	}
	if _, _, err := n.Address(p.Params); err != nil {
		return errors.New(clierr.Usage, "providers."+p.Name+": "+paramsWanted(n))
	}
	return nil
}

// paramsWanted says which parts a native's address needs.
func paramsWanted(n catalog.Native) string {
	parts := make([]string, 0, len(n.Params()))
	for _, p := range n.Params() {
		parts = append(parts, p+": <"+p+">")
	}
	return "its address needs, in its entry of ringil.yaml, params: {" + strings.Join(parts, ", ") + "}, each a name of letters, digits and hyphens"
}

// checkModelID: a model's name is text, without controls, of at most
// 256 bytes.
func checkModelID(id string) error {
	if strings.TrimSpace(id) == "" || len(id) > 256 || strings.ContainsFunc(id, unicode.IsControl) {
		return errors.New(clierr.Usage, "a model's id is 1-256 characters of text: "+strconv.Quote(id))
	}
	return nil
}

// ownKinds are the APIs one's own provider may speak; those with true
// have an address of their own (Anthropic's, Google's) when it gives none.
var ownKinds = map[string]bool{"": false, providerOpenAI: false, providerOllama: false, providerAnthropic: true, providerGemini: true, providerVertex: true}

// checkKind: a native keeps its kind (and ChatGPT signs in, with no key);
// one's own is openai, anthropic, gemini, vertex or ollama, and an
// OpenAI-compatible one has its base.
func checkKind(p providerEntry) error {
	if n, ok := native(p.Name); ok {
		return checkNative(p, n)
	}
	addressed, known := ownKinds[p.Kind]
	switch {
	case !known:
		return errors.New(clierr.Usage, "providers."+p.Name+": kind is openai (compatible), anthropic, gemini, vertex or ollama")
	case !addressed && p.Base == "":
		return errors.New(clierr.Usage, "providers."+p.Name+": not a native provider ("+strings.Join(nativeNames(), ", ")+"): one of your own needs its base")
	case nativeKey(p.Key):
		// That key is a vendor's: it would go to this endpoint (audit 23/11).
		return ownKeyRefused(p)
	}
	return nil
}

func checkNative(p providerEntry, n catalog.Native) error {
	switch {
	case p.Kind != "" && p.Kind != n.Kind:
		return errors.New(clierr.Usage, "providers."+p.Name+": a native provider keeps its kind ("+n.Kind+"); give yours another name")
	case n.SignIn && p.Key+p.Base != "":
		// Its sign-in is a token for its own address alone (audit 23/11).
		return errors.New(clierr.Usage, "providers."+p.Name+": it signs in (ringil login "+p.Name+"), at its own address and with no key")
	}
	return checkNativeKey(p, n)
}

// checkNativeKey: a native's key goes to its own address alone.
func checkNativeKey(p providerEntry, n catalog.Native) error {
	switch {
	case nativeKey(p.Key) && !strings.EqualFold(p.Key, n.Key):
		// Another vendor's key would go to this one (audit 23/11).
		return errors.New(clierr.Usage, "providers."+p.Name+": key "+p.Key+" is another provider's key")
	case p.Base != "" && p.Base != n.Base && n.Key != "" && p.Key == "":
		// Another address for a vendor's key is said, never implied.
		return errors.New(clierr.Usage, "providers."+p.Name+": another base needs its key, even "+n.Key+": the key goes to that address")
	}
	return nil
}

// parseBase: an http or https address with a host, without credentials,
// a query or a fragment (whether plain http may carry a key is
// allow_http's call, at the request).
func parseBase(base string) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New(clierr.Usage, "an http:// or https:// address, without credentials or a query")
	}
	return u, nil
}

// entry is the providers section's entry of name, if there is one.
func (f *config) entry(name string) (providerEntry, bool) {
	for _, p := range f.Providers {
		if p.Name == name {
			return p, true
		}
	}
	return providerEntry{}, false
}

// endpointNamed resolves a provider: the file's entry over the native of
// the same name, field by field. A native needs no entry: a profile or
// --provider may name it.
func (f *config) endpointNamed(name string) (endpoint, error) {
	n, isNative := native(name)
	own, isOwn := f.entry(name)
	if !isNative && !isOwn {
		return endpoint{}, errors.New(clierr.Usage, "no provider "+name+": a native one ("+strings.Join(nativeNames(), ", ")+") or one of ringil.yaml's providers")
	}
	keyName := own.Key
	if keyName == "" && isNative {
		keyName = n.Key
	}
	kind, ollama := cmp.Or(n.Kind, own.Kind, providerOpenAI), n.Listing == catalog.FormatOllama
	if kind == providerOllama {
		kind, ollama = providerOpenAI, true
	}
	ep := endpoint{name: name, kind: kind, base: own.Base, keyName: keyName, ollama: ollama}
	if isNative && (own.Base == "" || strings.TrimRight(own.Base, "/") == strings.TrimRight(n.Base, "/")) {
		return ep, ep.atNative(n, own.Params)
	}
	return ep, nil
}

// atNative puts ep at a native's own address, with the parts one gives,
// and its list there.
func (ep *endpoint) atNative(n catalog.Native, params map[string]string) error {
	base, list, err := n.Address(params)
	if err != nil {
		return errors.New(clierr.Usage, "providers."+n.Name+": "+paramsWanted(n))
	}
	ep.base = base
	if n.Listing != "" {
		ep.listURL = cmp.Or(list, strings.TrimRight(base, "/")+"/models")
	}
	return nil
}

// runEndpoint is the provider of the run's main model: the role's, else
// the main one.
func (c *cli) runEndpoint(ctx *orpheus.Context, res secrets.Resolver) (endpoint, error) {
	list, err := c.runModels(ctx, res)
	if err != nil {
		return endpoint{}, err
	}
	return c.conf().endpointNamed(list[0].provider)
}

// hostedImages is how many of the latest messages send their images to a
// service we know: enough to look at a work's parts, or before and after.
// With one, what was seen last is out of sight at the next look, and the
// agent looks again, for ever (26/12: 19 looks at one page).
const hostedImages = 6

// keepImages is how many of the latest messages send their images: all to
// Claude and Gemini, hostedImages to the other services we know, and to a
// server of one's own only the latest, for some (llama.cpp, some vLLM
// builds) take one image per request.
func (c *cli) keepImages(ctx *orpheus.Context) int {
	res, err := c.resolver(ctx)
	if err != nil {
		return 1
	}
	ep, err := c.runEndpoint(ctx, res)
	if err != nil {
		return 1
	}
	return ep.keptImages()
}

func (ep endpoint) keptImages() int {
	switch ep.kind {
	case providerAnthropic, providerGemini, providerVertex:
		return 0
	}
	at, err := url.Parse(ep.base)
	if _, known := native(ep.name); !known || ep.ollama || err != nil || at.Hostname() == "localhost" || loopback(at.Hostname()) {
		return 1
	}
	return hostedImages
}
