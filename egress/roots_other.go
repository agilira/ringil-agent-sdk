// roots_other.go: systems that come with every certificate authority
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

//go:build !windows

package egress

import (
	"context"
	"net/netip"
)

type roots struct{}

func (roots) learn(context.Context, *Proxy, string, []netip.Addr, int) {}
