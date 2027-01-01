// endpoint.go: a provider resolved: where requests go
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package providers

import (
	"cmp"
	"strings"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/clierr"
)

// Endpoint is a provider resolved: where requests go, and with which key.
type Endpoint struct {
	Name    string
	Kind    string
	Base    string
	KeyName string // "" for none
	// Ollama: an Ollama server, whose own API embeds (with prefixes and
	// dimensions); its kind is openai for everything else.
	Ollama bool
	// ListURL is a native's own list, at its own base with its parts in
	// place; "" at another base, or with no list of its own.
	ListURL string
}

// At resolves a provider: the file's entry over the native of
// the same name, field by field. A native needs no entry: a profile or
// --provider may name it.
func (l List) At(name string) (Endpoint, error) {
	n, isNative := Native(name)
	own, isOwn := l.Named(name)
	if !isNative && !isOwn {
		return Endpoint{}, errors.New(clierr.Usage, "no provider "+name+": a native one ("+strings.Join(nativeNames(), ", ")+") or one of ringil.yaml's providers")
	}
	keyName := own.Key
	if keyName == "" && isNative {
		keyName = n.Key
	}
	kind, ollama := cmp.Or(n.Kind, own.Kind, OpenAI), n.Listing == catalog.FormatOllama
	if kind == Ollama {
		kind, ollama = OpenAI, true
	}
	ep := Endpoint{Name: name, Kind: kind, Base: own.Base, KeyName: keyName, Ollama: ollama}
	if isNative && (own.Base == "" || strings.TrimRight(own.Base, "/") == strings.TrimRight(n.Base, "/")) {
		return ep, ep.atNative(n, own.Params)
	}
	return ep, nil
}

// atNative puts ep at a native's own address, with the parts one gives,
// and its list there.
func (ep *Endpoint) atNative(n catalog.Native, params map[string]string) error {
	base, list, err := n.Address(params)
	if err != nil {
		return errors.New(clierr.Usage, "providers."+n.Name+": "+paramsWanted(n))
	}
	ep.Base = base
	if n.Listing != "" {
		ep.ListURL = cmp.Or(list, strings.TrimRight(base, "/")+"/models")
	}
	return nil
}
