// providers.go: the providers of ringil.yaml, and what may be said of them
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package providers is who answers: the providers the app knows and those of
// ringil.yaml, what may be said of them, and where their requests go.
package providers

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// The APIs a provider speaks: OpenAI-compatible chat completions,
// Anthropic's Messages API, Google's Gemini API, or ChatGPT's with a
// subscription.
const (
	OpenAI    = "openai"
	Anthropic = "anthropic"
	Gemini    = "gemini"
	Vertex    = "vertex"
	Replicate = "replicate" // images alone
	ChatGPT   = "chatgpt"
	// Ollama is an Ollama server of one's own (another than the
	// native's address): OpenAI-compatible, and its own API for embeddings.
	Ollama = "ollama"
)

// Entry is one of ringil.yaml's providers, in order: the order
// is the rule, for each capability the first that has it answers and the
// others stand in. A provider the app knows (catalog.Rules' natives) needs
// its name only; one's own its kind, base and key. Its key goes to its
// base and nowhere else.
type Entry struct {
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
	Models []Model `argus:"models"`
}

// List is the providers section, in its order.
type List []Entry

// Model is a model of a provider, with its capabilities when they
// are said; else the catalog's (its rules and the saved model list,
// never the network), else text.
type Model struct {
	ID   string   `argus:"id"`
	Caps []string `argus:"caps"`
	// OnlyChosen: it answers only for the profiles that list it, never
	// in Automatic (a model one agent keeps to itself).
	OnlyChosen bool `argus:"only_chosen"`
}

// Natives are the providers the app knows, ready without an entry of
// their own: anthropic and the key in ANTHROPIC_API_KEY is all they need.
// An entry of the same name changes their base or key (a regional
// endpoint, another secret). Their addresses are in catalog/rules.json,
// built into the program.
var Natives = catalog.BuiltIn()

func Native(name string) (catalog.Native, bool) { return Natives.Native(name) }

// NativeKey: name is the key of a native provider, or the generic
// RINGIL_API_KEY of earlier versions, which people still have set.
func NativeKey(name string) bool {
	return name != "" && (strings.EqualFold(name, "RINGIL_API_KEY") || KeyOwner(name) != "")
}

// KeyOwner is the native whose key name is, "" for none.
func KeyOwner(name string) string {
	for _, p := range Natives.Providers {
		if name != "" && strings.EqualFold(p.Key, name) { // Windows reads variables in any case
			return p.Name
		}
	}
	return ""
}

// ownKeyRefused says why an own provider cannot hold a native's key, and
// what to do: an entry written before that native existed (my-azure with
// AZURE_OPENAI_API_KEY) moves to the native, or names its own key.
func ownKeyRefused(p Entry) error {
	msg := "providers." + p.Name + ": key " + p.Key + " is a native provider's key; give this one's its own name"
	if owner := KeyOwner(p.Key); owner != "" {
		msg = "providers." + p.Name + ": key " + p.Key + " is a native provider's key (" + owner + "'s): use " + owner +
			", or give this one's key its own name"
	}
	return errors.New(clierr.Usage, msg)
}

// nativeNames are the natives' names, sorted.
func nativeNames() []string {
	out := make([]string, 0, len(Natives.Providers))
	for _, p := range Natives.Providers {
		out = append(out, p.Name)
	}
	slices.Sort(out)
	return out
}

// OllamaBase is Ollama's local address.
const OllamaBase = "http://127.0.0.1:11434/v1"

var providerNames = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ValidName: name is one a provider may have.
func ValidName(name string) bool { return providerNames.MatchString(name) }

// Bounds of the providers section.
const (
	MaxEntries = 64
	MaxModels  = 64
)

// Check: valid and distinct names, kinds, addresses and key
// names (a native keeps its kind, and ChatGPT's sign-in is not a key),
// and valid models and capabilities.
func (l List) Check() error {
	if len(l) > MaxEntries {
		return errors.New(clierr.Usage, "providers: at most 64")
	}
	seen := map[string]bool{}
	for _, p := range l {
		if seen[p.Name] {
			return errors.New(clierr.Usage, "providers: "+p.Name+" twice")
		}
		seen[p.Name] = true
		if err := CheckEntry(p); err != nil {
			return err
		}
	}
	return nil
}

func CheckEntry(p Entry) error {
	if !ValidName(p.Name) {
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
		if _, err := ParseBase(p.Base); err != nil {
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
func checkAudioKind(p Entry) error {
	kind := cmp.Or(p.Kind, OpenAI)
	if n, ok := Native(p.Name); ok {
		kind = n.Kind
	}
	if HearsAndSpeaks(kind) {
		return nil
	}
	for _, m := range p.Models {
		if m.CapsSaid()&openAIOnly != 0 {
			return errors.New(clierr.Usage, "providers."+p.Name+": "+m.ID+": "+p.Name+" speaks "+kind+", which has no embedding or audio models here")
		}
	}
	return nil
}

// HearsAndSpeaks: ringil embeds, transcribes and speaks with the models
// of a provider of kind.
func HearsAndSpeaks(kind string) bool {
	return kind == OpenAI || kind == Ollama || kind == Gemini
}

func checkModelEntries(p Entry) error {
	if len(p.Title) > 64 || strings.ContainsFunc(p.Title, unicode.IsControl) {
		return errors.New(clierr.Usage, "providers."+p.Name+": a title is at most 64 bytes of text")
	}
	return checkModelList(p)
}

func checkModelList(p Entry) error {
	if len(p.Models) > MaxModels || len(p.Voice) > 128 {
		return errors.New(clierr.Usage, "providers."+p.Name+": at most 64 models, and a voice name of at most 128 bytes")
	}
	seen := map[string]bool{}
	for _, m := range p.Models {
		if err := CheckModelID(m.ID); err != nil {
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
func checkParams(p Entry) error {
	n, _ := Native(p.Name) // one's own: no params wanted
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

// CheckModelID: a model's name is text, without controls, of at most
// 256 bytes.
func CheckModelID(id string) error {
	if strings.TrimSpace(id) == "" || len(id) > 256 || strings.ContainsFunc(id, unicode.IsControl) {
		return errors.New(clierr.Usage, "a model's id is 1-256 characters of text: "+strconv.Quote(id))
	}
	return nil
}

// ownKinds are the APIs one's own provider may speak; those with true
// have an address of their own (Anthropic's, Google's) when it gives none.
var ownKinds = map[string]bool{"": false, OpenAI: false, Ollama: false, Anthropic: true, Gemini: true, Vertex: true}

// checkKind: a native keeps its kind (and ChatGPT signs in, with no key);
// one's own is openai, anthropic, gemini, vertex or ollama, and an
// OpenAI-compatible one has its base.
func checkKind(p Entry) error {
	if n, ok := Native(p.Name); ok {
		return checkNative(p, n)
	}
	addressed, known := ownKinds[p.Kind]
	switch {
	case !known:
		return errors.New(clierr.Usage, "providers."+p.Name+": kind is openai (compatible), anthropic, gemini, vertex or ollama")
	case !addressed && p.Base == "":
		return errors.New(clierr.Usage, "providers."+p.Name+": not a native provider ("+strings.Join(nativeNames(), ", ")+"): one of your own needs its base")
	case NativeKey(p.Key):
		// That key is a vendor's: it would go to this endpoint (audit 23/11).
		return ownKeyRefused(p)
	}
	return nil
}

func checkNative(p Entry, n catalog.Native) error {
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
func checkNativeKey(p Entry, n catalog.Native) error {
	switch {
	case NativeKey(p.Key) && !strings.EqualFold(p.Key, n.Key):
		// Another vendor's key would go to this one (audit 23/11).
		return errors.New(clierr.Usage, "providers."+p.Name+": key "+p.Key+" is another provider's key")
	case p.Base != "" && p.Base != n.Base && n.Key != "" && p.Key == "":
		// Another address for a vendor's key is said, never implied.
		return errors.New(clierr.Usage, "providers."+p.Name+": another base needs its key, even "+n.Key+": the key goes to that address")
	}
	return nil
}

// ParseBase: an http or https address with a host, without credentials,
// a query or a fragment (whether plain http may carry a key is
// allow_http's call, at the request).
func ParseBase(base string) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New(clierr.Usage, "an http:// or https:// address, without credentials or a query")
	}
	return u, nil
}

// CapsSaid are the capabilities said of m; those not known are left out
// (Check refuses them).
func (m Model) CapsSaid() catalog.Set {
	var s catalog.Set
	for _, n := range m.Caps {
		if c, ok := catalog.ParseCapability(n); ok {
			s |= catalog.SetOf(c)
		}
	}
	return s
}

// Named is the entry of name, if there is one.
func (l List) Named(name string) (Entry, bool) {
	for _, p := range l {
		if p.Name == name {
			return p, true
		}
	}
	return Entry{}, false
}
