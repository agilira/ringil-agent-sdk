// keychecks.go: what each key answered last, for the settings' colours
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/secrets"
	"github.com/agilira/ringil-agent-sdk/tools/websearch"
)

// A key's last answer: good (a model or a service answered with it, or
// its check passed), refused; none known, "".
const (
	keyGood = "ok"
	keyBad  = "refused"
)

// maxKeyChecks bounds the register: the oldest marks go first.
const maxKeyChecks = 256

// keyMark is a key's last answer, and when.
type keyMark struct {
	State string `json:"state"`
	At    int64  `json:"at"`
}

// keyChecks is the register of the keys' last answers, by fingerprint (a
// hash of the key's name and the key: the key is never written; a new
// key starts unknown). Kept in the data directory, read once.
type keyChecks struct {
	mu     sync.Mutex
	seen   map[string]keyMark
	loaded bool
	// last is the latest mark's At: each later than the one before, as a
	// clock may give two marks the same time (Windows's coarse one: CI
	// 04/12), and the oldest go first.
	last int64
}

func keyFingerprint(name, key string) string {
	h := sha256.Sum256([]byte(name + "\x00" + key))
	return hex.EncodeToString(h[:16])
}

// load reads the register from at() once; at() "" keeps it in memory.
func (k *keyChecks) load(at func() string) {
	if k.loaded {
		return
	}
	k.loaded, k.seen = true, map[string]keyMark{}
	path := at()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path) // #nosec G304 -- the data directory
	if err != nil || len(b) > 64<<10 {
		return
	}
	k.seen = readMarks(b)
	for _, m := range k.seen {
		k.last = max(k.last, m.At)
	}
}

// readMarks are the register's marks as written: a register too long, or
// not one, is none; a mark of no state known is left out.
func readMarks(b []byte) map[string]keyMark {
	var seen map[string]keyMark
	if json.Unmarshal(b, &seen) != nil || seen == nil || len(seen) > maxKeyChecks {
		return map[string]keyMark{}
	}
	for f, m := range seen {
		if m.State != keyGood && m.State != keyBad {
			delete(seen, f)
		}
	}
	return seen
}

// state is the last answer of key, named name: "" when none is known.
func (k *keyChecks) state(at func() string, name, key string) string {
	if key == "" {
		return ""
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(at)
	return k.seen[keyFingerprint(name, key)].State
}

// note keeps key's answer; written only when it changed.
func (k *keyChecks) note(at func() string, name, key, state string) {
	if key == "" {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(at)
	f := keyFingerprint(name, key)
	if k.seen[f].State == state {
		return
	}
	k.last = max(time.Now().UnixNano(), k.last+1)
	k.seen[f] = keyMark{State: state, At: k.last}
	k.bound()
	if path := at(); path != "" {
		b, _ := json.Marshal(k.seen)
		if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
			_ = writeAtomic(path, b, 0o600)
		}
	}
}

// bound drops the oldest marks past maxKeyChecks.
func (k *keyChecks) bound() {
	for len(k.seen) > maxKeyChecks {
		oldest, at := "", int64(0)
		for f, m := range k.seen {
			if oldest == "" || m.At < at {
				oldest, at = f, m.At
			}
		}
		delete(k.seen, oldest)
	}
}

// keyChecksPath is the register's file, in ringil's data directory.
func (c *cli) keyChecksPath() string {
	dir, err := c.dataDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "key-checks.json")
}

// keyAnswered is what an answer says of the key that made it: an answer,
// good; the key refused by the provider, refused; anything else nothing
// (""), as a 403 (a model the key may not reach, its key good), or the
// key not read from the store (audit 03/12).
func keyAnswered(err error) string {
	switch {
	case err == nil:
		return keyGood
	case !errors.HasCode(err, agent.ErrProviderAuth) || strings.Contains(err.Error(), "(403)"):
		return ""
	case strings.Contains(err.Error(), "credential refused") || strings.Contains(err.Error(), "key refused"):
		return keyBad
	}
	return ""
}

// keyNow is the key named name as the store holds it: "" when none, or
// not read.
func keyNow(ctx context.Context, res secrets.Resolver, name string) string {
	if name == "" || res == nil {
		return ""
	}
	key, err := keyFunc(res, name)(ctx)
	if err != nil {
		return ""
	}
	return key
}

// noteKey marks key, named name: the key a call was made with, read
// before it (a key changed meanwhile is not marked by the old one's
// answer, audit 03/12).
func (c *cli) noteKey(name, key, state string) {
	if state != "" && c.keyMarks != nil {
		c.keyMarks.note(c.keyChecksPath, name, key, state)
	}
}

// keyCheckOf is key's last answer, named name: "" when none is known.
func (c *cli) keyCheckOf(name, key string) string {
	if c.keyMarks == nil {
		return ""
	}
	return c.keyMarks.state(c.keyChecksPath, name, key)
}

// checkedModel is a model whose answers mark the key it was called with.
type checkedModel struct {
	agent.Provider
	key  func(context.Context) string
	note func(key, state string)
}

func (m checkedModel) Generate(ctx context.Context, req *agent.Request, sink agent.TextSink) (*agent.Response, error) {
	key := m.key(ctx)
	resp, err := m.Provider.Generate(ctx, req, sink)
	if state := keyAnswered(err); state != "" && key != "" {
		m.note(key, state)
	}
	return resp, err
}

// checked is p, its answers marking ep's key; p itself when ep has none.
func (c *cli) checked(p agent.Provider, res secrets.Resolver, ep providers.Endpoint) agent.Provider {
	if ep.KeyName == "" || ep.Kind == providers.ChatGPT {
		return p
	}
	return checkedModel{Provider: p,
		key:  func(ctx context.Context) string { return keyNow(ctx, res, ep.KeyName) },
		note: func(key, state string) { c.noteKey(ep.KeyName, key, state) }}
}

// checkedSearch is a search service whose answers mark the key it was
// called with.
type checkedSearch struct {
	websearch.Service
	key  func(context.Context) string
	note func(key, state string)
}

func (s checkedSearch) Search(ctx context.Context, query string, max int) ([]websearch.Result, error) {
	key := s.key(ctx)
	list, err := s.Service.Search(ctx, query, max)
	if state := keyAnswered(err); state != "" && key != "" {
		s.note(key, state)
	}
	return list, err
}

// keyNotValid: a 400's body says the key is not valid (Google's
// API_KEY_INVALID, xAI's "Incorrect API key").
func keyNotValid(body io.Reader) bool {
	b, _ := io.ReadAll(io.LimitReader(body, 8<<10))
	return badKeyWords.Match(b)
}

var badKeyWords = regexp.MustCompile(`(?i)api_key_(invalid|expired)|(incorrect|invalid) api key|api key (not valid|expired)`)

// publicListing are the hosts whose list of models answers any key
// (measured 03/12): listed, a key there is not yet known good, whatever
// the provider's name (audit 03/12).
var publicListing = []string{"openrouter.ai", "integrate.api.nvidia.com", "router.huggingface.co"}

// listsToAnyKey: ep's list of models is one of those.
func listsToAnyKey(ep providers.Endpoint) bool {
	base := ep.Base
	if n, ok := providers.Native(ep.Name); ok && base == "" {
		base = n.Base
	}
	u, err := url.Parse(base)
	return err != nil || slices.Contains(publicListing, strings.ToLower(u.Hostname()))
}

// noteVerified marks the key a provider's check tried: refused; good
// when the list answered for it, now, and only to a key.
func (c *cli) noteVerified(ep providers.Endpoint, key string, saved bool, err error) {
	if c.keyMarks == nil || ep.KeyName == "" {
		return
	}
	switch {
	case errors.HasCode(err, errKeyRefused):
		c.keyMarks.note(c.keyChecksPath, ep.KeyName, key, keyBad)
	case err == nil && !saved && !listsToAnyKey(ep):
		c.keyMarks.note(c.keyChecksPath, ep.KeyName, key, keyGood)
	}
}

// reachWait is how long a server on the premises has to take a call.
const reachWait = time.Second

// reachOf is whether a server listens at base: "up", "down" ("" for an
// address that is not one). A connection, nothing sent: the dot of a
// model on this machine (03/12: whisper.cpp off, Kokoro not installed).
func reachOf(ctx context.Context, base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, reachWait)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return "down"
	}
	_ = conn.Close()
	return "up"
}

// atOnceMax bounds what atOnce runs together.
const atOnceMax = 8

// atOnce runs do together, atOnceMax at a time, and waits for them all:
// the servers on this machine a page asks after, each a wait of its own.
// Not the keys: the keyring answers one call at a time and queues a few,
// so keys are read one after the other (from memory once read: audit
// 04/12, a full queue said a key there missing). A panic in one is the
// request's, as it would be without atOnce, not the server's.
func atOnce(do []func()) {
	type panicked struct{ v any }
	var wg sync.WaitGroup
	slots := make(chan struct{}, atOnceMax)
	var failed atomic.Value
	for _, f := range do {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() {
				if p := recover(); p != nil {
					failed.CompareAndSwap(nil, panicked{p})
				}
				<-slots
				wg.Done()
			}()
			f()
		}()
	}
	wg.Wait()
	if p := failed.Load(); p != nil {
		panic(p.(panicked).v)
	}
}

// nativeStates fills each native's key (its hint, its last answer), one
// after the other, and for one on this machine whether its server
// answers, all at once.
func (c *cli) nativeStates(ctx context.Context, res secrets.Resolver, out []NativeInfo) {
	var reach []func()
	for i := range out {
		v := &out[i]
		n, ok := providers.Native(v.Name)
		switch {
		case !ok:
		case v.Local:
			reach = append(reach, func() { v.Reach = reachOf(ctx, n.Base) })
		case v.Key != "":
			if key := keyNow(ctx, res, v.Key); key != "" {
				v.KeyHint, v.KeyCheck = keyHint(key), c.keyCheckOf(v.Key, key)
			}
		}
	}
	atOnce(reach)
}

// CustomView is one's own provider remembered, with its key's state; one
// on this machine taking no key, whether its server answers.
type CustomView struct {
	customProvider
	KeySet   bool   `json:"key_set,omitzero"`
	KeyCheck string `json:"key_check,omitzero"`
	Reach    string `json:"reach,omitzero"`
}

func (c *cli) customViews(ctx context.Context, res secrets.Resolver) []CustomView {
	out := []CustomView{}
	for _, p := range c.customProviders() {
		out = append(out, CustomView{customProvider: p})
	}
	var reach []func()
	for i := range out {
		v := &out[i]
		switch key := keyNow(ctx, res, v.Key); {
		case key != "":
			v.KeySet, v.KeyCheck = true, c.keyCheckOf(v.Key, key)
		case v.Key == "" && local(v.Base):
			reach = append(reach, func() { v.Reach = reachOf(ctx, v.Base) })
		}
	}
	atOnce(reach)
	return out
}
