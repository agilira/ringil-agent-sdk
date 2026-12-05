// appagents.go: the agents an app makes, each with its own prompt
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"cmp"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/memory"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/trigger"
	"github.com/agilira/ringil-agent-sdk/workflow"
)

// profilesDir holds the instructions of the agents made from the app,
// one file each, beside ringil.yaml: <config>/ringil/profiles/<name>.md.
const profilesDir = "profiles"

// The agents' API, mounted with the settings: each agent is a profile of
// ringil.yaml, with its own models, instructions, tools and memory.
//
//	GET    /v1/settings/profiles         every agent, the main one first, with its instructions
//	PUT    /v1/settings/profiles/{name}  {"title"?,"description","models"?,"model"?,"instructions"?,"tools"?,"memory"?,"max_turns"?,"thinking"?} make or replace one
//	GET    /v1/settings/tools            the tools an agent can be given, by name, with what each does
//	DELETE /v1/settings/profiles/{name}  remove one no trigger or chat uses
//
// serve takes a change at once: a new agent answers its next run, one
// removed takes none. "default" is the main agent: its title, description
// and instructions are its own (agent: in ringil.yaml), the rest are the
// other settings; it is renamed, never removed.
func (c *cli) mountProfiles(octx *orpheus.Context, srv *serve.Server) {
	srv.Mount("GET /v1/settings/profiles", http.HandlerFunc(c.getProfiles))
	srv.Mount("PUT /v1/settings/profiles/{name}", c.putProfile(octx))
	srv.Mount("DELETE /v1/settings/profiles/{name}", http.HandlerFunc(c.deleteProfile))
	srv.Mount("GET /v1/settings/tools", c.getTools(octx))
}

// ProfileOut is an agent as the app shows it.
type ProfileOut struct {
	Name string `json:"name"`
	// Main: the main agent, "default"; only its title, description and
	// instructions are its own.
	Main        bool     `json:"main,omitzero"`
	Title       string   `json:"title,omitzero"`
	Description string   `json:"description,omitzero"`
	Models      []string `json:"models"`
	// Model is the one its chats start with, "" the first of its models.
	Model string `json:"model,omitzero"`
	// Instructions is the text of its instructions file; InstructionsPath
	// where it is.
	Instructions     string `json:"instructions"`
	InstructionsPath string `json:"instructions_path,omitzero"`
	// Tools nil: every tool; a list, only those.
	Tools    *[]string `json:"tools"`
	Memory   string    `json:"memory,omitzero"`
	MaxTurns int       `json:"max_turns,omitzero"`
	// Thinking is how much its models think: low, medium, high, extra or
	// max; "" each model's default.
	Thinking string `json:"thinking,omitzero"`
}

func (c *cli) getProfiles(w http.ResponseWriter, _ *http.Request) {
	f := c.conf()
	text, ok := agentInstructions(w, "default", f.Agent.Instructions)
	if !ok {
		return
	}
	out := make([]ProfileOut, 0, 1+len(f.Profiles))
	out = append(out, ProfileOut{Name: "default", Main: true, Title: f.Agent.Title, Description: f.Agent.Description,
		Models: nonNil(f.textModels(c.caps.get(c))), Model: f.Agent.Model, Instructions: text, InstructionsPath: f.Agent.Instructions, Thinking: f.Agent.Thinking})
	for _, name := range names(f.Profiles) {
		p := f.Profiles[name]
		if text, ok = agentInstructions(w, name, p.Instructions); !ok {
			return
		}
		out = append(out, ProfileOut{Name: name, Title: p.Title, Description: p.Description, Models: nonNil(p.Models), Model: p.Model, Instructions: text,
			InstructionsPath: p.Instructions, Tools: p.Tools, Memory: p.Memory, MaxTurns: p.MaxTurns, Thinking: p.Thinking})
	}
	writeJSON(w, http.StatusOK, out)
}

// agentInstructions is the text of agent name's instructions file at
// path, "" for none; false when it failed, said on w.
func agentInstructions(w http.ResponseWriter, name, path string) (string, bool) {
	if path == "" {
		return "", true
	}
	data, err := readPrivate(path)
	if err != nil && !os.IsNotExist(err) {
		fail(w, http.StatusInternalServerError, "SETTINGS_INSTRUCTIONS", "the instructions of "+name+": "+describe(err))
		return "", false
	}
	return string(data), true
}

// profileIn is an agent as the app sends it; Instructions nil keeps the
// file the agent has.
type profileIn struct {
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Models       []string  `json:"models,omitempty"`
	Model        string    `json:"model,omitempty"`
	Instructions *string   `json:"instructions,omitempty"`
	Tools        *[]string `json:"tools,omitempty"`
	Memory       string    `json:"memory,omitempty"`
	MaxTurns     int       `json:"max_turns,omitempty"`
	Thinking     string    `json:"thinking,omitempty"`
}

func (c *cli) putProfile(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		var in profileIn
		if !decodeJSONLimit(w, r, &in, 8*agent.MaxInstructions) { // room for JSON's escapes
			return
		}
		if msg := c.checkProfileIn(octx, name, in); msg != "" {
			fail(w, http.StatusBadRequest, "SETTINGS_INPUT", msg)
			return
		}
		wrote := false
		if name == "default" {
			wrote = c.writeMain(w, in)
		} else {
			wrote = c.writeProfile(w, name, in)
		}
		if wrote {
			c.answerInForce(w)
		}
	}
}

// checkProfileIn says what is wrong with an agent the app sends, "" for
// nothing: its name, its description, its instructions, its tools.
func (c *cli) checkProfileIn(octx *orpheus.Context, name string, in profileIn) string {
	if name == "default" {
		if msg := checkMainIn(in); msg != "" {
			return msg
		}
		return c.unknownModel(in.Model, c.conf().textModels(c.caps.get(c)))
	}
	if !profileName.MatchString(name) || strings.EqualFold(name, "default") {
		return "an agent's name is 1-64 letters, digits, - and _, and not default"
	}
	if msg := checkProfileCommon(in); msg != "" {
		return msg
	}
	if twin := caseTwin(c.conf().Profiles, name); twin != "" {
		return "agent " + twin + " differs only in case: its instructions file would be the same on some systems"
	}
	return c.checkModelAndTools(octx, name, in)
}

// checkModelAndTools: the model it starts with is one of its models (its
// own, else the main agent's), and its tools are there. A tool already
// in its list that is not there now (an MCP server away) stays: the app
// sends back what it had (audit 04/12).
func (c *cli) checkModelAndTools(octx *orpheus.Context, name string, in profileIn) string {
	own := in.Models
	if len(own) == 0 {
		own = c.conf().textModels(c.caps.get(c))
	}
	if msg := c.unknownModel(in.Model, own); msg != "" || in.Tools == nil {
		return msg
	}
	var had []string
	if old := c.conf().Profiles[name].Tools; old != nil {
		had = *old
	}
	added := slices.DeleteFunc(slices.Clone(*in.Tools), func(n string) bool { return slices.Contains(had, n) })
	return c.unknownTools(octx, added, in.Memory != "off")
}

// unknownModel says why model cannot be an agent's start, "" when it can
// (or is ""): one of the models it answers with, provider:model.
func (c *cli) unknownModel(model string, models []string) string {
	if model == "" {
		return ""
	}
	if _, err := parseModel(model); err != nil {
		return "model: " + describe(err)
	}
	if !slices.Contains(models, model) {
		return "model " + model + " is not one of the agent's models"
	}
	return ""
}

func checkProfileCommon(in profileIn) string {
	switch {
	case checkTitle(in.Title) != "":
		return checkTitle(in.Title)
	case len(in.Description) > 1024:
		return "the description is at most 1 KiB"
	case in.Instructions != nil && (len(*in.Instructions) > agent.MaxInstructions || !utf8.ValidString(*in.Instructions)):
		return "the instructions are UTF-8 text of at most " + strconv.Itoa(agent.MaxInstructions>>10) + " KiB"
	case checkThinking(in.Thinking) != "":
		return checkThinking(in.Thinking)
	}
	return ""
}

// checkMainIn says what is wrong with the main agent the app sends: its
// title, description and instructions are all it has of its own.
func checkMainIn(in profileIn) string {
	if msg := checkProfileCommon(in); msg != "" {
		return msg
	}
	if len(in.Models) > 0 || in.Tools != nil || in.Memory != "" || in.MaxTurns != 0 {
		return "the main agent's models, tools, memory and limits are in the settings"
	}
	return ""
}

// writeMain writes the main agent's own: its instructions file
// (<config>/ringil/profiles/default.md: no profile is named default), then
// agent: in ringil.yaml; as writeProfile.
func (c *cli) writeMain(w http.ResponseWriter, in profileIn) bool {
	defer c.lockKeep()()
	if c.settings == nil || c.settings.path == "" {
		fail(w, http.StatusConflict, "SETTINGS_NO_FILE", "serve runs without a configuration directory: there is no ringil.yaml for the agents")
		return false
	}
	p := profile{Title: in.Title, Description: in.Description, Model: in.Model, Thinking: in.Thinking}
	own, undo := "", func() {}
	if in.Instructions != nil {
		own = filepath.Join(filepath.Dir(c.settings.path), profilesDir, "default.md")
		var err error
		if undo, err = replaceFile(own, []byte(*in.Instructions)); err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_INSTRUCTIONS", describe(err))
			return false
		}
	}
	if err := c.changeLocked(func(next *config) {
		p.Instructions = cmp.Or(own, next.Agent.Instructions)
		next.Agent = p
	}, func(ed *edit) {
		ed.set("agent", map[string]interface{}{})
		ed.set("agent.title", p.Title)
		ed.set("agent.description", p.Description)
		ed.set("agent.default_model", p.Model)
		ed.set("agent.instructions", c.asWritten(p.Instructions))
		ed.set("agent.thinking", p.Thinking)
	}); err != nil {
		undo()
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return false
	}
	return true
}

// caseTwin is a profile whose name differs from name only in case.
func caseTwin(all map[string]profile, name string) string {
	for n := range all {
		if n != name && strings.EqualFold(n, name) {
			return n
		}
	}
	return ""
}

// writeProfile writes the agent's instructions file, then its entry, on
// ringil.yaml as it is on disk (the watcher's copy lags behind: an entry
// written a moment ago keeps its instructions); the caller holds keepMu.
// A file written for an entry that is then refused is put back as it was.
// Paths are written from ringil.yaml's folder (asWritten).
func (c *cli) writeProfile(w http.ResponseWriter, name string, in profileIn) bool {
	defer c.lockKeep()()
	if c.settings == nil || c.settings.path == "" {
		fail(w, http.StatusConflict, "SETTINGS_NO_FILE", "serve runs without a configuration directory: there is no ringil.yaml for the agents")
		return false
	}
	p := profile{Title: in.Title, Description: in.Description, Models: in.Models, Model: in.Model, Tools: in.Tools,
		Memory: in.Memory, MaxTurns: in.MaxTurns, Thinking: in.Thinking}
	own, undo := "", func() {}
	if in.Instructions != nil {
		own = filepath.Join(filepath.Dir(c.settings.path), profilesDir, name+".md")
		var err error
		if undo, err = replaceFile(own, []byte(*in.Instructions)); err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_INSTRUCTIONS", describe(err))
			return false
		}
	}
	if err := c.changeLocked(func(next *config) {
		p.Instructions = cmp.Or(own, next.Profiles[name].Instructions)
		if next.Profiles == nil {
			next.Profiles = map[string]profile{}
		}
		next.Profiles[name] = p
	}, func(ed *edit) { setProfile(ed, "profiles."+name, p, c.asWritten(p.Instructions)) }); err != nil {
		undo()
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", describe(err))
		return false
	}
	return true
}

// setProfile writes p at at, its instructions as instructions.
func setProfile(ed *edit, at string, p profile, instructions string) {
	ed.set(at, map[string]interface{}{})
	ed.set(at+".title", p.Title)
	ed.set(at+".description", p.Description)
	ed.set(at+".models", listOrNil(p.Models))
	ed.set(at+".default_model", p.Model)
	ed.set(at+".instructions", instructions)
	if p.Tools != nil {
		ed.set(at+".tools", *p.Tools)
	}
	ed.set(at+".memory", p.Memory)
	ed.set(at+".max_turns", zeroIntAsNone(p.MaxTurns))
	ed.set(at+".thinking", p.Thinking)
}

// deleteProfile removes an agent no trigger and no chat uses, and the
// instructions file the app made for it.
func (c *cli) deleteProfile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !profileName.MatchString(name) || name == "default" {
		fail(w, http.StatusNotFound, "SETTINGS_NOT_FOUND", "no agent "+name)
		return
	}
	if users := c.profileUsers(name); len(users) > 0 {
		fail(w, http.StatusConflict, "SETTINGS_IN_USE", "agent "+name+" is used by "+joinNames(users)+": change them first")
		return
	}
	own := ""
	if c.settings != nil && c.settings.path != "" {
		own = filepath.Join(filepath.Dir(c.settings.path), profilesDir, name+".md")
	}
	removed := false
	c.change(statusOf(w, &removed), func(next *config) *refusal {
		if _, ok := next.Profiles[name]; !ok {
			return notFound("no agent " + name)
		}
		delete(next.Profiles, name)
		return nil
	}, func(ed *edit) { ed.set("profiles."+name, nil) })
	if removed && own != "" {
		go c.removeWhenUnnamed(name, own)
	}
}

// removeWhenUnnamed removes the instructions file the app made for an
// agent once the revision without it is in force: the one in force still
// follows the file, and would be refused without it. It looks at the file
// on disk too, under keepMu as the agents' writes: an agent of the same
// name made again meanwhile keeps its file (audit 27/11).
func (c *cli) removeWhenUnnamed(name, path string) {
	for range 500 {
		if _, named := c.conf().Profiles[name]; !named {
			c.removeIfUnnamedOnDisk(name, path)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (c *cli) removeIfUnnamedOnDisk(name, path string) {
	defer c.lockKeep()()
	disk, err := c.settings.onDisk(c)
	if err != nil {
		return // left: a file too many is harmless, one too few stops the watcher
	}
	// Kept while anything still names it: another agent, the main one or
	// the user's instructions may have been pointed at it by hand (audit
	// 28/11: removed, it failed every revision until written again).
	if _, named := disk.Profiles[name]; !named && !slices.Contains(c.settings.pathsOf(disk), path) {
		_ = os.Remove(path) // #nosec G703 -- the app's own file for the agent, its name checked by profileName
	}
}

// profileUsers are the triggers, workflows and chat settings that name
// an agent.
func (c *cli) profileUsers(name string) []string {
	var users []string
	f := c.conf()
	if f.Serve.MemberProfile == name {
		users = append(users, "serve.member_profile")
	}
	if f.Serve.PublicProfile == name {
		users = append(users, "serve.public_profile")
	}
	if c.serveCtx != nil && a2aProfile(c.serveCtx) == name {
		users = append(users, "serve --profile")
	}
	users = append(append(users, c.triggersOf(func(t trigger.Trigger) bool { return t.Profile == name })...), c.workflowsWith(name)...)
	return append(users, c.cardsFor(name)...)
}

// cardsFor names the projects' cards given to an agent.
func (c *cli) cardsFor(agent string) []string {
	s, err := c.projectStore()
	if err != nil {
		return []string{"the projects (" + describe(err) + ")"}
	}
	defer closeQuietly(s)
	list, err := s.List()
	if err != nil {
		return []string{"the projects, one of which cannot be read (" + describe(err) + ")"}
	}
	var out []string
	for _, p := range list {
		cards, err := s.Cards(p.ID)
		if err != nil {
			out = append(out, "project "+p.ID+" (its board cannot be read)")
		}
		for _, card := range cards {
			if card.Agent == agent {
				out = append(out, "card "+card.ID+" of project "+p.ID)
			}
		}
	}
	return out
}

// triggersOf names the triggers that match.
func (c *cli) triggersOf(match func(trigger.Trigger) bool) []string {
	store, err := c.triggerStore()
	if err != nil {
		return []string{"the triggers (" + describe(err) + ")"}
	}
	defer closeQuietly(store)
	list, err := store.Triggers()
	if err != nil {
		return []string{"the triggers (" + describe(err) + ")"}
	}
	var out []string
	for _, t := range list {
		if match(t) {
			out = append(out, "trigger "+t.Name)
		}
	}
	return out
}

// workflowsWith names the saved workflows with a step on worker.
func (c *cli) workflowsWith(worker string) []string {
	lib, err := c.savedWorkflows()
	if err != nil {
		return []string{"the workflows (" + describe(err) + ")"}
	}
	defer closeQuietly(lib)
	list, err := lib.List()
	if err != nil {
		return []string{"the workflows (" + describe(err) + ")"}
	}
	var out []string
	for _, s := range list {
		if slices.ContainsFunc(s.Plan.Steps, func(st workflow.Step) bool { return st.Worker == worker }) {
			out = append(out, "workflow "+s.Name)
		}
	}
	return out
}

var memoryTools = map[string]bool{"remember": true, "recall": true, "forget": true}

func hasProfileTool(reg agent.Registry, name string, withMemory bool) bool {
	if reg == nil {
		return false
	}
	return reg.Has(name) || (withMemory && memoryTools[name])
}

// unknownTools says which of names an agent cannot list: tools there are
// not, or tools that reach the user's own artifacts; "" when all are
// fine.
func (c *cli) unknownTools(octx *orpheus.Context, list []string, withMemory bool) string {
	if len(list) == 0 {
		return ""
	}
	r := c.forRun()
	defer r.shutdown()
	r.role = &profile{Tools: &[]string{}}
	reg, err := r.tools(octx, nil, nil)
	if err != nil {
		return "the tools cannot be listed: " + describe(err)
	}
	for _, n := range list {
		switch {
		case ownersOnly[n]:
			return "an agent that lists its tools cannot have " + n + ": it reaches the user's own artifacts"
		case !hasProfileTool(reg, n, withMemory):
			return "no tool " + n
		}
	}
	return ""
}

// replaceFile writes data to path, private, and returns how to put back
// what was there before.
func replaceFile(path string, data []byte) (undo func(), err error) {
	old, rerr := readPrivate(path)
	if err := writePrivateFile(path, data); err != nil {
		return nil, err
	}
	return func() {
		if rerr == nil {
			_ = writePrivateFile(path, old)
		} else {
			_ = os.Remove(path) // #nosec G703 -- the file just written, by a path of the app's own
		}
	}, nil
}

// statusOf wraps w to note whether the change succeeded (204).
func statusOf(w http.ResponseWriter, ok *bool) http.ResponseWriter {
	return &statusWriter{ResponseWriter: w, ok: ok}
}

type statusWriter struct {
	http.ResponseWriter
	ok *bool
}

func (s *statusWriter) WriteHeader(code int) {
	*s.ok = code == http.StatusNoContent
	s.ResponseWriter.WriteHeader(code)
}

func listOrNil(list []string) interface{} {
	if len(list) == 0 {
		return nil
	}
	return list
}

func zeroIntAsNone(v int) interface{} {
	if v == 0 {
		return nil
	}
	return v
}

func trueOrNone(v bool) interface{} {
	if !v {
		return nil
	}
	return true
}

func joinNames(list []string) string {
	slices.Sort(list)
	return strings.Join(list, ", ")
}

// ToolOut is a tool an agent can be given, as the app's switches show it.
type ToolOut struct {
	Name        string `json:"name"`
	Description string `json:"description,omitzero"`
	// Memory: one of the memory's own, there only with a memory on.
	Memory bool `json:"memory,omitzero"`
}

// getTools lists the tools an agent's list may name, by name: those that
// reach the user's own artifacts never (an agent with all its tools has
// them), a companion goes with its tool (bash_output with bash), the
// memory's own with a memory on.
func (c *cli) getTools(octx *orpheus.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		r := c.forRun()
		defer r.shutdown()
		r.role = &profile{Tools: &[]string{}}
		reg, err := r.tools(octx, nil, nil)
		if err != nil {
			fail(w, http.StatusInternalServerError, "SETTINGS_TOOLS", "the tools cannot be listed: "+describe(err))
			return
		}
		writeJSON(w, http.StatusOK, profileTools(reg))
	}
}

// profileTools are reg's tools an agent's list may name, sorted by name,
// and the memory's own.
func profileTools(reg agent.Registry) []ToolOut {
	follow := map[string]bool{}
	for _, list := range companions {
		for _, n := range list {
			follow[n] = true
		}
	}
	out := []ToolOut{}
	var specs []agent.ToolSpec
	if reg != nil {
		specs = reg.Specs()
	}
	for _, s := range specs {
		if !ownersOnly[s.Name] && !follow[s.Name] && !memoryTools[s.Name] {
			out = append(out, ToolOut{Name: s.Name, Description: firstLine(s.Description)})
		}
	}
	for _, t := range memory.Tools(nil) { // their words, no memory reached
		s := t.Spec()
		out = append(out, ToolOut{Name: s.Name, Description: firstLine(s.Description), Memory: true})
	}
	slices.SortFunc(out, func(a, b ToolOut) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// firstLine is s up to its first line break, what a switch shows.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
