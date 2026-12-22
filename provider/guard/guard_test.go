// guard_test.go: tests for the breaker and pace around every kind of call
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package guard

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/circuit"
	"github.com/agilira/ringil-agent-sdk/provider/ratelimit"
)

var bg = context.Background()

// upstream is a provider of everything: err is what it answers, calls how
// often it was asked.
type upstream struct {
	err   error
	calls int
	body  io.Reader
	warm  int
}

func (u *upstream) ask() error { u.calls++; return u.err }

func (u *upstream) Info() agent.ModelInfo { return agent.ModelInfo{Name: "m"} }
func (u *upstream) Model() string         { return "m" }
func (u *upstream) Warm(context.Context)  { u.warm++ }
func (u *upstream) Generate(context.Context, *agent.Request, agent.TextSink) (*agent.Response, error) {
	return &agent.Response{}, u.ask()
}
func (u *upstream) Transcribe(context.Context, []byte, string) (string, error) { return "t", u.ask() }
func (u *upstream) Synthesize(context.Context, string) ([]byte, string, error) {
	return []byte("s"), "audio/mpeg", u.ask()
}
func (u *upstream) SynthesizeStream(context.Context, string) (io.ReadCloser, string, error) {
	if err := u.ask(); err != nil {
		return nil, "", err
	}
	return io.NopCloser(u.body), "audio/mpeg", nil
}
func (u *upstream) MakeImages(context.Context, agent.ImageRequest) (*agent.ImageResult, error) {
	return &agent.ImageResult{Text: "paid"}, u.ask()
}

type embedding struct{ *upstream }

func (e embedding) Embed(context.Context, []string) ([][]float32, error) {
	return [][]float32{{1}}, e.ask()
}

type asymmetric struct{ embedding }

func (e asymmetric) EmbedQuery(context.Context, []string) ([][]float32, error) {
	return [][]float32{{2}}, e.ask()
}

func down() error { return errors.New(agent.ErrProviderUnavailable, "503").AsRetryable() }

func guards(t *testing.T, cfg Config) *Guards {
	t.Helper()
	g, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// kinds are the calls a guard covers.
var kinds = map[string]func(*Guard, *upstream) error{
	"answer": func(g *Guard, u *upstream) error {
		_, err := g.Provider(u).Generate(bg, &agent.Request{}, nil)
		return err
	},
	"hear": func(g *Guard, u *upstream) error {
		_, err := g.Transcriber(u).Transcribe(bg, nil, "")
		return err
	},
	"speak": func(g *Guard, u *upstream) error {
		_, _, err := g.Synthesizer(u).Synthesize(bg, "x")
		return err
	},
	"speak, streamed": func(g *Guard, u *upstream) error {
		_, _, err := agent.SpeechStream(bg, g.Synthesizer(u), "x")
		return err
	},
	"embed": func(g *Guard, u *upstream) error {
		_, err := g.Embedder(embedding{u}).Embed(bg, []string{"x"})
		return err
	},
	"embed a query": func(g *Guard, u *upstream) error {
		_, err := g.Embedder(asymmetric{embedding{u}}).(agent.QueryEmbedder).EmbedQuery(bg, []string{"x"})
		return err
	},
	"image": func(g *Guard, u *upstream) error {
		_, err := g.ImageMaker(u).MakeImages(bg, agent.ImageRequest{})
		return err
	},
	"anything": func(g *Guard, u *upstream) error { return g.Do(bg, u.ask) },
}

func TestEveryKindStopsAskingAServerThatIsDown(t *testing.T) {
	for name, call := range kinds {
		t.Run(name, func(t *testing.T) {
			g := guards(t, Config{Circuit: circuit.Config{Failures: 2, OpenFor: time.Hour}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
			u := &upstream{err: down()}
			for range 2 {
				if err := call(g, u); !errors.HasCode(err, agent.ErrProviderUnavailable) {
					t.Fatalf("err %v", err)
				}
			}
			if err := call(g, u); !errors.HasCode(err, circuit.ErrOpen) || u.calls != 2 || g.State() != circuit.Open {
				t.Fatalf("err %v, %d calls, %s", err, u.calls, g.State())
			}
		})
	}
}

// A gateway with one model down still serves the others; another run's
// guard of the same model knows.
func TestOneModelDownIsNotItsGateway(t *testing.T) {
	gs := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Hour}})
	_ = gs.For("gateway", "a").Do(bg, down)
	if s := gs.For("gateway", "a").State(); s != circuit.Open {
		t.Fatalf("the same model elsewhere: %s", s)
	}
	for _, other := range []*Guard{gs.For("gateway", "b"), gs.For("other", "a")} {
		if other.State() != circuit.Closed {
			t.Fatal("another model, or account, held for it")
		}
	}
}

// The pace is the account's: its models share it, another account's do not.
func TestPaceIsTheAccounts(t *testing.T) {
	gs := guards(t, Config{Rate: ratelimit.Config{RequestsPerMinute: 1}})
	ok := func() error { return nil }
	if err := gs.For("a", "m").Do(bg, ok); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(bg, 20*time.Millisecond)
	defer cancel()
	if err := gs.For("a", "n").Do(ctx, ok); !errors.HasCode(err, agent.ErrProviderRate) {
		t.Errorf("another model of the account passed its pace: %v", err)
	}
	if err := gs.For("b", "m").Do(ctx, ok); err != nil {
		t.Errorf("another account held: %v", err)
	}
}

// A model that hangs with every call it may have holds no other's.
func TestCallsInFlightAreTheModels(t *testing.T) {
	gs := guards(t, Config{Rate: ratelimit.Config{MaxConcurrent: 1}})
	_ = gs.For("a", "m").Do(bg, func() error {
		ctx, cancel := context.WithTimeout(bg, 20*time.Millisecond)
		defer cancel()
		if err := gs.For("a", "m").Do(ctx, func() error { return nil }); err == nil {
			t.Error("two calls at once on one model")
		}
		if err := gs.For("a", "n").Do(bg, func() error { return nil }); err != nil {
			t.Error(err)
		}
		return nil
	})
}

// Calls already waiting for a turn when the server goes down do not ask it.
func TestTheQueueStopsToo(t *testing.T) {
	g := guards(t, Config{Circuit: circuit.Config{Failures: 2, OpenFor: time.Hour}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
	var asked atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_ = g.Do(bg, func() error { asked.Add(1); time.Sleep(time.Millisecond); return down() })
		})
	}
	wg.Wait()
	if n := asked.Load(); n != 2 {
		t.Fatalf("asked %d times, want 2", n)
	}
}

// A turn that never came says nothing of the server: an open circuit does
// not close for it, nor is its probe held.
func TestAWaitGivenUpIsNoAnswer(t *testing.T) {
	gs := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Millisecond}, Rate: ratelimit.Config{MaxConcurrent: 1}})
	g := gs.For("a", "m")
	_ = g.Do(bg, down)
	time.Sleep(5 * time.Millisecond)
	release, _ := g.slots.Acquire(bg)
	ctx, cancel := context.WithTimeout(bg, 10*time.Millisecond)
	defer cancel()
	_ = g.Do(ctx, func() error { t.Error("called"); return nil })
	release()
	if g.State() == circuit.Closed {
		t.Fatal("closed by a call never made")
	}
	if err := g.Do(bg, func() error { return nil }); err != nil || g.State() != circuit.Closed {
		t.Fatalf("the probe was held: %v, %s", err, g.State())
	}
}

func TestAPanicFreesTheTurnAndTheProbe(t *testing.T) {
	g := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Millisecond}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
	_ = g.Do(bg, down)
	time.Sleep(5 * time.Millisecond)
	func() {
		defer func() { _ = recover() }()
		_ = g.Do(bg, func() error { panic("host bug") })
	}()
	ctx, cancel := context.WithTimeout(bg, time.Second)
	defer cancel()
	if err := g.Do(ctx, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

type cut struct{}

func (cut) Read([]byte) (int, error) {
	return 0, errors.New(agent.ErrProviderInterrupted, "cut")
}

// Speech holds its turn until closed; cut off halfway it is a failure,
// left early by the listener it is not.
func TestSpeechLastsUntilItsAudioIsClosed(t *testing.T) {
	g := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Hour}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
	u := &upstream{body: strings.NewReader("sound")}
	audio, _, err := agent.SpeechStream(bg, g.Synthesizer(u), "x")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(bg, 10*time.Millisecond)
	defer cancel()
	if err := g.Do(ctx, func() error { return nil }); err == nil {
		t.Fatal("the turn was given back before the end")
	}
	_, _ = audio.Close(), audio.Close()
	if err := g.Do(bg, func() error { return nil }); err != nil || g.State() != circuit.Closed {
		t.Fatalf("after an early close: %v %s", err, g.State())
	}
	u.body = cut{}
	audio, _, _ = agent.SpeechStream(bg, g.Synthesizer(u), "x")
	_, _ = io.ReadAll(audio)
	_ = audio.Close()
	if g.State() != circuit.Open {
		t.Fatal("speech cut off did not count")
	}
}

func TestCancelledStreamCloseDoesNotCloseOpenCircuit(t *testing.T) {
	g := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Hour}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
	u := &upstream{err: down()}
	_ = g.Do(bg, u.ask)
	if g.State() != circuit.Open {
		t.Fatalf("state %s", g.State())
	}
	u.err = nil
	u.body = strings.NewReader("sound")
	ctx, cancel := context.WithCancel(circuit.Anyway(bg))
	audio, _, err := agent.SpeechStream(ctx, g.Synthesizer(u), "x")
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = audio.Close()
	if g.State() == circuit.Closed {
		t.Fatal("cancelled stream Close() closed an open circuit")
	}
}

func TestHalfOpenCheckDoesNotStealProbe(t *testing.T) {
	g := guards(t, Config{Circuit: circuit.Config{Failures: 1, OpenFor: time.Millisecond}, Rate: ratelimit.Config{MaxConcurrent: 1}}).For("a", "m")
	_ = g.Do(bg, down)
	time.Sleep(5 * time.Millisecond)
	release, _ := g.slots.Acquire(bg)
	ctx, cancel := context.WithTimeout(bg, 30*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- g.Do(ctx, func() error { return nil })
	}()
	time.Sleep(5 * time.Millisecond)
	// Because Check does not claim the probe slot, a direct Begin must still succeed.
	c, err := g.breaker.Begin(bg)
	if err != nil {
		t.Fatalf("queued caller stole half-open probe: %v", err)
	}
	c.Drop()
	release()
	if err := <-done; err != nil {
		t.Fatalf("queued caller failed: %v", err)
	}
}

func TestWhatIsWrappedStaysWhatItWas(t *testing.T) {
	g := guards(t, Config{}).For("a", "m")
	u := &upstream{err: errors.New(agent.ErrProviderRate, "402")}
	if _, ok := g.Embedder(embedding{u}).(agent.QueryEmbedder); ok {
		t.Error("a symmetric embedder became asymmetric")
	}
	if g.Embedder(embedding{u}).Model() != "m" || g.ImageMaker(u).Model() != "m" || g.Provider(u).Info().Name != "m" {
		t.Error("name lost")
	}
	agent.Warm(bg, g.Transcriber(u))
	agent.Warm(bg, g.Synthesizer(u))
	if u.warm != 2 {
		t.Error("not warmed")
	}
	if res, err := g.ImageMaker(u).MakeImages(bg, agent.ImageRequest{}); err == nil || res == nil || res.Text != "paid" {
		t.Error("what a failed image cost is lost")
	}
}

func TestNilGuardsNothing(t *testing.T) {
	var gs *Guards
	g := gs.For("a", "m")
	if g != nil || g.State() != circuit.Closed {
		t.Fatal("not nil")
	}
	for name, call := range kinds {
		if err := call(g, &upstream{body: strings.NewReader("")}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestConfigRefused(t *testing.T) {
	for _, cfg := range []Config{{Circuit: circuit.Config{Failures: -1}}, {Rate: ratelimit.Config{Burst: -1}}} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%+v accepted", cfg)
		}
	}
}
