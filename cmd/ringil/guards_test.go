// guards_test.go: tests that no call to a provider goes unguarded
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"
	"github.com/agilira/orpheus/pkg/orpheus"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
	"github.com/agilira/ringil-agent-sdk/provider/openai"
	"github.com/agilira/ringil-agent-sdk/tools/websearch"
)

// clientSites are the places of ringil that make a provider's client, with
// each client they make, and how it is guarded or why it is not. A client
// made anywhere else, or one more made here, fails the test.
var clientSites = map[string]struct{ makes, how string }{
	"cli.newModel":               {"bareModel", "guarded"},
	"cli.embedder":               {"NewEmbedder", "guarded"},
	"cli.endpointEmbedder":       {"bareEmbedder", "guarded"},
	"audioModel.transcriber":     {"bareTranscriber", "guarded"},
	"audioModel.synthesizer":     {"bareSynthesizer", "guarded"},
	"cli.imageCandidates":        {"bareImageMaker", "guarded"},
	"cli.bareImageMaker":         {"NewImageMaker NewImageMaker", "by imageCandidates"},
	"cli.searchTool":             {"searchService", "guarded, by guardedSearch"},
	"cli.bareModel":              {"New NewVertex newAnthropic newChatGPT newProvider", "by newModel"},
	"cli.newChatGPT":             {"New", "by newModel, through bareModel"},
	"cli.bareEmbedder":           {"NewEmbedder newEmbedder", "by endpointEmbedder"},
	"audioModel.bareTranscriber": {"NewTranscriber NewTranscriber", "by transcriber"},
	"audioModel.bareSynthesizer": {"NewSynthesizer NewSynthesizer", "by synthesizer"},
	"searchNatives":              {"NewBrave NewExa NewPerplexity NewSerpAPI NewTavily", "by searchTool, through searchService"},
	"newCLI":                     {"New New NewEmbedder", "the constructors bareModel and bareEmbedder call"},
	"cli.forRun":                 {"newAnthropic newEmbedder newProvider", "the constructors, handed on"},
	"cli.verifySearch":           {"searchService", "not: a key tried once, by hand"},
	"setup.newProvider":          {"New New newAnthropic newProvider", "not: the setup's try of a model, once, by hand"},
	"setup.tryModel":             {"newProvider", "not: the setup's try of a model, once, by hand"},
}

// notClients are the packages of provider/ that call no provider.
var notClients = []string{"budget", "circuit", "fake", "fallback", "guard", "ratelimit", "retry"}

// clientMakers are ringil's own functions that give an unguarded client.
var clientMakers = []string{"newProvider", "newAnthropic", "newEmbedder", "newChatGPT", "searchService",
	"bareModel", "bareEmbedder", "bareTranscriber", "bareSynthesizer", "bareImageMaker"}

func TestEveryProviderClientIsGuarded(t *testing.T) {
	made := map[string]string{}
	for _, src := range sources(t) {
		clients := clientPackages(src)
		for _, d := range src.Decls {
			for name, body := range declared(d) {
				if list := clientsMade(body, clients); len(list) > 0 {
					slices.Sort(list)
					made[name] = strings.Join(list, " ")
					checkSite(t, name, made[name], body)
				}
			}
		}
	}
	for name := range clientSites {
		if made[name] == "" {
			t.Errorf("%s makes no client any more: take it off the list", name)
		}
	}
}

// checkSite: a place makes the clients known, and guards them if it says so.
func checkSite(t *testing.T, name, makes string, body ast.Node) {
	t.Helper()
	known := clientSites[name]
	if known.makes != makes {
		t.Errorf("%s makes %q, known %q: guard it (guards.go), then put it in clientSites", name, makes, known.makes)
	}
	if strings.HasPrefix(known.how, "guarded") && !takesGuard(body) {
		t.Errorf("%s puts no guard on its client any more", name)
	}
}

// sources are ringil's files, its packages' too, tests left out.
func sources(t *testing.T) []*ast.File {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	inner, err := filepath.Glob("internal/*/*.go")
	if err != nil || len(inner) == 0 {
		t.Fatal("ringil's packages are not looked at:", err)
	}
	names = append(names, inner...)
	var out []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, src)
	}
	return out
}

// clientPackages are the names src gives the packages that call providers.
func clientPackages(src *ast.File) map[string]bool {
	out := map[string]bool{}
	for _, imp := range src.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		dir, name := path.Split(p)
		if !strings.HasSuffix(dir, "/ringil-agent-sdk/provider/") && !strings.HasSuffix(p, "/tools/websearch") || slices.Contains(notClients, name) {
			continue
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		out[name] = true
	}
	return out
}

// declared are d's functions, a method as "type.name", and variables.
func declared(d ast.Decl) map[string]ast.Node {
	out := map[string]ast.Node{}
	switch d := d.(type) {
	case *ast.FuncDecl:
		name := d.Name.Name
		if d.Recv != nil {
			name = strings.TrimPrefix(types.ExprString(d.Recv.List[0].Type), "*") + "." + name
		}
		out[name] = d
	case *ast.GenDecl:
		for _, s := range d.Specs {
			if v, ok := s.(*ast.ValueSpec); ok {
				out[v.Names[0].Name] = v
			}
		}
	}
	return out
}

// clientsMade are the clients made in body, each time.
func clientsMade(body ast.Node, clients map[string]bool) (made []string) {
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && makesClient(sel, clients) {
			made = append(made, sel.Sel.Name)
		}
		return true
	})
	return made
}

// takesGuard: body puts a guard on something: c.guarded(…).Kind(…),
// a.guard.Kind(…), or guardedSearch.
func takesGuard(body ast.Node) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			found = found || n.Name == "guardedSearch"
		case *ast.SelectorExpr:
			found = found || n.Sel.Name == "guarded" || n.Sel.Name == "guard"
		}
		return true
	})
	return found
}

func makesClient(sel *ast.SelectorExpr, clients map[string]bool) bool {
	if slices.Contains(clientMakers, sel.Sel.Name) {
		return true
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || !clients[pkg.Name] || !strings.HasPrefix(sel.Sel.Name, "New") {
		return false
	}
	return pkg.Name != "websearch" || sel.Sel.Name != "New" // the chain of services already made
}

// counted is a server answering h, and how often it was asked.
func counted(t *testing.T, h http.HandlerFunc) (string, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &n
}

func down503(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }

// speaksAll answers a text, a speech or a transcription, as asked.
func speaksAll(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/audio/speech"):
		w.Header().Set("Content-Type", "audio/ogg")
		_, _ = io.WriteString(w, "OggS")
	case strings.HasSuffix(r.URL.Path, "/audio/transcriptions"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"text":"ciao"}`)
	default:
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: {"choices":[{"index":0,"delta":{"content":"ciao"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}
}

func answerOnce(c *cli, ctx *orpheus.Context) error {
	p, err := c.provider(ctx)
	if err != nil {
		return err
	}
	_, err = p.Generate(ctx.Context(), &agent.Request{Messages: []agent.Message{agent.UserText("x")}}, func(string) error { return nil })
	return err
}

func speakOnce(c *cli, ctx *orpheus.Context) error {
	sy, err := c.voice(ctx).Synthesizer(ctx.Context())
	if err != nil {
		return err
	}
	_, _, err = sy.Synthesize(ctx.Context(), "ciao")
	return err
}

func hearOnce(c *cli, ctx *orpheus.Context) error {
	tr, err := c.voice(ctx).Transcriber(ctx.Context())
	if err != nil {
		return err
	}
	_, err = tr.Transcribe(ctx.Context(), []byte("OggS"), "audio/ogg")
	return err
}

// 22/12: a provider that is down was asked again by every chat. After a
// few refusals no run asks it, and the one standing in answers at once:
// answers, speech and hearing alike.
func TestAProviderDownIsLeftAloneByEveryRun(t *testing.T) {
	dead, asked := counted(t, down503)
	good, _ := counted(t, speaksAll)
	h := newHarness(t, "")
	h.c.newProvider = openai.New
	env(h, map[string]string{"A_KEY": "k", "B_KEY": "k"})
	entry := func(name, url string) string {
		return "  - {name: " + name + ", base: \"" + url + "/v1\", key: " + strings.ToUpper(name) + "_KEY, models: [{id: m, caps: [text]}, {id: say, caps: [speech]}, {id: hear, caps: [transcribe]}]}\n"
	}
	writeConfig(t, h.dir, "providers:\n"+entry("a", dead)+entry("b", good))
	loaded(t, h.c, []string{"--allow-http"}, func(ctx *orpheus.Context) error {
		for name, call := range map[string]func(*cli, *orpheus.Context) error{"answer": answerOnce, "speech": speakOnce, "hearing": hearOnce} {
			asked.Store(0)
			for range 12 {
				if err := call(h.c.forRun(), ctx); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			if n := asked.Load(); n != circuit.DefaultFailures {
				t.Errorf("%s: the provider that is down was asked %d times, want %d", name, n, circuit.DefaultFailures)
			}
		}
		return nil
	})
}

// Audit 22/12: with one model alone, after a moment's trouble, one chat
// was answered and the others refused while it was.
func TestOneModelAloneAnswersEveryChatOnceBack(t *testing.T) {
	var up atomic.Bool
	url, _ := counted(t, func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			down503(w, r)
			return
		}
		time.Sleep(200 * time.Millisecond)
		speaksAll(w, r)
	})
	h := newHarness(t, "")
	h.c.newProvider = openai.New
	env(h, map[string]string{"A_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - {name: a, base: \""+url+"/v1\", key: A_KEY, models: [{id: m, caps: [text]}, {id: say, caps: [speech]}, {id: hear, caps: [transcribe]}]}\n")
	loaded(t, h.c, []string{"--allow-http"}, func(ctx *orpheus.Context) error {
		for name, call := range map[string]func(*cli, *orpheus.Context) error{"answer": answerOnce, "speech": speakOnce, "hearing": hearOnce} {
			up.Store(false)
			for range circuit.DefaultFailures {
				if err := call(h.c.forRun(), ctx); !errors.HasCode(err, agent.ErrProviderUnavailable) {
					t.Errorf("%s: the provider's own error is not said: %v", name, err)
				}
			}
			up.Store(true)
			var wg sync.WaitGroup
			for range 6 {
				c := h.c.forRun()
				wg.Go(func() {
					if err := call(c, ctx); err != nil {
						t.Errorf("%s: refused though the provider is back: %v", name, err)
					}
				})
			}
			wg.Wait()
		}
		return nil
	})
}

// Single-provider mitigation: while an open circuit is still down,
// concurrent Anyway calls coalesce onto one probe and subsequent calls
// fail fast with ErrOpen during the forced cooldown.
func TestSingleProviderDownCoalescesAndThrottles(t *testing.T) {
	dead, asked := counted(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	h := newHarness(t, "")
	h.c.newProvider = openai.New
	env(h, map[string]string{"A_KEY": "k"})
	writeConfig(t, h.dir, "providers:\n  - {name: a, base: \""+dead+"/v1\", key: A_KEY, models: [{id: m, caps: [text]}]}\n")
	loaded(t, h.c, []string{"--allow-http"}, func(ctx *orpheus.Context) error {
		for range circuit.DefaultFailures {
			if err := answerOnce(h.c.forRun(), ctx); !errors.HasCode(err, agent.ErrProviderUnavailable) {
				t.Fatalf("opening circuit: %v", err)
			}
		}
		asked.Store(0)
		var openCount atomic.Int32
		var wg sync.WaitGroup
		for range 10 {
			c := h.c.forRun()
			wg.Go(func() {
				if err := answerOnce(c, ctx); errors.HasCode(err, circuit.ErrOpen) {
					openCount.Add(1)
				}
			})
		}
		wg.Wait()
		if n := asked.Load(); n != 1 {
			t.Fatalf("asked %d times during outage burst, want 1", n)
		}
		if openCount.Load() != 9 {
			t.Fatalf("throttled %d calls, want 9", openCount.Load())
		}
		return nil
	})
}

func TestAnAccountIsOneHoweverItsAddressIsWritten(t *testing.T) {
	c := &cli{guards: newGuards()}
	if c.guarded(providers.Endpoint{Base: "https://x/v1", KeyName: "K"}, "m") != c.guarded(providers.Endpoint{Base: "https://x/v1/", KeyName: "K"}, "m") {
		t.Error("a trailing slash makes another account")
	}
	if c.guarded(providers.Endpoint{Base: "https://x/v1", KeyName: "K"}, "m") == c.guarded(providers.Endpoint{Base: "https://x/v1", KeyName: "J"}, "m") {
		t.Error("two keys are one account")
	}
}

type deadSearch struct {
	websearch.Service
	asked int
}

func (d *deadSearch) Search(context.Context, string, int) ([]websearch.Result, error) {
	d.asked++
	return nil, unavailable
}

func TestSearchIsGuarded(t *testing.T) {
	d := &deadSearch{}
	guards := newGuards()
	var err error
	for range circuit.DefaultFailures + 3 {
		_, err = guardedSearch{d, guards.For("search brave", "")}.Search(context.Background(), "x", 1)
	}
	if d.asked != circuit.DefaultFailures || !errors.HasCode(err, circuit.ErrOpen) {
		t.Fatalf("asked %d times, %v", d.asked, err)
	}
}
