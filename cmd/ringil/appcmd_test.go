// appcmd_test.go: ringil, the app open and signed in
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
)

// The serve started in the background gets the global flags given, before
// its command (orpheus reads them there), from the table: never the
// command app, whatever it follows.
func TestAppGivesTheGlobalFlags(t *testing.T) {
	h := newHarness(t, "")
	cfg := writeConfig(t, h.dir, "models: [openai:m]\nserve: {listen: \""+freeAddr(t)+"\", app: \""+filepath.ToSlash(t.TempDir())+"\"}\n")
	var given []string
	h.c.serveStarter = func(_ context.Context, _, _ string, g []string) error { given = g; return os.ErrPermission }
	h.run("--no-tools", "--no-memory=false", "--max-turns", "3", "-c", cfg, "app")
	want := []string{"--config=" + cfg, "--max-turns=3", "--no-tools=true", "--no-memory=false"}
	if !slices.Equal(given, want) {
		t.Fatalf("%q, want %q", given, want)
	}
}

// Only our serve, which proves it holds the token, is taken for one: the
// token is never sent to another program on the port.
func TestOurServe(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	answer := func(status int, body func(nonce, addr string) string) string {
		var addr string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Error("the token was sent")
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body(r.URL.Query().Get("proof"), addr)))
		}))
		t.Cleanup(srv.Close)
		addr = strings.TrimPrefix(srv.URL, "http://")
		return addr
	}
	withProof := func(p func(nonce, addr string) string) func(string, string) string {
		return func(n, a string) string { return `{"status":"ok","proof":"` + p(n, a) + `"}` }
	}
	// a listener that never answers: a serve still starting
	slow, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(slow)
	for name, c := range map[string]struct {
		addr string
		want int
	}{
		"ours":          {answer(http.StatusOK, withProof(func(n, a string) string { return serve.Proof(token, n, a) })), serveOurs},
		"another token": {answer(http.StatusOK, withProof(func(n, a string) string { return serve.Proof(token+"x", n, a) })), serveOther},
		"relayed":       {answer(http.StatusOK, withProof(func(n, _ string) string { return serve.Proof(token, n, "127.0.0.1:1") })), serveOther},
		"a replay":      {answer(http.StatusOK, withProof(func(_, a string) string { return serve.Proof(token, strings.Repeat("ab", 16), a) })), serveOther},
		"earlier":       {answer(http.StatusOK, func(string, string) string { return `{"status":"ok"}` }), serveOld},
		"closing":       {answer(http.StatusServiceUnavailable, func(string, string) string { return `{"status":"closing"}` }), serveNone},
		"starting":      {slow.Addr().String(), serveStarting},
		"nothing":       {freeAddr(t), serveNone},
	} {
		if got := ourServe(t.Context(), c.addr, token); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// With no serve answering, ringil starts one; with no app, it chats.
func TestAppStartsServeWhenNoneAnswers(t *testing.T) {
	h := newHarness(t, "")
	addr := freeAddr(t)
	writeConfig(t, h.dir, "models: [openai:m]\nserve: {listen: \""+addr+"\", app: \""+filepath.ToSlash(t.TempDir())+"\"}\n")
	var asked string
	h.c.serveStarter = func(_ context.Context, a, _ string, _ []string) error { asked = a; return os.ErrPermission }
	if code := h.run("app"); code == exitOK || asked != addr {
		t.Fatalf("exit %d, serve started on %q, want %q", code, asked, addr)
	}
	h = newHarness(t, "ciao\n/exit\n", fake.Reply("uno"))
	writeConfig(t, h.dir, "models: [openai:m]\nserve: {listen: \""+addr+"\"}\n")
	h.c.serveStarter = func(context.Context, string, string, []string) error {
		t.Fatal("serve started with no app")
		return nil
	}
	if code := h.run("app"); code != exitOK || !strings.Contains(h.out.String(), "uno") { // no app installed: ringil is the terminal's chat, as before
		t.Fatalf("no app: exit %d: %s %s", code, h.out, h.err)
	}
}

// A serve log past its cap is kept as serve.log.1 and a new one begun.
func TestServeLogRotates(t *testing.T) {
	h := newHarness(t, "")
	f, path, err := h.c.serveLog()
	if err != nil {
		t.Fatal(err)
	}
	closeQuietly(f)
	if err := os.Truncate(path, logCap+1); err != nil { // not through f: on Windows an append handle cannot
		t.Fatal(err)
	}
	f, _, err = h.c.serveLog()
	if err != nil {
		t.Fatal(err)
	}
	closeQuietly(f)
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Fatalf("new log: %v %v", info, err)
	}
	if info, err := os.Stat(path + ".1"); err != nil || info.Size() != logCap+1 {
		t.Fatalf("kept log: %v %v", info, err)
	}
}

func TestLastLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "serve.log")
	if err := os.WriteFile(p, []byte("a\nb\nc\nd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lastLines(p, 2); got != "c / d" {
		t.Errorf("%q", got)
	}
}

// freeAddr is a loopback address nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// Another program on serve's port never gets the token, from ringil or
// from ringil serve link: it cannot prove it holds it (audit 30/11).
func TestTokenNotSentToAnotherProgram(t *testing.T) {
	sent := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sent = true
		}
		_, _ = w.Write([]byte(`{"status":"ok","proof":"00"}`))
	}))
	defer other.Close()
	addr := strings.TrimPrefix(other.URL, "http://")
	for _, args := range [][]string{{"app"}, {"serve", "link"}} {
		h := newHarness(t, "")
		writeConfig(t, h.dir, "models: [openai:m]\nserve: {listen: \""+addr+"\", app: \""+filepath.ToSlash(t.TempDir())+"\"}\n")
		h.c.serveStarter = func(context.Context, string, string, []string) error { t.Fatal("serve started"); return nil }
		if code := h.run(args...); code == exitOK || sent {
			t.Fatalf("%v: exit %d, token sent %v: %s", args, code, sent, h.err)
		}
	}
}
