// onboard_yaml.go: writing the answers into ringil.yaml
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/secrets/store"
)

// write sets the setup's answers in ringil.yaml through argus's writer,
// which edits the file as its document: everything else it holds
// (profiles, MCP servers, comments, order) stays as written. The old file
// is kept as ringil.yaml.bak-<date>-<time>.
func (s *setup) write() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return errors.Wrap(err, ErrUsage, "cannot make "+filepath.Dir(s.path))
	}
	w, err := argus.NewConfigWriter(s.path, argus.FormatYAML, nil)
	if err != nil {
		return errors.Wrap(err, ErrUsage, s.path+" cannot be edited ("+describe(err)+"): fix it or move it away, then run setup again")
	}
	if err := s.moveEarlier(w); err != nil {
		return err
	}
	if err := s.answer(w); err != nil {
		return err
	}
	if !w.HasChanges() {
		return nil // the same answers: no write, no backup
	}
	if err := keepBackup(s.path); err != nil {
		return err
	}
	if err := w.WriteConfig(); err != nil {
		return errors.Wrap(err, ErrUsage, "cannot write "+s.path+" ("+describe(err)+")")
	}
	s.dropOAuthToken()
	return nil
}

// moveEarlier moves a file of an earlier form: what models replaced
// before the providers list (23/11) the setup answers again, so those keys
// go (the profiles' are refused); the models list's form is moved.
func (s *setup) moveEarlier(w *argus.ConfigWriter) error {
	e := &edit{w: w}
	for _, k := range []string{"provider", "model", "base", "key_env"} {
		e.set(k, nil)
	}
	if e.err != nil {
		return errors.Wrap(e.err, ErrUsage, "cannot set the answers in "+s.path+" ("+describe(e.err)+")")
	}
	notes, err := migrateFile(w, runProvider{name: s.endpoint.name}) // the provider chosen goes first
	for _, n := range notes {
		s.c.note(n)
	}
	return err
}

// answer sets the answers in w: what the setup asked, the sections it
// merges, the bot's owners added to those there.
func (s *setup) answer(w *argus.ConfigWriter) error {
	e := &edit{w: w}
	for _, kv := range s.settings() {
		e.set(kv.key, kv.value)
	}
	// The provider chosen goes first, its model first in it; the others
	// stay after it, in their order.
	s.ollamaInProfiles = profilesUse(w.GetValue("profiles"), "ollama")
	e.set("providers", providersYAML(s.providers(providersFrom(w.GetValue("providers")))))
	s.mergeSections(e)
	if len(s.owners) > 0 {
		e.set("serve.telegram.owners", union(stringsOf(w.GetValue("serve.telegram.owners")), s.owners))
	}
	if e.err != nil {
		return errors.Wrap(e.err, ErrUsage, "cannot set the answers in "+s.path+" ("+describe(e.err)+")")
	}
	return nil
}

// edit sets and removes values, keeping the first error.
type edit struct {
	w   *argus.ConfigWriter
	err error
}

// set sets key to value; nil or "" removes it.
func (e *edit) set(key string, value interface{}) {
	if e.err != nil {
		return
	}
	if value == nil || value == "" {
		if !e.w.DeleteValue(key) && e.w.GetValue(key) != nil {
			// There, but argus would not remove it (an alias, a key merged
			// with <<): left, the run would use the old value (audit 22/11).
			e.err = errors.New(ErrUsage, key+" is an alias or merged from another entry: change it by hand")
		}
		return
	}
	e.err = e.w.SetValue(key, value)
}

// merge sets the pairs under prefix; an empty value removes its key (a
// Mem0 url left from before, when the memory is now SQLite).
func (e *edit) merge(prefix string, pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		e.set(prefix+"."+pairs[i], pairs[i+1])
	}
}

type keyValue struct {
	key   string
	value interface{} // "" removes the key
}

// settings are the answers that are not the providers list.
func (s *setup) settings() []keyValue {
	return []keyValue{{"instructions", s.prompt}}
}

// providers is list with the answers: the provider chosen first, with
// its model first; its address and key's name when it is a server of
// one's own, or a native at another address (a native at its own has
// none: an entry of the file that sent its key elsewhere goes, audit
// 23/11); the embedding model chosen, at the chat model's server or at
// Ollama's.
func (s *setup) providers(list []providerEntry) []providerEntry {
	i := slices.IndexFunc(list, func(p providerEntry) bool { return p.Name == s.endpoint.name })
	var p providerEntry
	if i >= 0 {
		p, list = list[i], slices.Delete(list, i, i+1)
	}
	p.Name, p.Kind, p.Base, p.Key = s.endpoint.name, "", "", ""
	if n, isNative := native(s.endpoint.name); !isNative || s.custom || s.endpoint.base != n.Base {
		p.Base, p.Key = s.endpoint.base, s.endpoint.keyName
		if !isNative {
			p.Kind = s.endpoint.kind
		}
	}
	p.Models = withFirstModel(p.Models, modelEntry{ID: s.model})
	list = append([]providerEntry{p}, list...)
	if s.embedModel != "" {
		list[0].Models = withModel(list[0].Models, modelEntry{ID: s.embedModel, Caps: []string{"embed"}})
	}
	if s.ollamaModel != "" {
		list = withOllamaEmbedder(list, s.ollamaURL, s.ollamaModel, s.ollamaInProfiles)
	}
	return list
}

// withFirstModel is models with e first (its entry kept when there).
func withFirstModel(models []modelEntry, e modelEntry) []modelEntry {
	if j := slices.IndexFunc(models, func(m modelEntry) bool { return m.ID == e.ID }); j >= 0 {
		e = models[j]
		models = slices.Delete(slices.Clone(models), j, j+1)
	}
	return append([]modelEntry{e}, models...)
}

// withModel is models with e, replacing the entry of the same model.
func withModel(models []modelEntry, e modelEntry) []modelEntry {
	if j := slices.IndexFunc(models, func(m modelEntry) bool { return m.ID == e.ID }); j >= 0 {
		models = slices.Clone(models)
		models[j] = e
		return models
	}
	return append(models, e)
}

// withOllamaEmbedder is list with Ollama's model that embeds, at url: at
// the provider ollama, or at one of its own when something else talks to
// ollama at another address (its models, its address, a profile: each
// keeps its host).
func withOllamaEmbedder(list []providerEntry, url, model string, inProfiles bool) []providerEntry {
	base, ok := ollamaAddress(url)
	if !ok {
		base = strings.TrimRight(url, "/") + "/v1" // checked as asked: not reached
	}
	i := slices.IndexFunc(list, func(p providerEntry) bool { return p.Name == "ollama" })
	if i < 0 {
		list, i = append(list, providerEntry{Name: "ollama"}), len(list)
	}
	inUse := len(list[i].Models) > 0 || list[i].Base != "" || inProfiles
	if chat := cmp.Or(list[i].Base, ollamaBase); inUse && chat != base {
		j := slices.IndexFunc(list, func(p providerEntry) bool { return p.Name == "ollama-embed" })
		if j < 0 {
			list, j = append(list, providerEntry{Name: "ollama-embed"}), len(list)
		}
		list[j].Kind, list[j].Base = providerOllama, base
		list[j].Models = withModel(list[j].Models, modelEntry{ID: model, Caps: []string{"embed"}})
		return list
	}
	if base != ollamaBase {
		list[i].Base = base
	}
	list[i].Models = withModel(list[i].Models, modelEntry{ID: model, Caps: []string{"embed"}})
	return list
}

// mergeSections sets, in the sections the setup asks about, what it was
// told, field by field: what else they hold stays (Mem0's headers, a
// collection prefix, Vault's mount, a keyring service; audit 22/11: they
// were replaced whole).
func (s *setup) mergeSections(e *edit) {
	s.memorySection(e)
	s.secretsSection(e)
	if s.composio {
		s.composioSection(e)
	}
	if s.allowHTTP {
		e.set("allow_http", true)
	}
}

// memorySection sets the memory chosen. Of the same kind, what else the
// section holds stays; of another, it goes (audit 27/11: mem0's raw left
// with SQLite, a file the next start refused).
func (s *setup) memorySection(e *edit) {
	if cmp.Or(stringOf(e.w.GetValue("memory_store.kind")), "sqlite") != s.memory.Kind {
		for _, k := range []string{"tenant", "database", "collection_prefix", "headers", "raw"} {
			e.set("memory_store."+k, nil)
		}
	}
	e.merge("memory_store", "kind", s.memory.Kind, "url", s.memory.URL)
}

// secretsSection sets the store the setup opened, all of it: ringil.yaml
// then opens the same (keptSecrets has what the file set for that kind).
func (s *setup) secretsSection(e *edit) {
	c := s.secrets
	e.merge("secrets", "store", c.Store, "keyring_service", c.Service, "file", c.File, "passphrase_env", c.PassphraseEnv)
	if c.Store != store.Vault {
		e.set("secrets.vault", nil)
		return
	}
	v := c.Vault
	e.merge("secrets.vault", "url", v.URL, "path", v.Path, "mount", v.Mount, "token_env", v.TokenEnv, "namespace", v.Namespace)
	e.set("secrets.vault.allow_http", map[bool]interface{}{true: true}[v.AllowHTTP])
}

// keepBackup copies the file, if any, beside it: a backup of its own for
// every run, so the first, hand-written file is never overwritten (audit
// 22/11). Its name has a random part, and it is made new (O_EXCL, 0600):
// a file already there, or a link planted under the name, is never
// written through (audit 27/11).
func keepBackup(path string) error {
	old, err := os.ReadFile(path) // #nosec G304 -- the user's own configuration (--config or the default)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return errors.Wrap(err, ErrUsage, "cannot read "+path)
	}
	f, err := newBackup(path)
	if err != nil {
		return errors.Wrap(err, ErrUsage, "cannot keep the old "+path)
	}
	_, err = f.Write(old)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Wrap(err, ErrUsage, "cannot keep the old "+path)
	}
	return nil
}

// newBackup makes path.bak-<date>-<time>-<random>, new.
func newBackup(path string) (*os.File, error) {
	var err error
	for range 3 {
		var f *os.File
		if f, err = os.OpenFile(path+".bak-"+time.Now().Format("20060102-150405")+"-"+rand.Text()[:8], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil { // #nosec G304 -- beside the user's own configuration
			return f, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
	}
	return nil, err
}

// stringsOf is a list of strings as the writer gives it; numbers are
// their text (owners: [111, 222], as the loader accepts them: dropped, the
// setup lost them, audit 22/11).
func stringsOf(v interface{}) []string {
	items, _ := v.([]interface{})
	var out []string
	for _, item := range items {
		switch x := item.(type) {
		case string:
			out = append(out, x)
		case int, int64, uint64:
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

// withFirst is list with entry first, and once.
func withFirst(list []string, entry string) []string {
	return append([]string{entry}, slices.DeleteFunc(slices.Clone(list), func(e string) bool { return e == entry })...)
}

func union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, v := range b {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
