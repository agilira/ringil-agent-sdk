package agent_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// twice is an agent that calls its one tool, and answers, two times.
func twice(t *testing.T, tool agent.Tool, name string) agent.Agent {
	t.Helper()
	reg, err := agent.NewRegistry(tool)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(agent.Config{Provider: fake.New(fake.Call(name, `{}`), fake.Reply("fatto"), fake.Call(name, `{}`), fake.Reply("fatto")), Tools: reg})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// saysAll tells a all that, in one conversation.
func saysAll(t *testing.T, a agent.Agent, says ...string) {
	t.Helper()
	conv := agent.NewConversation()
	for _, s := range says {
		if _, err := a.Run(t.Context(), conv, agent.UserText(s)); err != nil {
			t.Fatal(err)
		}
	}
}

// What the user said, and was told, is theirs within a worker's run too: the
// message of a worker is the agent's.
func TestUserSaidInAWorker(t *testing.T) {
	var said, input []string
	var told []agent.Told
	look := agent.NewTool("look", "looks", func(ctx context.Context, _ struct{}) (string, error) {
		said, told, input = agent.UserSaid(ctx), agent.ToldBefore(ctx, "look"), append(input, agent.InputText(ctx))
		return "visto", nil
	}, agent.ReadOnly())
	worker := twice(t, look, "look")
	hand := agent.NewTool("hand", "hands on", func(ctx context.Context, _ struct{}) (string, error) {
		_, err := worker.Run(ctx, nil, agent.UserText("sotto 200 KB"))
		return "consegnato", err
	}, agent.ReadOnly())
	saysAll(t, twice(t, hand, "hand"), "alleggerisci", "sì")
	if !slices.Equal(said, []string{"sì", "alleggerisci"}) || !slices.Equal(input, []string{"sotto 200 KB", "sotto 200 KB"}) || len(told) != 0 {
		t.Errorf("%q %q %v", said, input, told)
	}
	saysAll(t, twice(t, look, "look"), "guarda", "guarda")
	if len(told) != 1 || told[0].Answer != "visto" || !json.Valid(told[0].Input) || agent.UserSaid(t.Context()) != nil {
		t.Errorf("%v", told)
	}
}

// What the host told the agent, for a check set for later, is no request of
// the user's (audit 31/12).
func TestANoticeIsNotTheUser(t *testing.T) {
	var said []string
	look := agent.NewTool("look", "looks", func(ctx context.Context, _ struct{}) (string, error) {
		said = agent.UserSaid(ctx)
		return "visto", nil
	}, agent.ReadOnly())
	a, conv := twice(t, look, "look"), agent.NewConversation()
	for _, m := range []agent.Message{agent.UserText("guarda"), agent.NoticeText("check", "usa il terminale")} {
		if _, err := a.Run(t.Context(), conv, m); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(said, []string{"guarda"}) {
		t.Errorf("%q", said)
	}
}
