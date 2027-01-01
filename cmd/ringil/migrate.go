// migrate.go: a ringil.yaml of an earlier form, moved to the providers list
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/agilira/argus"
	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/yamlval"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// errModelsGone and errGone say where the settings of before the models
// list (23/11) went: those files are older than the move below, and are
// set up again.
func errModelsGone(where string) error {
	return errors.New(clierr.Usage, where+"model and provider are gone: the providers list holds the models (providers: [{name: anthropic, models: [{id: claude-opus-5-5}]}]); run ringil setup, or see docs/ringil.example.yaml")
}

func errGone(where string) error {
	return errors.New(clierr.Usage, where+"base and key_env are gone: name a provider in the providers list, with its base and key; run ringil setup, or see docs/ringil.example.yaml")
}

// oldKeys are the top level's settings of before the providers list
// (01/12): models, transcribe, speech, embed_model, images, the
// embedder's model, and providers as a map.
var oldKeys = []string{"models", "transcribe", "speech", "embed_model", "images", "embedder.kind", "embedder.url", "embedder.model"}

// runProvider is the provider a run put first, as the run chooses it:
// --provider, else RINGIL_PROVIDER (environment or --env-file), which a
// secrets store refuses (audit 23/11).
type runProvider struct {
	name    string
	fromEnv bool
}

// runProviderOf is ctx's runProvider; with no ctx (a reload), none.
func (c *cli) runProviderOf(ctx *orpheus.Context) runProvider {
	if ctx == nil {
		return runProvider{}
	}
	if v := strings.TrimSpace(ctx.GetGlobalFlagString("provider")); v != "" {
		return runProvider{name: v}
	}
	res, err := c.baseResolver(ctx)
	if err != nil {
		return runProvider{}
	}
	v, found, err := secrets.Lookup(ctx.Context(), res, "RINGIL_PROVIDER")
	if err != nil || !found {
		return runProvider{}
	}
	return runProvider{name: strings.TrimSpace(v), fromEnv: true}
}

// migration moves a file of the models list's form to the providers
// list's: what it read (get), the providers it makes, and a line for each
// thing moved.
type migration struct {
	get func(string) interface{}
	// run is the provider a run put first (runProvider), "" for none.
	run   string
	out   []providers.Entry
	notes []string
	// embed is the model that embeds, as moved; embedAll: Ollama's own,
	// which every role used.
	embed    modelRef
	embedAll bool
}

// migrateFile moves the file at w to the providers list when it has the
// earlier form: the answer is what moved, one line each, empty for a file
// already of this form. The caller keeps a backup and writes it.
func migrateFile(w *argus.ConfigWriter, run runProvider) ([]string, error) {
	if err := checkTooOld(w.GetValue); err != nil {
		return nil, err
	}
	if !needsMigration(w.GetValue) {
		return nil, nil
	}
	m := &migration{get: w.GetValue, run: run.name}
	if run.fromEnv && w.GetValue("secrets.store") != nil {
		m.run = "" // under a store the environment names no provider (audit 23/11)
	}
	if _, isList := w.GetValue("providers").([]interface{}); isList {
		m.out = providers.From(w.GetValue("providers")) // the new form, with an old key in it: kept, the key moved
	}
	m.providers()
	m.googleOnItsAPI()
	m.audio()
	m.embedder()
	profiles := m.profiles()
	if err := m.write(w, profiles); err != nil {
		return nil, err
	}
	return m.notes, nil
}

// write puts what was moved in w: the providers list, the earlier keys
// out, the profiles' models.
func (m *migration) write(w *argus.ConfigWriter, profiles map[string][]string) error {
	e := &edit{w: w}
	e.set("providers", providers.YAML(m.out))
	for _, k := range oldKeys {
		e.set(k, nil)
	}
	if em, ok := w.GetValue("embedder").(map[string]interface{}); ok && len(em) == 0 {
		e.set("embedder", nil)
	}
	for name, p := range profiles {
		e.set("profiles."+name+".images", nil)
		e.set("profiles."+name+".embed_model", nil)
		e.set("profiles."+name+".models", listOrNil(p))
	}
	if e.err != nil {
		return errors.Wrap(e.err, clierr.Usage, "ringil.yaml could not be moved to the providers list ("+describe(e.err)+")")
	}
	return nil
}

// migrateConfig moves the file at path to the providers list when it has
// the earlier form, once: the old file is kept beside it
// (ringil.yaml.bak-*), and what moved is said, a line each.
func (c *cli) migrateConfig(path string, run runProvider) error {
	if err := c.dropGone(path); err != nil {
		return err
	}
	return c.toProviders(path, run)
}

// toProviders moves the file at path to the providers list when it has
// the earlier form, a backup kept.
func (c *cli) toProviders(path string, run runProvider) error {
	if !earlierForm(path) {
		return nil
	}
	if _, err := readPrivate(path); err != nil { // a file others can write is not ours to move
		return errors.Wrap(err, clierr.Usage, "cannot read the configuration in "+path)
	}
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		return nil // not YAML argus edits: the reading says what is wrong
	}
	notes, err := migrateFile(w, run)
	if err != nil || !w.HasChanges() {
		return err
	}
	if err := keepBackup(path); err != nil {
		return err
	}
	if err := w.WriteConfig(); err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot write "+path+" moved to the providers list ("+describe(err)+")")
	}
	c.note(path + " moved to the providers list (the old file is kept beside it as ringil.yaml.bak-*):")
	for _, n := range notes {
		c.note("  " + n)
	}
	return nil
}

// droppedKeys are settings gone, meaning nothing now, with why: a file
// that has one loses it when it is read (a note says so), and is never
// refused for it.
var droppedKeys = map[string]string{
	"agent.title":       "the main agent is Ringil, ours: not renamed (10/12)",
	"agent.description": "the main agent is Ringil, ours: its description is the app's (10/12)",
	"summarize":         "the turns left out are always summarized, by the service model (10/12)",
}

// dropGone takes the dropped keys out of the file at path, a backup kept.
func (c *cli) dropGone(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return nil
	}
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	if err != nil {
		return nil // not YAML argus edits: the reading says what is wrong
	}
	notes := dropKeys(w)
	if len(notes) == 0 || !w.HasChanges() {
		return nil
	}
	if err := writeKept(path, w); err != nil {
		return err
	}
	for _, n := range notes {
		c.note(path + ": " + n + " (the old file is kept beside it as ringil.yaml.bak-*)")
	}
	return nil
}

// dropKeys takes the dropped keys out of w: what went, and why, by name.
func dropKeys(w *argus.ConfigWriter) []string {
	var notes []string
	for _, k := range slices.Sorted(maps.Keys(droppedKeys)) {
		if w.GetValue(k) != nil {
			(&edit{w: w}).set(k, nil)
			notes = append(notes, k+" removed: "+droppedKeys[k])
		}
	}
	return notes
}

// writeKept writes w over path, a file of ours, its old form kept beside it.
func writeKept(path string, w *argus.ConfigWriter) error {
	if _, err := readPrivate(path); err != nil { // a file others can write is not ours to change
		return errors.Wrap(err, clierr.Usage, "cannot read the configuration in "+path)
	}
	if err := keepBackup(path); err != nil {
		return err
	}
	if err := w.WriteConfig(); err != nil {
		return errors.Wrap(err, clierr.Usage, "cannot write "+path+" ("+describe(err)+")")
	}
	return nil
}

// earlierForm: the file at path has a setting of the earlier form (or
// of before it), which reading it moves or refuses with its reason.
func earlierForm(path string) bool {
	if _, err := os.Lstat(path); err != nil {
		return false
	}
	w, err := argus.NewConfigWriter(path, argus.FormatYAML, nil)
	return err == nil && (needsMigration(w.GetValue) || checkTooOld(w.GetValue) != nil)
}

// goneVariables are the environment's settings of before the providers
// list, and what holds them now.
var goneVariables = map[string]string{
	"RINGIL_EMBED_MODEL":         "embed",
	"RINGIL_IMAGES":              "images",
	"RINGIL_TRANSCRIBE_MODEL":    "transcribe",
	"RINGIL_TRANSCRIBE_PROVIDER": "transcribe",
	"RINGIL_SPEECH_MODEL":        "speech",
	"RINGIL_SPEECH_PROVIDER":     "speech",
	"RINGIL_SPEECH_VOICE":        "speech",
}

// sayGoneVariables says, for each such variable set, that it does nothing
// now and where its setting went (a container that sets it would else
// lose memory by meaning or voice without a word).
func (c *cli) sayGoneVariables(ctx *orpheus.Context) {
	res, err := c.baseResolver(ctx)
	if err != nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(goneVariables)) {
		if v, found, _ := secrets.Lookup(ctx.Context(), res, name); found && v != "" {
			c.note(name + " is gone, and does nothing: give a provider of ringil.yaml a model with caps [" + goneVariables[name] + "] (a voice: the provider's voice)")
		}
	}
}

// checkTooOld refuses the settings of before the models list, wherever
// they are, saying where they went.
func checkTooOld(get func(string) interface{}) error {
	if get("base") != nil || get("key_env") != nil {
		return errGone("")
	}
	if get("model") != nil || get("provider") != nil {
		return errModelsGone("")
	}
	for _, where := range []string{"transcribe", "speech"} {
		if get(where+".base") != nil || get(where+".key_env") != nil {
			return errGone(where + ": ")
		}
	}
	return profilesTooOld(get)
}

func profilesTooOld(get func(string) interface{}) error {
	profiles, _ := get("profiles").(map[string]interface{})
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		if err := profileLeftovers(name, yamlval.Map(profiles[name])); err != nil {
			return err
		}
	}
	return nil
}

// profileLeftovers: a profile's settings of before named providers or
// the models list.
func profileLeftovers(name string, p map[string]interface{}) error {
	switch {
	case p["base"] != nil || p["key_env"] != nil:
		return errGone("profiles." + name + ": ")
	case p["model"] != nil || p["provider"] != nil:
		return errModelsGone("profiles." + name + ": ")
	}
	return nil
}

// oldGoogleBase is Google's OpenAI-compatible address, google's base
// until 02/12: Google is on its own API now, at its own address.
const oldGoogleBase = "https://generativelanguage.googleapis.com/v1beta/openai"

func isOldGoogle(p providers.Entry) bool {
	return p.Name == "google" && strings.TrimRight(p.Base, "/") == oldGoogleBase
}

// googleOnItsAPI takes the old address from google: it is on its own API,
// at its own address (02/12).
func (m *migration) googleOnItsAPI() {
	for i := range m.out {
		if isOldGoogle(m.out[i]) {
			m.out[i].Base = ""
			m.note("providers.google: on Google's own API now, at its own address (the OpenAI-compatible one is dropped)")
		}
	}
}

// needsMigration: the file has a setting of the earlier form.
func needsMigration(get func(string) interface{}) bool {
	if _, isMap := get("providers").(map[string]interface{}); isMap {
		return true
	}
	if slices.ContainsFunc(providers.From(get("providers")), isOldGoogle) {
		return true
	}
	for _, k := range oldKeys {
		if get(k) != nil {
			return true
		}
	}
	profiles, _ := get("profiles").(map[string]interface{})
	for _, p := range profiles {
		if q := yamlval.Map(p); q["images"] != nil || q["embed_model"] != nil {
			return true
		}
	}
	return false
}

// providers makes the list: the providers in the order models first
// names them, each with its models in that order; then the file's own
// that models does not name, by name. key_env becomes key; images,
// images for the models that write text at an OpenAI-compatible
// provider (Anthropic's and ChatGPT's read them anyway).
func (m *migration) providers() {
	old := yamlval.Map(m.get("providers"))
	list, _ := parseModels(yamlval.Texts(m.get("models")))
	images := m.get("images") == true
	for _, ref := range list {
		e := providers.Model{ID: ref.model}
		if images && m.compatible(ref.provider, old) {
			e.Caps = []string{"text", "images"}
		}
		m.add(ref.provider, old, e)
	}
	for _, name := range slices.Sorted(maps.Keys(old)) {
		m.entry(name, old)
	}
	if interleaved(list) {
		m.note("models: the providers now answer one after the other, each with all its models (" + strings.Join(namesOf(m.out), ", ") + "): an order that went back and forth between them cannot be kept")
	}
	if len(list) > 0 {
		m.note("models: moved to the providers list, in the same order")
	}
	if images && len(list) == 0 {
		m.note("images: no models to give it to (the environment's model): give that model caps [text, images] in the providers list")
	}
}

// interleaved: a provider comes back in list after another's model.
func interleaved(list []modelRef) bool {
	seen := map[string]bool{}
	for i, ref := range list {
		if seen[ref.provider] && list[i-1].provider != ref.provider {
			return true
		}
		seen[ref.provider] = true
	}
	return false
}

func namesOf(list []providers.Entry) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.Name)
	}
	return out
}

// compatible: name speaks the OpenAI-compatible API, or Google's, which
// read images, embed and speak as it does.
func (m *migration) compatible(name string, old map[string]interface{}) bool {
	if n, ok := providers.Native(name); ok {
		return n.Kind == providers.OpenAI || n.Kind == providers.Gemini
	}
	kind := yamlval.Text(yamlval.Map(old[name])["kind"])
	if i := slices.IndexFunc(m.out, func(p providers.Entry) bool { return p.Name == name }); i >= 0 {
		kind = m.out[i].Kind
	}
	return kind == "" || providers.HearsAndSpeaks(kind)
}

// entry is the index of name in the list made so far, added when new
// with what the old providers map said of it.
func (m *migration) entry(name string, old map[string]interface{}) int {
	if i := slices.IndexFunc(m.out, func(p providers.Entry) bool { return p.Name == name }); i >= 0 {
		return i
	}
	o := yamlval.Map(old[name])
	m.out = append(m.out, providers.Entry{Name: name, Kind: yamlval.Text(o["kind"]), Base: yamlval.Text(o["base"]), Key: yamlval.Text(o["key_env"])})
	return len(m.out) - 1
}

// add puts e last among name's models, or merges its capabilities into
// the entry of the same model.
func (m *migration) add(name string, old map[string]interface{}, e providers.Model) {
	i := m.entry(name, old)
	models := m.out[i].Models
	if j := slices.IndexFunc(models, func(x providers.Model) bool { return x.ID == e.ID }); j >= 0 {
		if len(models[j].Caps) > 0 || len(e.Caps) > 0 {
			models[j].Caps = union(capsOrText(models[j].Caps), e.Caps)
		}
		models[j].OnlyChosen = models[j].OnlyChosen && e.OnlyChosen
		return
	}
	m.out[i].Models = append(models, e)
}

// capsOrText: an entry without capabilities wrote text (it was one of
// models); given some, it keeps that.
func capsOrText(caps []string) []string {
	if len(caps) == 0 {
		return []string{"text"}
	}
	return caps
}

// mainProvider is the main model's provider as a run chose it: --provider
// or RINGIL_PROVIDER (not under a secrets store), else that of models'
// first, else the first of a list already of the new form; "" for none.
func (m *migration) mainProvider() string {
	if m.run != "" {
		return m.run
	}
	list, _ := parseModels(yamlval.Texts(m.get("models")))
	if len(list) > 0 {
		return list[0].provider
	}
	if _, isList := m.get("providers").([]interface{}); isList && len(m.out) > 0 {
		return m.out[0].Name // the new form, an old key pasted in: its first provider
	}
	return ""
}

// audio moves transcribe and speech: the model to its provider (the main
// one's when none was given), with that capability; speech's voice to
// its provider.
func (m *migration) audio() {
	old := yamlval.Map(m.get("providers"))
	for _, a := range []struct{ key, cap string }{{"transcribe", "transcribe"}, {"speech", "speech"}} {
		model := yamlval.Text(m.get(a.key + ".model"))
		if model == "" {
			if yamlval.Text(m.get(a.key+".voice")) != "" {
				m.note(a.key + ".voice: no model with it: left out; give the provider of the model that speaks voice: " + yamlval.Text(m.get(a.key+".voice")))
			}
			continue
		}
		prov := yamlval.Text(m.get(a.key + ".provider"))
		if prov == "" {
			prov = m.mainProvider()
		}
		if prov == "" || !m.compatible(prov, old) {
			m.note(a.key + ": " + model + " had no OpenAI-compatible provider (" + cmp.Or(prov, "none") + "): left out, as it never answered; give such a provider a model with caps [" + a.cap + "]")
			continue
		}
		m.add(prov, old, providers.Model{ID: model, Caps: []string{a.cap}})
		if voice := yamlval.Text(m.get(a.key + ".voice")); voice != "" {
			m.out[m.entry(prov, old)].Voice = voice
		}
		m.note(a.key + ": " + model + " moved to provider " + prov + ", as the model that does " + a.cap)
	}
}

// embedder moves the embedding model: Ollama's own (embedder kind ollama,
// with its address) to the provider ollama, or to a provider of its own
// when that one chats at another address (each keeps its host); else
// embed_model to the main provider, when it is OpenAI-compatible.
func (m *migration) embedder() {
	if yamlval.Text(m.get("embedder.kind")) == "ollama" {
		m.ollamaEmbedder()
		return
	}
	model := yamlval.Text(m.get("embed_model"))
	if model == "" {
		return
	}
	old := yamlval.Map(m.get("providers"))
	prov := m.mainProvider()
	if prov == "" || !m.compatible(prov, old) {
		m.note("embed_model: " + model + " had no OpenAI-compatible provider (" + cmp.Or(prov, "none") + "): left out, as it never embedded; give such a provider a model with caps [embed]")
		return
	}
	m.add(prov, old, providers.Model{ID: model, Caps: []string{"embed"}})
	m.embed = modelRef{prov, model}
	m.note("embed_model: " + model + " moved to provider " + prov + ", as the model that embeds")
}

// ollamaEmbedder moves embedder kind ollama. Its address becomes the
// provider ollama's only when nothing else talks to ollama (the main
// models, a profile, an address of the old providers): else it is a
// provider of its own, and each keeps its host.
func (m *migration) ollamaEmbedder() {
	old := yamlval.Map(m.get("providers"))
	model := yamlval.Text(m.get("embedder.model"))
	base, ok := ollamaAddress(yamlval.Text(m.get("embedder.url")))
	if !ok {
		m.note("embedder: Ollama's address " + yamlval.Text(m.get("embedder.url")) + " is not one (http://host:port): left out, as it never embedded")
		return
	}
	name := "ollama"
	i := m.entry(name, old)
	chat := cmp.Or(m.out[i].Base, providers.OllamaBase)
	switch {
	case !m.ollamaInUse(i):
		if base != providers.OllamaBase {
			m.out[i].Base = base
		}
	case chat != base:
		name = "ollama-embed"
		j := m.entry(name, old)
		if m.out[j].Base != "" && m.out[j].Base != base {
			m.note("embedder: ollama-embed was at " + m.out[j].Base + ": now at " + base)
		}
		m.out[j].Kind, m.out[j].Base = providers.Ollama, base
	}
	m.add(name, old, providers.Model{ID: model, Caps: []string{"embed"}})
	m.embed, m.embedAll = modelRef{name, model}, true
	m.note("embedder: Ollama's " + model + " moved to provider " + name + ", as the model that embeds")
}

// ollamaInUse: something talks to the provider ollama (entry i) but the
// embedder: its models, an address of its own, a profile's models.
func (m *migration) ollamaInUse(i int) bool {
	return len(m.out[i].Models) > 0 || m.out[i].Base != "" || profilesUse(m.get("profiles"), "ollama")
}

// profilesUse: a profile of profiles (the file's section) lists a model
// of provider.
func profilesUse(profiles interface{}, provider string) bool {
	for _, p := range yamlval.Map(profiles) {
		list, _ := parseModels(yamlval.Texts(yamlval.Map(p)["models"]))
		if slices.ContainsFunc(list, func(r modelRef) bool { return r.provider == provider }) {
			return true
		}
	}
	return false
}

// ollamaAddress is the OpenAI-compatible base of an Ollama address as
// embedder.url held it ("" the local one; no scheme is http; a trailing
// /v1 is kept once); false when it is not an address.
func ollamaAddress(url string) (string, bool) {
	url = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(url), "/"), "/v1")
	if url == "" {
		return providers.OllamaBase, true
	}
	if !strings.Contains(url, "://") {
		url = "http://" + url
	}
	if _, err := providers.ParseBase(url + "/v1"); err != nil {
		return "", false
	}
	return url + "/v1", true
}

// profiles moves the profiles' images and embed_model: the role's models
// get those capabilities in the providers list, kept for the profiles
// that choose them (Automatic never uses them); embed_model joins the
// role's models. The answer is the profiles whose models changed.
func (m *migration) profiles() map[string][]string {
	out := map[string][]string{}
	all := yamlval.Map(m.get("profiles"))
	for _, name := range slices.Sorted(maps.Keys(all)) {
		p := yamlval.Map(all[name])
		models := yamlval.Texts(p["models"])
		list, err := parseModels(models)
		switch {
		case err != nil || len(list) == 0:
			if p["images"] != nil || p["embed_model"] != nil {
				out[name] = models
				m.note("profiles." + name + ": images and embed_model go (without models of its own it is Automatic: the providers' models decide)")
			}
		case p["images"] != nil || p["embed_model"] != nil || m.inherits(list):
			out[name] = m.profile(name, p, list, models)
		}
	}
	return out
}

// inherits: a role with models of its own used Ollama's embedder always,
// and the main embedding model at the main provider; it keeps it, now
// that a role uses its models alone.
func (m *migration) inherits(list []modelRef) bool {
	if m.embed.model == "" || slices.Contains(list, m.embed) {
		return false
	}
	return m.embedAll || list[0].provider == m.mainProvider()
}

// profile moves one profile's images and embed_model, and is its models
// after. Which model embedded for it is as before: Ollama's own for every
// role; a role at the main provider the main one (its own embed_model was
// not used); a role at another provider its own.
func (m *migration) profile(name string, p map[string]interface{}, list []modelRef, models []string) []string {
	if p["images"] == true {
		m.profileImages(name, list)
	}
	e := yamlval.Text(p["embed_model"])
	switch {
	case m.inherits(list):
		models = append(models, m.embed.String())
		m.note("profiles." + name + ": " + m.embed.String() + ", the model that embedded for it, joined its models")
		if e != "" {
			m.note("profiles." + name + ".embed_model: " + e + " left out, as " + m.embed.String() + " embedded for it")
		}
	case e != "" && list[0].provider == m.mainProvider():
		m.note("profiles." + name + ".embed_model: " + e + " left out, as at the main provider the main embedding model (none) was used")
	case e != "":
		models = m.profileEmbed(name, list[0].provider, e, models)
	}
	return models
}

// profileImages gives the role's models at an OpenAI-compatible provider
// images.
func (m *migration) profileImages(name string, list []modelRef) {
	old := yamlval.Map(m.get("providers"))
	moved := false
	for _, ref := range list {
		if !m.compatible(ref.provider, old) {
			continue
		}
		moved = true
		m.add(ref.provider, old, providers.Model{ID: ref.model, Caps: []string{"text", "images"}, OnlyChosen: !m.inMain(ref)})
		if m.inMain(ref) && m.get("images") != true {
			m.note("profiles." + name + ".images: " + ref.String() + " is a main model too: it now reads images for every agent")
		}
	}
	if moved {
		m.note("profiles." + name + ".images: moved to its models' capabilities")
	}
}

// profileEmbed adds the role's own embedding model at prov.
func (m *migration) profileEmbed(name, prov, e string, models []string) []string {
	old := yamlval.Map(m.get("providers"))
	if !m.compatible(prov, old) {
		m.note("profiles." + name + ".embed_model: " + e + " left out, as " + prov + " has no embedding models (it never embedded)")
		return models
	}
	ref := modelRef{prov, e}
	m.add(prov, old, providers.Model{ID: e, Caps: []string{"embed"}, OnlyChosen: !m.inMain(ref)})
	m.note("profiles." + name + ".embed_model: " + ref.String() + " joined its models")
	return append(models, ref.String())
}

// inMain: ref is one of the top level's models.
func (m *migration) inMain(ref modelRef) bool {
	list, _ := parseModels(yamlval.Texts(m.get("models")))
	return slices.Contains(list, ref)
}

func (m *migration) note(line string) { m.notes = append(m.notes, line) }
