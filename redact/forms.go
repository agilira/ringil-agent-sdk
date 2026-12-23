// forms.go: secrets known by how they are written
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"regexp"
	"strings"
)

// form is a service's keys: how they begin, exactly (looked for first: a
// pattern costs far more), and re, from there. alone says that what begins
// so may be the middle of a word (task-, disk-): a key then stands by
// itself. drawn asks a value a machine drew, against names of things.
type form struct {
	kind         string
	begins       []string
	re           *regexp.Regexp
	alone, drawn bool
	head         bool   // re is its head alone: whole finds the end
	needs        string // is in every one: looked for before re
}

func fm(kind, begins, re string) form {
	return form{kind: kind, begins: strings.Fields(begins), re: regexp.MustCompile(`^(?:` + re + `)`)}
}

func (f form) byItself() form { f.alone = true; return f }
func (f form) random() form   { f.drawn = true; return f }

func (f form) with(s string) form { f.needs = s; return f }

func (f form) headOnly() form { f.head = true; return f }

// sp is a separator inside a key, as written or gone bad: a file's name, a
// chat or a word processor turns hyphens to spaces and dashes.
const sp = `[ \t_.\x{2010}-\x{2015}\x{2212}-]`

// forms are tried in order; a more special one comes before (sk-ant
// before sk-). A key cut short is one still, down to about 16 characters.
var forms = []form{
	fm("private-key", "AGE-SECRET-KEY-1", `AGE-SECRET-KEY-1[0-9A-Z]{20,58}`),
	fm("anthropic", "sk SK Sk", `(?i:sk`+sp+`{1,3}ant`+sp+`{1,3}[a-z]{2,8}[0-9]{2}`+sp+`{1,3})`).byItself().headOnly(),
	fm("openrouter", "sk SK Sk", `(?i:sk`+sp+`{1,3}or`+sp+`{1,3}v[0-9]`+sp+`{1,3}[0-9a-f]{16,64})`).byItself(),
	fm("openai", "sk", `sk[ _-](?:proj|svcacct|admin|None)[ _-][A-Za-z0-9_-]{16,250}`).byItself().random(),
	fm("api-key", "sk-", `sk-[A-Za-z0-9]{40,250}`).random(),
	fm("api-key", "sk-", `sk-[A-Za-z0-9][A-Za-z0-9_-]{15,250}`).byItself().random(),
	fm("stripe", "sk_live_ sk_test_ rk_live_ rk_test_ whsec_", `(?:[sr]k_(?:live|test)|whsec)_[A-Za-z0-9]{12,250}`).random(),
	fm("aws", "AKIA ASIA ABIA ACCA", `A[KSBC][IC]A[A-Z0-9]{12,16}`).random(),
	fm("google", "AIza", `AIza[0-9A-Za-z_-]{20,35}`).random(),
	fm("google", "ya29.", `ya29\.[0-9A-Za-z_-]{16,}`),
	fm("google", "GOCSPX-", `GOCSPX-[0-9A-Za-z_-]{12,60}`),
	fm("github", "ghp_ gho_ ghu_ ghs_ ghr_", `gh[pousr]_[A-Za-z0-9]{16,255}`),
	fm("github", "github_pat_", `github_pat_[A-Za-z0-9_]{16,255}`),
	fm("gitlab", "gl", `gl(?:pat|oas|dt|rt|ptt|ft|soat|agent|cbt|imt)-[A-Za-z0-9_-]{16,250}`).random(),
	fm("slack", "xox", `xox[abeoprs]-[A-Za-z0-9-]{10,250}`),
	fm("slack", "xapp-", `xapp-[0-9]-[A-Za-z0-9-]{10,250}`),
	fm("slack", "hooks.slack.com/", `hooks\.slack\.com/(?:services|workflows|triggers)/([A-Za-z0-9/_-]{16,250})`),
	fm("discord", "discord", `discord(?:app)?\.com/api/webhooks/([0-9]{15,20}/[A-Za-z0-9_-]{16,100})`),
	fm("huggingface", "hf_ api_org_", `(?:hf|api_org)_[A-Za-z0-9]{16,60}`).byItself(),
	fm("groq", "gsk_", `gsk_[A-Za-z0-9]{16,60}`),
	fm("xai", "xai-", `xai-[A-Za-z0-9]{16,100}`).random(),
	fm("replicate", "r8_", `r8_[A-Za-z0-9]{16,50}`).byItself().random(),
	fm("nvidia", "nvapi-", `nvapi-[A-Za-z0-9_-]{16,100}`).random(),
	fm("perplexity", "pplx-", `pplx-[A-Za-z0-9]{16,60}`).random(),
	fm("tavily", "tvly-", `tvly-[A-Za-z0-9_-]{16,60}`),
	fm("runpod", "rpa_ rps_", `rp[as]_[A-Za-z0-9]{16,60}`).byItself().random(),
	fm("sendgrid", "SG.", `SG\.[A-Za-z0-9_-]{16,32}\.[A-Za-z0-9_-]{16,64}`),
	fm("mailgun", "key-", `key-[0-9a-f]{32}\b`).byItself(),
	fm("twilio", "SK", `SK[0-9a-f]{32}\b`).byItself(),
	fm("npm", "npm_", `npm_[A-Za-z0-9]{16,36}\b`).random(),
	fm("pypi", "pypi-", `pypi-[A-Za-z0-9_-]{40,}`),
	fm("digitalocean", "dop_v1_ doo_v1_ dor_v1_", `do[opr]_v1_[a-f0-9]{16,64}`),
	fm("shopify", "shpat_ shpca_ shppa_ shpss_", `shp(?:at|ca|pa|ss)_[a-fA-F0-9]{16,32}`),
	fm("notion", "ntn_", `ntn_[A-Za-z0-9]{16,60}`).random(),
	fm("linear", "lin_api_ lin_oauth_", `lin_(?:api|oauth)_[A-Za-z0-9]{16,64}`),
	fm("airtable", "pat", `pat[A-Za-z0-9]{14}\.[a-f0-9]{16,64}`).byItself(),
	fm("figma", "figd_", `figd_[A-Za-z0-9_-]{16,60}`),
	fm("meta", "EAA", `EAA[A-Za-z0-9]{60,300}`).byItself().random(),
	fm("square", "sq0", `sq0(?:atp|csp|idp)-[A-Za-z0-9_-]{16,60}`),
	fm("vault", "hvs. hvb. hvr.", `hv[sbr]\.[A-Za-z0-9_-]{16,300}`),
	fm("doppler", "dp.", `dp\.(?:pt|st|ct|sa|scim|audit)\.[A-Za-z0-9_.-]{20,100}`).byItself(),
	fm("jwt", "eyJ", `eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]*)?`).with(".eyJ"),
	fm("azure", "AccountKey=", `AccountKey=([A-Za-z0-9+/]{16,120}={0,2})`),
	fm("brevo", "xkeysib- xsmtpsib-", `x(?:key|smtp)sib-[a-f0-9]{32,64}(?:-[A-Za-z0-9]{8,32})?`),
	fm("klaviyo", "pk_", `pk_[0-9a-f]{34}\b`).byItself(),
	fm("woocommerce", "ck_ cs_", `c[ks]_[0-9a-f]{40}\b`).byItself(),
	fm("pinterest", "pina_", `pina_[A-Za-z0-9]{24,250}`).byItself(),
	fm("linkedin", "WPL_AP", `WPL_AP[0-9]\.[A-Za-z0-9._=-]{12,100}`),
	fm("dropbox", "sl.", `sl\.[A-Za-z0-9_-]{60,}`).byItself().random(),
	fm("google", "1//0", `1//0[A-Za-z0-9_-]{30,200}`).byItself().random(),
	fm("zapier", "hooks.zapier.com/", `hooks\.zapier\.com/hooks/(?:catch|standard)/([0-9]{4,12}/[A-Za-z0-9]{4,40})`),
	fm("make", "hook.", `hook\.(?:[a-z0-9]{2,6}\.)?make\.com/([A-Za-z0-9]{20,60})`),
	fm("aws", "X-Amz-Signature=", `X-Amz-Signature=([0-9a-f]{64})`),
	// of a service not known here: a word for it, then what no one writes
	// by hand
	fm("api-key", "api_ api- sk_ token_ token- secret_ secret- pat_ apikey_ apikey-", `[a-z]+[_-](?:v[0-9][_-])?([A-Za-z0-9]{24,250})\b`).random(),
	fm("api-key", "_live_", `_live_([A-Za-z0-9]{24,250})\b`).random(),
}

// maxKey bounds how much of a text a form is asked about.
const maxKey = 16 << 10

// byForm finds the keys of forms in s.
func byForm(s string) []Found {
	var out []Found
	for _, f := range forms {
		for _, b := range f.begins {
			out = append(out, f.from(s, b)...)
		}
	}
	return out
}

// from finds the keys of f that begin with b.
func (f form) from(s, b string) []Found {
	var out []Found
	for at := 0; ; {
		i := strings.Index(s[at:], b)
		if i < 0 {
			return out
		}
		at += i
		x, ok := f.at(s, at, len(b))
		if ok {
			out = append(out, x)
		}
		at = max(at+len(b), x.End)
	}
}

func (f form) at(s string, at, begin int) (Found, bool) {
	if f.alone && at > 0 && inWord(s[at-1]) || isPublic(s, at) {
		return Found{}, false
	}
	x := f.span(s, at)
	if x.End <= x.Start || example(s[x.Start:x.End]) {
		return Found{}, false
	}
	return x, !f.drawn || drawn(s[min(max(x.Start, at+begin), x.End):x.End])
}

// span is what f matches at, its group when it has one; empty for nothing.
func (f form) span(s string, at int) Found {
	text := s[at:min(len(s), at+maxKey)]
	if !strings.Contains(text, f.needs) {
		return Found{}
	}
	m := f.re.FindStringSubmatchIndex(text)
	if m == nil {
		return Found{}
	}
	m = m[len(m)-2:]
	x := Found{Start: at + m[0], End: at + m[1], Kind: f.kind}
	if f.head {
		x.End = whole(s, x.End)
	}
	return x
}

// isPublic: the key at is one a page shows: pk_live_…
func isPublic(s string, at int) bool { return strings.HasSuffix(s[:at], "pk") && s[at] == '_' }

func inWord(c byte) bool {
	return c == '_' || c == '-' || c == '.' || c == '?' || digit(c) || lower(c) || upper(c)
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
func lower(c byte) bool { return c >= 'a' && c <= 'z' }
func upper(c byte) bool { return c >= 'A' && c <= 'Z' }

var anthropicRest = regexp.MustCompile(`^(?:[A-Za-z0-9]|` + sp + `){8,130}`)

// whole is where an Anthropic key ends whose head ends at from, without
// what follows one written with spaces; 0 when there is no rest.
func whole(s string, from int) int {
	rest := anthropicRest.FindString(s[from:min(len(s), from+400)])
	if !strings.ContainsAny(rest, "0123456789") {
		return 0
	}
	// 93 characters and AA; a few more when a separator became two
	for i := 93; i < min(len(rest)-1, 104); i++ {
		if rest[i:i+2] == "AA" {
			return from + i + 2
		}
	}
	return from + len(strings.TrimRight(rest, " \t."))
}
