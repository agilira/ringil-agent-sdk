// migrate.go: what a run says to move an earlier ringil.yaml, and what it hears
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/agilira/orpheus/pkg/orpheus"

	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/migrate"
	"github.com/agilira/ringil-agent-sdk/secrets"
)

// runProviderOf is ctx's provider put first; with no ctx (a reload), none.
func (c *cli) runProviderOf(ctx *orpheus.Context) migrate.Run {
	if ctx == nil {
		return migrate.Run{}
	}
	if v := strings.TrimSpace(ctx.GetGlobalFlagString("provider")); v != "" {
		return migrate.Run{Name: v}
	}
	res, err := c.baseResolver(ctx)
	if err != nil {
		return migrate.Run{}
	}
	v, found, err := secrets.Lookup(ctx.Context(), res, "RINGIL_PROVIDER")
	if err != nil || !found {
		return migrate.Run{}
	}
	return migrate.Run{Name: strings.TrimSpace(v), FromEnv: true}
}

// migrateConfig moves the file at path to the form of now, saying what moved.
func (c *cli) migrateConfig(path string, run migrate.Run) error {
	said, err := migrate.Config(path, run)
	for _, line := range said {
		c.note(line)
	}
	return err
}

// sayGoneVariables says, for each such variable set, that it does nothing
// now and where its setting went (a container that sets it would else
// lose memory by meaning or voice without a word).
func (c *cli) sayGoneVariables(ctx *orpheus.Context) {
	res, err := c.baseResolver(ctx)
	if err != nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(migrate.GoneVariables)) {
		if v, found, _ := secrets.Lookup(ctx.Context(), res, name); found && v != "" {
			c.note(name + " is gone, and does nothing: give a provider of ringil.yaml a model with caps [" + migrate.GoneVariables[name] + "] (a voice: the provider's voice)")
		}
	}
}
