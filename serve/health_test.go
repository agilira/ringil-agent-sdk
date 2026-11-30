// health_test.go: /health, the one path without the token
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"io"
	"net/http"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

func get(t *testing.T, url string, headers ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(resp.Body)
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

// 22/11: a supervisor learns whether the server answers, without the
// token, and nothing more; once closing, 503.
func TestHealth(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "p", agent.Config{Provider: fake.New(fake.Reply("x"))})}})
	if code, body := get(t, a.url+"/health"); code != http.StatusOK || strings.TrimSpace(body) != `{"status":"ok"}` {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := get(t, a.url+"/v1/profiles"); code != http.StatusUnauthorized {
		t.Fatalf("the API without the token: %d", code)
	}
	a.srv.Close()
	if code, body := get(t, a.url+"/health"); code != http.StatusServiceUnavailable || !strings.Contains(body, "closing") {
		t.Fatalf("closing: %d %s", code, body)
	}
}

// /health keeps the guard's other rules: the loopback name, no page.
func TestSecurityHealthStillGuarded(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "p", agent.Config{Provider: fake.New(fake.Reply("x"))})}})
	if code, _ := get(t, a.url+"/health", "Origin", "https://evil.example"); code != http.StatusForbidden {
		t.Fatalf("from a page: %d", code)
	}
	req, _ := http.NewRequest("GET", a.url+"/health", nil)
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	closeQuietly(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("rebound name: %d", resp.StatusCode)
	}
	checkHealthMethods(t, a.url)
	// Nothing else is open: /health/ or /healthz go through the guard.
	for _, path := range []string{"/health/", "/healthz", "/health/../v1/profiles", "//health", "/%68ealth/x"} {
		if code, _ := get(t, a.url+path); code != http.StatusUnauthorized && code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// checkHealthMethods: GET and HEAD only; a bad origin still fails with 403 first.
func checkHealthMethods(t *testing.T, url string) {
	t.Helper()
	for method, want := range map[string]int{"POST": http.StatusMethodNotAllowed, "HEAD": http.StatusOK} {
		req, _ := http.NewRequest(method, url+"/health", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		closeQuietly(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s: %d", method, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest("POST", url+"/health", nil)
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	closeQuietly(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST from a page: %d", resp.StatusCode)
	}
}

// 30/11: /health?proof=<nonce> answers HMAC(token, nonce): who holds the
// token tells serve from another program on its port before sending it;
// a bad nonce is refused, and the token never shows.
func TestHealthProof(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "p", agent.Config{Provider: fake.New(fake.Reply("x"))})}})
	nonce := strings.Repeat("ab", 16)
	addr := strings.TrimPrefix(a.url, "http://")
	code, body := get(t, a.url+"/health?proof="+nonce)
	if code != http.StatusOK || !strings.Contains(body, `"proof":"`+Proof(a.srv.cfg.Token, nonce, addr)+`"`) || strings.Contains(body, a.srv.cfg.Token) {
		t.Fatalf("%d %s", code, body)
	}
	checkProofByListener(t, a.url, Proof(a.srv.cfg.Token, nonce, addr), nonce)
	tok := a.srv.cfg.Token
	if Proof(tok, nonce, addr) == Proof(tok+"x", nonce, addr) || Proof(tok, nonce, addr) == Proof(tok, strings.Repeat("cd", 16), addr) || Proof(tok, nonce, addr) == Proof(tok, nonce, "127.0.0.1:1") {
		t.Fatal("the proof does not depend on the token, the nonce and the address")
	}
	for _, bad := range []string{"ab", strings.Repeat("zz", 16), strings.Repeat("a", 33), strings.Repeat("ab", 33)} {
		if code, _ := get(t, a.url+"/health?proof="+bad); code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, code)
		}
	}
}

// checkProofByListener: the address proved is the listener's, not the
// Host the client writes.
func checkProofByListener(t *testing.T, url, want, nonce string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url+"/health?proof="+nonce, nil)
	req.Host = "localhost:1"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	closeQuietly(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), want) {
		t.Fatalf("by Host: %d %s", resp.StatusCode, data)
	}
}
