// yaml.go: the providers section as ringil.yaml holds it
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package providers

import (
	"slices"

	"go.yaml.in/yaml/v4"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/yamlval"
)

// providerYAML and modelYAML are the entries as written: the name first,
// empty fields left out, capabilities on one line.
type providerYAML struct {
	Name   string            `yaml:"name"`
	Title  string            `yaml:"title,omitempty"`
	Kind   string            `yaml:"kind,omitempty"`
	Base   string            `yaml:"base,omitempty"`
	Key    string            `yaml:"key,omitempty"`
	Params map[string]string `yaml:"params,omitempty,flow"`
	Voice  string            `yaml:"voice,omitempty"`
	Models []modelYAML       `yaml:"models,omitempty"`
}

type modelYAML struct {
	ID         string   `yaml:"id"`
	Caps       []string `yaml:"caps,omitempty,flow"`
	OnlyChosen bool     `yaml:"only_chosen,omitempty"`
}

// YAML is list as written in ringil.yaml, a document node of its
// own so its order holds; nil (the key removed) for no providers.
func YAML(list []Entry) interface{} {
	if len(list) == 0 {
		return nil
	}
	out := make([]providerYAML, 0, len(list))
	for _, p := range list {
		e := providerYAML{Name: p.Name, Title: p.Title, Kind: p.Kind, Base: p.Base, Key: p.Key, Params: p.Params, Voice: p.Voice}
		for _, m := range p.Models {
			e.Models = append(e.Models, modelYAML(m))
		}
		out = append(out, e)
	}
	var n yaml.Node
	if err := n.Encode(out); err != nil {
		panic("providers cannot be encoded: " + err.Error()) // strings and lists: never
	}
	return &n
}

// From reads the providers list as the writer holds it (setup
// edits it in place); anything not of its shape is left out, and the
// checks of the file refuse it when it is written.
func From(v interface{}) []Entry {
	items, _ := v.([]interface{})
	out := make([]Entry, 0, len(items))
	for _, item := range items {
		p := yamlval.Map(item)
		e := Entry{Name: yamlval.Text(p["name"]), Kind: yamlval.Text(p["kind"]), Base: yamlval.Text(p["base"]), Key: yamlval.Text(p["key"]), Voice: yamlval.Text(p["voice"]), Title: yamlval.Text(p["title"]), Params: paramsOf(p["params"])}
		models, _ := p["models"].([]interface{})
		for _, mv := range models {
			m := yamlval.Map(mv)
			e.Models = append(e.Models, Model{ID: yamlval.Text(m["id"]), Caps: yamlval.Texts(m["caps"]), OnlyChosen: m["only_chosen"] == true})
		}
		out = append(out, e)
	}
	return out
}

// paramsOf reads a provider's params, the strings among them.
func paramsOf(v interface{}) map[string]string {
	m := yamlval.Map(v)
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, x := range m {
		if s, ok := x.(string); ok {
			out[k] = s
		}
	}
	return out
}

// InProfiles: a profile of profiles (the file's section) lists a model
// of provider.
func InProfiles(profiles interface{}, provider string) bool {
	for _, p := range yamlval.Map(profiles) {
		list, _ := ParseRefs(yamlval.Texts(yamlval.Map(p)["models"]))
		if slices.ContainsFunc(list, func(r Ref) bool { return r.Provider == provider }) {
			return true
		}
	}
	return false
}
