// redact_test.go: what is hidden, what is not, and the way back
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const (
	alnum    = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	capitals = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	lowhex   = "0123456789abcdef"
)

// made is n characters of set, the same at every run. The keys of these
// tests are made here, never written: none is anyone's, and a code host
// that looks for keys finds none.
func made(n int, set string) string {
	r := rand.New(rand.NewPCG(uint64(n), uint64(len(set))))
	b := make([]byte, n)
	for i := range b {
		b[i] = set[r.IntN(len(set))]
	}
	return string(b)
}

// keys are a key of each form, by its kind.
func keys() map[string]string {
	return map[string]string{
		"anthropic":    "sk-" + "ant-api03-" + made(40, alnum) + "-" + made(30, alnum) + "_" + made(21, alnum) + "AA",
		"openrouter":   "sk-" + "or-v1-" + made(64, lowhex),
		"openai":       "sk-" + "proj-" + made(58, alnum) + "T3Blbk" + "FJ" + made(58, alnum),
		"api-key":      "sk-" + made(32, lowhex),
		"stripe":       "sk_" + "live_" + made(24, alnum),
		"aws":          "AK" + "IA" + made(16, capitals),
		"google":       "AI" + "za" + made(35, alnum),
		"github":       "gh" + "p_" + made(36, alnum),
		"gitlab":       "gl" + "pat-" + made(20, alnum),
		"slack":        "xo" + "xb-" + made(12, "0123456789") + "-" + made(24, alnum),
		"telegram":     made(10, "123456789") + ":A" + made(34, alnum),
		"huggingface":  "h" + "f_" + made(34, alnum),
		"groq":         "gs" + "k_" + made(52, alnum),
		"xai":          "xa" + "i-" + made(80, alnum),
		"replicate":    "r" + "8_" + made(37, alnum),
		"nvidia":       "nv" + "api-" + made(64, alnum),
		"perplexity":   "pp" + "lx-" + made(48, alnum),
		"tavily":       "tv" + "ly-" + made(32, alnum),
		"runpod":       "rp" + "a_" + made(44, alnum),
		"sendgrid":     "S" + "G." + made(22, alnum) + "." + made(43, alnum),
		"npm":          "np" + "m_" + made(36, alnum),
		"digitalocean": "do" + "p_v1_" + made(64, lowhex),
		"shopify":      "shp" + "at_" + made(32, lowhex),
		"notion":       "nt" + "n_" + made(46, alnum),
		"figma":        "fi" + "gd_" + made(40, alnum),
		"jwt":          "ey" + "J" + made(30, alnum) + ".ey" + "J" + made(60, alnum) + "." + made(43, alnum),
		"private-key":  "-----BEGIN RSA PRIVATE" + " KEY-----\n" + made(64, alnum) + "\n" + made(64, alnum) + "\n-----END RSA PRIVATE" + " KEY-----",
	}
}

// gone fails when any 12 characters in a row of secret are in out.
func gone(t *testing.T, what, out, secret string) {
	t.Helper()
	for i := 0; i+12 <= len(secret); i++ {
		if strings.Contains(out, secret[i:i+12]) {
			t.Errorf("%s: %q still in %q", what, secret[i:i+12], out)
			return
		}
	}
}

// Every service's key goes, wherever it is, and what is around it stays.
func TestKeysByTheirForm(t *testing.T) {
	f := New()
	for kind, key := range keys() {
		for _, around := range []string{"%", "a file called % here", "KEY=%\nnext", `{"k":"%","n":1}`, "/home/a/%.txt", "(%)", "`%`", "x: %, y"} {
			before, after, _ := strings.Cut(around, "%")
			out, found := f.Text(before + key + after)
			if !found || !strings.HasPrefix(out, before) || !strings.HasSuffix(out, after) {
				t.Errorf("%s in %q: %q", kind, around, out)
			}
			gone(t, kind+" in "+around, out, key)
			if around == "%" && !strings.HasPrefix(out, "[hidden-key:"+kind+":") {
				t.Errorf("%s: %s", kind, out)
			}
		}
	}
}

// Written badly it goes all the same: the file's name that had this made
// (23/12) had spaces for its hyphens.
func TestKeysDisguised(t *testing.T) {
	f := New()
	for _, kind := range []string{"anthropic", "openrouter", "openai", "google", "github", "aws", "groq", "npm"} {
		key := keys()[kind]
		half := len(key) / 2
		b64 := base64.StdEncoding.EncodeToString([]byte("the key of the service is here, take it: " + key))
		for what, s := range map[string]string{
			"broken over lines":  key[:half] + "\n" + key[half:],
			"with an indent":     "  " + key[:half] + "\r\n    " + key[half:],
			"joined strings":     `"` + key[:half] + "\" +\n\t\"" + key[half:] + `"`,
			"a shell's line":     key[:half] + "\\\n" + key[half:],
			"numbered lines":     "     1\t" + key[:half] + "\n     2\t" + key[half:],
			"zero-width":         key[:half] + "\u200b" + key[half:],
			"a soft hyphen":      key[:9] + "\u00ad" + key[9:],
			"base64":             base64.StdEncoding.EncodeToString([]byte("k=" + key)),
			"base64 of a URL":    base64.RawURLEncoding.EncodeToString([]byte(key)),
			"base64 in lines":    b64[:76] + "\n" + b64[76:],
			"hex, spaced":        strings.TrimSpace(strings.ReplaceAll(fmt.Sprintf("% x", key), "  ", " ")),
			"hex":                hex.EncodeToString([]byte(key)),
			"percent":            "q=" + strings.ReplaceAll(url.QueryEscape(key), "-", "%2D") + "%20",
			"an escape in a str": key[:half] + `\n` + key[half:],
		} {
			out, _ := f.Text("see " + s + " ok")
			secret := s
			if what == "base64 in lines" {
				secret = s[60:] // the words before the key may stay
			}
			gone(t, kind+", "+what, out, secret)
			if !strings.HasPrefix(out, "see ") || !strings.HasSuffix(out, " ok") {
				t.Errorf("%s, %s: %q", kind, what, out)
			}
		}
	}
	spaced := strings.NewReplacer("-", " ", "_", " ").Replace(keys()["anthropic"])
	out, _ := f.Text("-rw-r--r-- 1 a a 0 " + spaced + ".txt\nDesktop")
	gone(t, "spaces", out, spaced)
	if !strings.HasSuffix(out, ".txt\nDesktop") {
		t.Errorf("%q", out)
	}
}

// Of a service not known, the name beside it tells.
func TestSecretsByTheirName(t *testing.T) {
	f := New()
	v := made(28, alnum)
	for _, s := range []string{
		"ACME_API_KEY=%", "acme_api_key: %", `"apiKey": "%"`, "client_secret = '%'", "x-api-key: %", "export FOO_TOKEN=%",
		"const secretKey = `%`", "| API key | % |", "la chiave api è %", "my api key is %", "--token %", "auth_token => %", "acme_live_%", "acme-api-%", "ACME_KEY=%", "key: %", "la mia chiave è %", `{"key":"%"}`, "Key %",
	} {
		out, _ := f.Text(strings.Replace(s, "%", v, 1))
		gone(t, s, out, v)
	}
	for _, s := range []string{
		"password: gelato2024!", "DB_PASSWORD=hunter22", `password = "correcthorse"`, "PGPASSWORD='s3cr3t-pw'", "la password è Trieste.1984",
		"the password is Winter#99", "postgres://app:p4ssw0rd@db.local/x", "Contraseña: Madrid_77", "pwd=abc12345",
	} {
		if out, found := f.Text(s); !found || !strings.Contains(out, "[hidden-key:password:") {
			t.Errorf("%s: %s", s, out)
		}
	}
}

// What is no secret stays, or files and answers are spoilt.
func TestNoSecret(t *testing.T) {
	for _, s := range []string{
		"max_tokens: 4096", "const token = getToken()", "password: string", "password = os.Getenv(\"DB_PASSWORD\")", "api_key: ${API_KEY}",
		"api_key = \"YOUR_API_KEY\"", "OPENAI_API_KEY=sk-your-key-here", "the password is required", "Password must be at least 8 characters",
		"commit " + made(40, lowhex), "id: 550e8400-e29b-41d4-a716-446655440000", "c-3c8a65e19285418db891", "toolu_01" + made(22, alnum),
		"\"integrity\": \"sha512-" + made(86, alnum) + "==\"", "assets/index-BxY3k9Qz.js", "sk-ant-", "keyboard: compact-wide-2024",
		"token_type: bearer", "Authorization: Bearer $TOKEN", "https://example.com/a?page_token=2&x=1", "git@github.com:agilira/argus.git",
		"primary key: customer_2024_id", "cache_key: user-2024-profile-version-3", `{"key":"uploads/2024/12/logo-final-v3.png"}`, "la chiave del successo nel 2024", "sort_key: created_at_2024_descending", "secretName: my-app-secret-v2", "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
		"task-list-item-checkbox-2024-disabled", "risk-assessment-2024-final-version-3", "tokenizer: cl100k_base", "public_key: " + made(44, alnum),
		"passenger: Rossi2024", "la password è sbagliata", "forgot password? reset2024", "key-value stores of 2024", "password=\"\"", "keyPath: /etc/ssl/key2.pem",
		"[hidden-key:anthropic:k7f2qm]", "api_key=[hidden-key:secret:abcdef]", "if (password === confirmPassword2) {", "token: Token2", "secret: process.env.SECRET_2",
	} {
		if out, found := New().Text(s); found || out != s {
			t.Errorf("%q became %q", s, out)
		}
	}
}

// A file read with marks is written back whole; a mark whose value is not
// in the file is not put back.
func TestRestore(t *testing.T) {
	f := New()
	file := "url=https://a.b\nkey=" + keys()["github"] + "\npassword: gelato2024!\nkey2=" + keys()["github"] + "\n"
	seen, _ := f.Text(file)
	if back, ok := f.Restore(seen, file); !ok || back != file {
		t.Errorf("%v %q", ok, back)
	}
	if again, _ := f.Text(seen); again != seen {
		t.Errorf("marks changed: %q", again)
	}
	for _, from := range [][]string{nil, {"key=" + keys()["groq"]}} {
		if _, ok := f.Restore(seen, from...); ok {
			t.Errorf("restored from %q", from)
		}
	}
	if _, ok := New().Restore(seen, file); ok {
		t.Error("another Filter's marks restored")
	}
	if s, ok := f.Restore("no marks [hidden-key:x]", "y"); !ok || s != "no marks [hidden-key:x]" {
		t.Errorf("%q %v", s, ok)
	}
}

// A PEM private key read one line at a time (or via grep) still has each
// body line hidden by Of(file).
func TestOfHidesSinglePEMLine(t *testing.T) {
	line1 := made(64, alnum)
	line2 := made(64, alnum)
	line3 := made(64, alnum)
	pem := "-----BEGIN PRIVATE KEY-----\n" + line1 + "\n" + line2 + "\n" + line3 + "\n-----END PRIVATE KEY-----\n"
	f := New()
	hider := f.Of(pem)
	out := hider("  2: " + line2)
	if strings.Contains(out, line2) || !HasMark(out) {
		t.Fatalf("single PEM body line leaked: %q", out)
	}
}

// A text checked before learning a secret is not permanently poisoned in
// Filter.clean once the secret is learned, including under concurrent access.
func TestCleanCacheGeneration(t *testing.T) {
	secret := "tok_" + made(20, alnum)
	f := New()
	if _, found := f.Text(secret); found {
		t.Fatal("found before it was learned")
	}
	if _, found := f.Text("api_key = " + secret); !found {
		t.Fatal("secret was not learned")
	}
	if out, found := f.Text(secret); !found || strings.Contains(out, secret) {
		t.Fatalf("clean cache stayed poisoned after learn: %v %q", found, out)
	}

	again := func(wg *sync.WaitGroup, text string) {
		defer wg.Done()
		for range 50 {
			f.Text(text)
		}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go again(&wg, secret)
		go again(&wg, "api_key = "+secret)
	}
	wg.Wait()
	if out, found := f.Text(secret); !found || strings.Contains(out, secret) {
		t.Fatalf("secret leaked after concurrent learn: %v %q", found, out)
	}
}

// Filter.json never falls back to unredacted JSON when f.Text on raw JSON
// breaks syntax around an escaped quote or backslash.
func TestJSONRedactionNeverLeaksOnBrokenQuote(t *testing.T) {
	f := New()
	raw := json.RawMessage(`{"password":"LongSecret99!\"tail"}`)
	got := f.json(raw)
	if !json.Valid(got) {
		t.Fatalf("redacted JSON is invalid: %s", got)
	}
	if strings.Contains(string(got), "LongSecret99!") {
		t.Fatalf("secret leaked in redacted JSON: %s", got)
	}
	// Directly verify redactJSONStrings replaces the whole JSON string token.
	whole := f.redactJSONStrings(string(raw))
	if !json.Valid(whole) || strings.Contains(string(whole), "LongSecret99!") || strings.Contains(string(whole), "tail") {
		t.Fatalf("redactJSONStrings did not replace full JSON string validly: %s", whole)
	}
}

// A percent-encoded PEM private key is detected just like base64 and hex.
func TestPercentEncodedPrivateKey(t *testing.T) {
	pem := "-----BEGIN PRIVATE KEY-----\n" + made(64, alnum) + "\n" + made(64, alnum) + "\n-----END PRIVATE KEY-----"
	enc := url.PathEscape(pem)
	found := Find(enc)
	if len(found) == 0 {
		t.Fatalf("percent-encoded private key was not detected: %q", enc)
	}
}

// A file with a private key, shown a line at a time by Of, is written back
// whole.
func TestPrivateKeyShownByLinesGoesBack(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		file := strings.ReplaceAll("A=1\n-----BEGIN PRIVATE KEY-----\n"+made(64, alnum)+"\n"+made(64, alnum)+"\n"+made(30, alnum)+"==\n-----END PRIVATE KEY-----\nB=2\n", "\n", nl)
		f := New()
		seen, _ := f.Text(f.Of(file)(file))
		if !HasMark(seen) {
			t.Fatalf("nothing hidden: %q", seen)
		}
		if out, ok := f.Restore(seen, file); !ok || out != file {
			t.Errorf("%v %q\nfrom %q", ok, out, seen)
		}
	}
}
