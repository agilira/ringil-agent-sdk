// params.go: a native's address with a part that is the user's own
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"regexp"
	"slices"
	"strings"

	"github.com/agilira/go-errors"
)

// ErrParam: a native's address lacks one of its parts, or one is not a
// name.
const ErrParam errors.ErrorCode = "PROVIDER_PARAM"

// A native's Base (and ListURL) may hold a part the user gives:
// {account}, {resource}, {region}. Its value is a name, never more of an
// address: letters, digits and hyphens, so it can neither leave its
// place in a host or a path nor name another host.
var (
	paramRE      = regexp.MustCompile(`\{([a-z]{1,16})\}`)
	paramValueRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,62}$`)
)

// maxParams bounds a native's parts.
const maxParams = 4

// Params are the parts of its address the user gives, in order.
func (n Native) Params() []string {
	var out []string
	for _, m := range paramRE.FindAllStringSubmatch(n.Base, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// Address is its base and list address with the user's parts in place.
// Every part is given, as a name, and no other.
func (n Native) Address(params map[string]string) (base, list string, err error) {
	want := n.Params()
	for k := range params {
		if !slices.Contains(want, k) {
			return "", "", errors.New(ErrParam, n.Name+" has no "+k)
		}
	}
	pairs := make([]string, 0, 2*len(want))
	for _, p := range want {
		v := params[p]
		if !paramValueRE.MatchString(v) {
			return "", "", errors.New(ErrParam, n.Name+" needs its "+p+": letters, digits and hyphens")
		}
		pairs = append(pairs, "{"+p+"}", v)
	}
	r := strings.NewReplacer(pairs...)
	return r.Replace(n.Base), r.Replace(n.ListURL), nil
}

// goodParams: its parts are few, the list's are the base's, and with
// names in place both addresses are good ones.
func (n Native) goodParams() bool {
	want := n.Params()
	if len(want) > maxParams || !n.listParamsInBase(want) {
		return false
	}
	sample := map[string]string{}
	for _, p := range want {
		sample[p] = "x"
	}
	base, list, err := n.Address(sample)
	return err == nil && !strings.ContainsAny(base+list, "{}") && goodBase(base) && goodBase(list) &&
		fixedDomain(n.Base) && fixedDomain(n.ListURL)
}

// listParamsInBase: the list's address asks no part the base does not.
func (n Native) listParamsInBase(want []string) bool {
	for _, m := range paramRE.FindAllStringSubmatch(n.ListURL, -1) {
		if !slices.Contains(want, m[1]) {
			return false
		}
	}
	return true
}

// fixedDomain: a part in the host is a whole label of a fixed domain of
// two labels at least ({resource}.openai.azure.com), never the host, the
// domain or part of a label.
func fixedDomain(address string) bool {
	if !strings.Contains(address, "{") {
		return true
	}
	_, rest, _ := strings.Cut(address, "://")
	host, _, _ := strings.Cut(rest, "/")
	labels := strings.Split(host, ".")
	last := -1
	for i, l := range labels {
		switch {
		case paramRE.MatchString(l) && paramRE.FindString(l) == l:
			last = i
		case strings.ContainsAny(l, "{}") || l == "":
			return false
		}
	}
	return len(labels)-last-1 >= 2
}
