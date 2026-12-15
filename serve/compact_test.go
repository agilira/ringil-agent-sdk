package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/agilira/go-errors"
	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// /compact: a run of its own sums up the conversation; the history shows
// the request and the summary, and a second one with nothing new fails.
func TestCompactRun(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	summaries := fake.New(fake.Reply("RIASSUNTO"))
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok")), Compaction: agent.Compaction{Summarizer: summaries}})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","input":"ciao"}`, http.StatusCreated)
	s := a.start(`{"profile":"default","conversation":"c1","compact":"il budget"}`)
	s = a.until(s.ID, over)
	if s.State != Completed {
		t.Fatalf("%+v", s)
	}
	checkCompactHistory(t, a)
	checkCompactRefused(t, a)
}

// checkCompactHistory: the history shows the request and the summary.
func checkCompactHistory(t *testing.T, a *api) {
	t.Helper()
	var history struct{ Messages []HistoryMessage }
	a.json("GET", "/v1/conversations/c1/messages", http.StatusOK, &history)
	m := history.Messages
	if len(m) != 4 || m[2].Compaction != "asked" || m[2].Text != "/compact il budget" || m[3].Compaction != "summary" || m[3].Text != "RIASSUNTO" {
		b, _ := json.Marshal(m)
		t.Fatalf("%s", b)
	}
}

// checkCompactRefused: nothing new, no conversation, an input with it.
func checkCompactRefused(t *testing.T, a *api) {
	t.Helper()
	again := a.until(a.start(`{"profile":"default","conversation":"c1","compact":""}`).ID, over)
	if again.State != Failed || again.Error == nil || again.Error.Code != string(agent.ErrNothingToCompact) {
		t.Fatalf("%+v", again)
	}
	for _, bad := range []string{
		`{"profile":"default","compact":""}`,                                 // no conversation
		`{"profile":"default","conversation":"c1","compact":"","input":"x"}`, // an input too
		`{"profile":"default","conversation":"c1","compact":"","again":1}`,   // again too
	} {
		a.runBody(bad, http.StatusBadRequest)
	}
}

// StartFrom with Compact accepts zero Input, requires a Conversation,
// and serves conversation history without blocking while compact runs.
func TestCompactStartFromAndRunningHistory(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	summarizer := &blockingSummary{started: started, release: release, reply: "RIASSUNTO"}
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok")), Compaction: agent.Compaction{Summarizer: summarizer}})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","input":"ciao"}`, http.StatusCreated)

	focus := "il budget"
	if _, err := a.srv.StartFrom(Request{Profile: "default", Compact: &focus}); !errors.HasCode(err, ErrInput) {
		t.Fatalf("missing conversation: %v", err)
	}
	snap, err := a.srv.StartFrom(Request{Profile: "default", Conversation: "c1", Compact: &focus})
	if err != nil {
		t.Fatal(err)
	}
	<-started

	var history struct{ Messages []HistoryMessage }
	a.json("GET", "/v1/conversations/c1/messages", http.StatusOK, &history)
	if n := len(history.Messages); n != 3 || history.Messages[n-1].Compaction != "asked" || history.Messages[n-1].Text != "/compact il budget" {
		b, _ := json.Marshal(history.Messages)
		t.Fatalf("running history: %s", b)
	}

	close(release)
	if end := a.until(snap.ID, over); end.State != Completed {
		t.Fatalf("%+v", end)
	}
}

type blockingSummary struct {
	started chan struct{}
	release chan struct{}
	reply   string
}

func (b *blockingSummary) Info() agent.ModelInfo { return agent.ModelInfo{Name: "blocking-summary"} }
func (b *blockingSummary) Generate(ctx context.Context, _ *agent.Request, _ agent.TextSink) (*agent.Response, error) {
	close(b.started)
	select {
	case <-b.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &agent.Response{Message: agent.AssistantText(b.reply)}, nil
}
