// rules.go: the native providers, and what no model list says
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	_ "embed"
	"encoding/json"
	"github.com/agilira/ringil-agent-sdk/internal/modelname"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/internal/safehttp"
)

// RulesURL is the rules as we keep them, in the public repository: they
// change without a new version of the program.
const RulesURL = "https://raw.githubusercontent.com/agilira/ringil-agent-sdk/main/catalog/rules.json"

//go:embed rules.json
var builtIn []byte

// Rules are the native providers and the capabilities no list declares,
// by model family.
type Rules struct {
	Version   int      `json:"version"`
	Providers []Native `json:"providers"`
	Rules     []Rule   `json:"rules"`
}

// Native is a provider the app knows: its address, its key's name, how
// its model list reads, the models it has beyond that list, and which of
// its models to propose for each capability.
type Native struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Kind is the API: anthropic, openai (also the compatible ones),
	// chatgpt (a ChatGPT subscription), gemini (Google's own),
	// elevenlabs (voice and audio), replicate (images).
	Kind string `json:"kind"`
	Base string `json:"base"`
	// Key is the name of the secret that holds the key; "" for none
	// (a local server) or a sign-in (SignIn).
	Key    string `json:"key"`
	SignIn bool   `json:"signin"`
	// Listing is how its list of models reads; "" when it has none the
	// app can read with a key.
	Listing Format `json:"listing"`
	// Vendor is its prefix in OpenRouter's list ("x-ai"): its models are
	// looked up there under it first.
	Vendor string `json:"vendor"`
	// Dev is its id in models.dev's catalog when not its name
	// ("moonshotai"); its models are looked up there under it.
	Dev string `json:"dev"`
	// Base and ListURL may hold parts the user gives ({account},
	// {resource}, {region}: Params, Address).
	// ListURL is the list's address; empty, Base + "/models".
	ListURL string `json:"list_url"`
	// ByHand: its models are names the user gave them (Azure's
	// deployments), which its list does not hold: the list checks the
	// key and the address, and the user adds the models (audit 02/12:
	// Azure lists the models it offers, a chat takes a deployment's name).
	ByHand bool    `json:"by_hand"`
	Extra  []Extra `json:"extra"`
	// Prefer are, by capability, the families to propose as its model,
	// best first ("claude-opus-*").
	Prefer map[string][]string `json:"prefer"`
}

// local: a native that is a server one runs (Ollama, LM Studio: no key,
// a loopback address in the catalog), which runs whatever model its user
// downloads; still so when ringil.yaml points it elsewhere.
func (n Native) local() bool {
	u, err := url.Parse(n.Base)
	return err == nil && n.Key == "" && !n.SignIn && safehttp.Loopback(u.Hostname())
}

// Extra is a model a provider has that its list does not show.
type Extra struct {
	ID   string `json:"id"`
	Caps Set    `json:"caps"`
}

// Rule changes the capabilities of the models of a family. Add fills
// capabilities no earlier source has a word on; Force sets and Drop
// clears them whatever the sources say (a correction). A rule with Needs
// counts only for a model that has them by then (web search only for
// models that write text, not for a family's voice model).
type Rule struct {
	// Provider is a provider's name; "" for any.
	Provider string `json:"provider"`
	// Match is a pattern on the model's own name in normal form
	// ("claude-*", "*embed*").
	Match string `json:"match"`
	Needs Set    `json:"needs"`
	Add   Set    `json:"add"`
	Force Set    `json:"force"`
	Drop  Set    `json:"drop"`
}

// Bounds of the rules from the network.
const (
	maxProviders = 256
	maxRules     = 4096
	maxPatterns  = 32
)

var (
	nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	keyRE  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	kinds  = map[string]bool{"anthropic": true, "openai": true, "chatgpt": true, "elevenlabs": true, "gemini": true, "vertex": true, "replicate": true}
)

// BuiltIn are the rules built into the program, for when there is no
// network and no saved copy.
func BuiltIn() *Rules {
	r, err := ParseRules(builtIn)
	if err != nil {
		panic("catalog: the built-in rules are not valid: " + err.Error())
	}
	return r
}

// ParseRules reads the rules. A file with one bad entry is refused
// whole: the caller keeps the copy it had.
func ParseRules(body []byte) (*Rules, error) {
	var r Rules
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, errors.Wrap(err, ErrCatalog, "the rules are not in the expected format")
	}
	if err := r.check(); err != nil {
		return nil, errors.Wrap(err, ErrCatalog, "the rules are not valid")
	}
	return &r, nil
}

func (r *Rules) check() error {
	if r.Version != 1 || len(r.Providers) > maxProviders || len(r.Rules) > maxRules {
		return errors.New(ErrCatalog, "unknown version, or too many entries")
	}
	seen := map[string]bool{}
	for _, n := range r.Providers {
		if err := n.check(); err != nil {
			return errors.Wrap(err, ErrCatalog, "provider "+n.Name)
		}
		if seen[n.Name] {
			return errors.New(ErrCatalog, "provider "+n.Name+" twice")
		}
		seen[n.Name] = true
	}
	for _, rule := range r.Rules {
		if err := rule.check(); err != nil {
			return err
		}
	}
	return nil
}

func (n Native) check() error {
	switch {
	case !n.goodNames():
		return errors.New(ErrCatalog, "bad name, title or vendor")
	case !kinds[n.Kind]:
		return errors.New(ErrCatalog, "unknown kind "+n.Kind)
	case !n.goodAccess():
		return errors.New(ErrCatalog, "bad key name, list format or address")
	}
	if err := checkExtra(n.Extra); err != nil {
		return err
	}
	return checkPrefer(n.Prefer)
}

func (n Native) goodNames() bool {
	return nameRE.MatchString(n.Name) && bound(n.Title) == n.Title && (n.Vendor == "" || nameRE.MatchString(n.Vendor))
}

// goodAccess: the key's name, the list's format and the addresses.
func (n Native) goodAccess() bool {
	return (n.Key == "" || keyRE.MatchString(n.Key)) && (n.Listing == "" || parsers[n.Listing] != nil) &&
		n.goodParams()
}

func checkExtra(extra []Extra) error {
	if len(extra) > maxPatterns {
		return errors.New(ErrCatalog, "too many extra models")
	}
	for _, e := range extra {
		if !goodID(e.ID) {
			return errors.New(ErrCatalog, "bad extra model")
		}
	}
	return nil
}

func checkPrefer(prefer map[string][]string) error {
	if len(prefer) > len(names) {
		return errors.New(ErrCatalog, "too many preferences")
	}
	for c, pats := range prefer {
		if _, ok := ParseCapability(c); !ok || len(pats) > maxPatterns {
			return errors.New(ErrCatalog, "bad preference "+c)
		}
		for _, p := range pats {
			if !goodPattern(p) {
				return errors.New(ErrCatalog, "bad pattern "+p)
			}
		}
	}
	return nil
}

// goodBase: HTTPS, or plain HTTP to a literal loopback address (a local
// server); no credentials, no fragment (safehttp's rule).
func goodBase(base string) bool {
	return base == "" || len(base) <= maxName && safehttp.CheckURL(base, false) == nil
}

func goodPattern(p string) bool {
	if p == "" || len(p) > maxName || p != strings.ToLower(p) || !goodClasses(p) {
		return false
	}
	_, err := path.Match(p, "")
	return err == nil
}

// goodClasses: every escape has its character and every [class] is
// closed and well formed. path.Match stops at the first character that
// does not match, so a bad class after it would go unseen.
func goodClasses(p string) bool {
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			if i+1 >= len(p) {
				return false
			}
			i++
		case '[':
			end, ok := classEnd(p, i)
			if !ok {
				return false
			}
			if _, err := path.Match(p[i:end+1], "a"); err != nil {
				return false
			}
			i = end
		}
	}
	return true
}

// classEnd is the index of the ] that closes the class opened at start.
func classEnd(p string, start int) (int, bool) {
	for i := start + 1; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case ']':
			return i, true
		}
	}
	return 0, false
}

func (r Rule) check() error {
	if r.Provider != "" && !nameRE.MatchString(r.Provider) || !goodPattern(r.Match) {
		return errors.New(ErrCatalog, "bad rule "+r.Provider+" "+r.Match)
	}
	return nil
}

// Pinned are r with every provider's access (kind, address, key's name,
// sign-in, list) taken from the built-in rules, and the providers those
// do not have left out. A downloaded file updates models, families and
// preferences only: it can never send a key to another address, or read
// another secret, whoever wrote it.
func (r *Rules) Pinned(builtIn *Rules) *Rules {
	out := &Rules{Version: r.Version, Rules: r.Rules}
	for _, n := range r.Providers {
		b, ok := builtIn.Native(n.Name)
		if !ok {
			continue
		}
		n.Kind, n.Base, n.Key, n.SignIn, n.Listing, n.ListURL, n.ByHand = b.Kind, b.Base, b.Key, b.SignIn, b.Listing, b.ListURL, b.ByHand
		out.Providers = append(out.Providers, n)
	}
	return out
}

// Native is the native provider of name, if there is one.
func (r *Rules) Native(name string) (Native, bool) {
	if r == nil {
		return Native{}, false
	}
	for _, n := range r.Providers {
		if n.Name == name {
			return n, true
		}
	}
	return Native{}, false
}

// matches says whether a pattern matches a model's own name.
func matches(pattern, id string) bool {
	ok, err := path.Match(modelname.Normal(pattern), own(id)) // both in normal form: veo-3.1-* is veo-3-1-* (02/12)
	return err == nil && ok
}
