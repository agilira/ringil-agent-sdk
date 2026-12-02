// security_test.go: the catalog at its limits
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
)

// FuzzParseOpenRouter: a list from the network, whatever it holds, never
// panics and never yields a capability that does not exist.
func FuzzParseOpenRouter(f *testing.F) {
	if b, err := os.ReadFile("testdata/openrouter.json"); err == nil {
		f.Add(b)
	}
	f.Add([]byte(`{"data":[{"id":"a/b:c"},{"id":"/","architecture":{"output_modalities":["text","text"],"input_modalities":[null]}}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := ParseOpenRouter(b)
		if err != nil {
			return
		}
		for name, s := range m {
			if s&^AllCaps != 0 || s == 0 || len(name) > maxName {
				t.Fatalf("%q: %b", name, s)
			}
		}
	})
}

// FuzzParseListing: a provider's list, in any format, never panics and
// never yields a name that is empty, too long or holds a line break.
func FuzzParseListing(f *testing.F) {
	f.Add(uint8(0), []byte(`{"data":[{"id":"a","created":-9223372036854775808},{"id":"b","created":9223372036854775807}]}`))
	f.Add(uint8(1), []byte(`{"data":[{"id":"c","capabilities":{"image_input":{"supported":true}}}]}`))
	f.Add(uint8(3), []byte(`{"models":[{"name":"models/"}]}`))
	f.Add(uint8(4), []byte(`[{"model_id":"x"}]`))
	f.Add(uint8(0), []byte(` [{"id":"a"},null,{"id":7}]`)) // the bare list (Together's)
	f.Add(uint8(6), []byte(`{"result":[{"name":"@cf/a","task":{"name":"Text Generation"},"properties":[{"property_id":"context_window","value":"-1"},{"property_id":"vision","value":[1]}]}]}`))
	formats := []Format{FormatOpenAI, FormatAnthropic, FormatMistral, FormatGoogle, FormatElevenLabs, FormatOllama, FormatCloudflare}
	f.Fuzz(func(t *testing.T, which uint8, b []byte) {
		list, err := ParseListing(formats[int(which)%len(formats)], b)
		if err != nil {
			return
		}
		for _, m := range list {
			if !goodID(m.ID) || bound(m.Title) != m.Title || m.ContextWindow < 0 {
				t.Fatalf("%+v", m)
			}
		}
	})
}

// FuzzParseRules: rules from the network are valid or refused whole, and
// resolving with valid ones never panics.
func FuzzParseRules(f *testing.F) {
	if b, err := os.ReadFile("rules.json"); err == nil {
		f.Add(b, "anthropic", "claude-opus-5-5")
	}
	f.Add([]byte(`{"version":1,"rules":[{"match":"*","force":["text"],"drop":["text"]}]}`), "", "a/b:c")
	f.Fuzz(func(t *testing.T, b []byte, provider, id string) {
		r, err := ParseRules(b)
		if err != nil {
			return
		}
		for _, m := range Resolve(provider, []Listed{{ID: id, Known: AllCaps, Caps: 0xffff}}, Known{}, r) {
			if m.Caps&^AllCaps != 0 {
				t.Fatalf("%+v", m)
			}
		}
	})
}

// FuzzSet: any JSON makes a set of known capabilities or an error.
func FuzzSet(f *testing.F) {
	f.Add([]byte(`["text","x",""]`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var s Set
		if json.Unmarshal(b, &s) == nil && s&^AllCaps != 0 {
			t.Fatalf("%b", s)
		}
	})
}

// Names and titles from a list never carry a character that is not text.
func TestControlCharactersRefused(t *testing.T) {
	body := `{"data":[{"id":"a\u001b[31m"},{"id":"b\u202e"},{"id":"c\u200b"},{"id":"ok","display_name":"x\u001b]0;pwn\u0007"}]}`
	got, err := ParseListing(FormatAnthropic, []byte(body))
	if err != nil || len(got) != 1 || got[0].ID != "ok" || got[0].Title != "" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParseRules([]byte(`{"version":1,"providers":[{"name":"p","kind":"openai","title":"\u001b[2J"}]}`)); err == nil {
		t.Fatal("a title with a control character accepted")
	}
}

// A model list's address in the rules is HTTPS, or HTTP to this machine
// only: rules from the network never send a key elsewhere in the clear.
func TestRulesAddresses(t *testing.T) {
	for base, ok := range map[string]bool{
		"https://api.example.com/v1": true, "http://127.0.0.1:11434/v1": true, "http://localhost:1/x": false, "http://[::1]:1/x": true,
		"http://example.com": false, "http://127.0.0.1.evil.example": false, "https://x.example/#f": false, "https://": false, "file:///etc/passwd": false,
		"https://user:pass@example.com": false, "https://" + strings.Repeat("a", maxName): false,
	} {
		if goodBase(base) != ok {
			t.Errorf("%s: %v", base, !ok)
		}
	}
}

func TestRulesNilAndPatterns(t *testing.T) {
	got := Resolve("openai", []Listed{{ID: "x", Known: SetOf(Text), Caps: SetOf(Text)}}, Known{}, nil)
	if len(got) != 1 || got[0].Caps != SetOf(Text) {
		t.Fatalf("Resolve with nil rules: %+v", got)
	}
	for pat, want := range map[string]bool{
		"gpt-5-[0-9]": true,
		"claude-*":    true,
		"*embed*":     true,
		`abc\[def`:    true,
		"abc[":        false,
		`abc\`:        false,
		"abc[^]":      false,
		"abc[]":       false,
	} {
		if goodPattern(pat) != want {
			t.Errorf("goodPattern(%q) = %v, want %v", pat, !want, want)
		}
	}
}

// models.dev's catalog is input from the network: whatever it holds, it
// is read or refused, never more than the capabilities there are.
func FuzzParseModelsDev(f *testing.F) {
	f.Add([]byte(`{"p":{"models":{"m":{"id":"m","modalities":{"input":["text","image"],"output":["text"]}}}}}`))
	f.Add([]byte(`{"p":{"models":{"m":{"id":"m","type":"embedding"}}}}`))
	f.Add([]byte(`{"p\u0000":{"models":{"\u0000":{}}}}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		d, err := ParseModelsDev(body)
		if err != nil {
			return
		}
		for _, m := range d.byProvider {
			for _, s := range m {
				if s&^AllCaps != 0 {
					t.Fatalf("caps beyond the set: %b", s)
				}
			}
		}
	})
}

// A part of an address taken is a name in its place: the address keeps
// the provider's own host, path and no query of the user's (02/12).
func FuzzNativeAddress(f *testing.F) {
	for _, s := range []string{"my-res", "evil.com", "a/b", "x?y", "x#", "@h", "%2e", "a\nb", "ü", ""} {
		f.Add(s)
	}
	r := BuiltIn()
	f.Fuzz(func(t *testing.T, v string) {
		for name, part := range map[string]string{"azure": "resource", "cloudflare": "account", "bedrock": "region"} {
			n, _ := r.Native(name)
			base, list, err := n.Address(map[string]string{part: v})
			if err == nil && (!inPlace(n, base) || list != "" && !inPlace(n, list)) {
				t.Fatalf("%s %q gave %q %q", name, v, base, list)
			}
		}
	})
}

// inPlace: address has the native's own host (as many labels, the same
// domain), no credentials or fragment, and no query but the catalog's.
func inPlace(n Native, address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Fragment != "" || u.RawQuery != "" && u.RawQuery != "per_page=100" {
		return false
	}
	own := strings.Split(strings.Split(n.Base, "://")[1], "/")[0]
	_, domain, _ := strings.Cut(own, "}")
	return strings.HasSuffix(u.Host, domain) && strings.Count(u.Host, ".") == strings.Count(own, ".")
}
