// appbudget.go: the budget page's API — the monthly limit, the month's
// spend, and each active model's price
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"net/http"
	"time"

	"github.com/agilira/ringil-agent-sdk/catalog"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/configfile"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The budget API, mounted with the settings:
//
//	GET  /v1/settings/budget                 {"monthly_limit","spent","models":[{"model","input","output","source"}]}
//	PUT  /v1/settings/budget                 {"monthly_limit"} US dollars, 0 none
//	GET  /v1/settings/budget/months          {"current","months":[{"month","total","models"}]} the oldest first
//	PUT  /v1/settings/prices/{model}         {"input","output"} US dollars a million tokens, the person's own
//	DELETE /v1/settings/prices/{model}       back to the downloaded list's
//
// A model is provider:model; its price is kept by the model's name (prices:
// in ringil.yaml), as the list keeps it.
func (c *cli) mountBudget(srv *serve.Server) {
	srv.Mount("GET /v1/settings/budget", http.HandlerFunc(c.getBudget))
	srv.Mount("PUT /v1/settings/budget", http.HandlerFunc(c.putBudget))
	srv.Mount("GET /v1/settings/budget/months", http.HandlerFunc(c.getMonths))
	srv.Mount("PUT /v1/settings/prices/{model...}", http.HandlerFunc(c.putPrice))
	srv.Mount("DELETE /v1/settings/prices/{model...}", http.HandlerFunc(c.deletePrice))
}

// Budget is what GET /v1/settings/budget answers.
type Budget struct {
	MonthlyLimit float64      `json:"monthly_limit,omitzero"`
	Spent        monthSpend   `json:"spent"`
	Models       []ModelPrice `json:"models"`
}

// ModelPrice is an active model's price, in US dollars a million tokens.
// Source: "mine" (ringil.yaml), "list" (the downloaded list), "free" (a
// subscription or this machine: priced at zero), "" none known.
type ModelPrice struct {
	Model  string  `json:"model"`
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
	Source string  `json:"source,omitzero"`
}

func (c *cli) getBudget(w http.ResponseWriter, r *http.Request) {
	f := c.conf()
	out := Budget{MonthlyLimit: f.MonthlyLimit, Models: []ModelPrice{}}
	if l := c.ledger(); l != nil {
		out.Spent = l.Spent()
	}
	for _, m := range f.withCap(c.caps.get(c), f.listed(), catalog.Text) {
		out.Models = append(out.Models, c.modelPrice(r, m))
	}
	writeJSON(w, http.StatusOK, out)
}

// modelPrice is m's price and where it comes from.
func (c *cli) modelPrice(r *http.Request, m providers.Ref) ModelPrice {
	out := ModelPrice{Model: m.String()}
	if ep, err := c.conf().Providers.At(m.Provider); err == nil && (ep.Kind == providers.ChatGPT || local(ep.Base)) {
		out.Source = "free"
		return out
	}
	if p, ok := c.conf().priceTable().Lookup(m.Model); ok { // as the cost finds it
		out.Input, out.Output, out.Source = p.Input, p.Output, "mine"
		return out
	}
	if p, ok := c.priceOf(r.Context(), m.Model); ok {
		out.Input, out.Output, out.Source = p.Input, p.Output, "list"
	}
	return out
}

// getMonths is every month's spend, for the chart of the budget page.
func (c *cli) getMonths(w http.ResponseWriter, _ *http.Request) {
	out := struct {
		Current string       `json:"current"` // the server's month: the page's last bar
		Months  []monthSpend `json:"months"`
	}{Current: time.Now().Format("2006-01"), Months: []monthSpend{}}
	if l := c.ledger(); l != nil {
		out.Current, out.Months = l.month(), l.Months()
	}
	writeJSON(w, http.StatusOK, out)
}

type budgetIn struct {
	MonthlyLimit float64 `json:"monthly_limit"`
}

func (c *cli) putBudget(w http.ResponseWriter, r *http.Request) {
	var in budgetIn
	if !decodeJSON(w, r, &in) {
		return
	}
	c.change(w, func(next *config) *refusal {
		if !dollars(in.MonthlyLimit) {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", "monthly_limit is an amount in US dollars, not below zero"}
		}
		next.MonthlyLimit = in.MonthlyLimit
		return nil
	}, func(ed *configfile.Edit) {
		ed.Set("monthly_limit", zeroAsNone(in.MonthlyLimit))
	})
}

type priceIn struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
}

func (c *cli) putPrice(w http.ResponseWriter, r *http.Request) {
	var in priceIn
	if !decodeJSON(w, r, &in) {
		return
	}
	c.setPrice(w, r.PathValue("model"), &priceEntry{Input: in.Input, Output: in.Output})
}

func (c *cli) deletePrice(w http.ResponseWriter, r *http.Request) {
	c.setPrice(w, r.PathValue("model"), nil)
}

// setPrice sets the person's price of model (provider:model), or takes it
// away (nil). The prices are written whole: a model's name may hold dots.
func (c *cli) setPrice(w http.ResponseWriter, model string, e *priceEntry) {
	m, err := providers.ParseRef(model)
	if err != nil {
		fail(w, http.StatusBadRequest, "SETTINGS_INPUT", "a model is provider:model")
		return
	}
	var all map[string]priceEntry
	c.change(w, func(next *config) *refusal {
		if e != nil && (!dollars(e.Input) || !dollars(e.Output)) {
			return &refusal{http.StatusBadRequest, "SETTINGS_INPUT", "a price is an amount in US dollars, not below zero"}
		}
		next.Prices = cloneMap(next.Prices)
		if e == nil {
			delete(next.Prices, m.Model)
		} else {
			next.Prices[m.Model] = *e
		}
		all = next.Prices
		return nil
	}, func(ed *configfile.Edit) {
		ed.Set("prices", pricesYAML(all))
	})
}

// pricesYAML is the prices as ringil.yaml writes them; nil for none.
func pricesYAML(all map[string]priceEntry) interface{} {
	if len(all) == 0 {
		return nil
	}
	out := map[string]interface{}{}
	for name, e := range all {
		v := map[string]interface{}{"input": e.Input, "output": e.Output}
		if e.CacheRead != 0 {
			v["cache_read"] = e.CacheRead
		}
		if e.CacheWrite != 0 {
			v["cache_write"] = e.CacheWrite
		}
		if e.ImageOutput != 0 {
			v["image_output"] = e.ImageOutput
		}
		out[name] = v
	}
	return out
}

func cloneMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
