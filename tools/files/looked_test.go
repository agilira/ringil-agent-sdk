// looked_test.go: a run does not go round making and looking
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package files

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
)

// runOf has a run call the tools of dir, and gives what each answered.
func runOf(t *testing.T, w Workspace, calls ...fake.Step) []string {
	t.Helper()
	p := fake.New(append(calls, fake.Reply("ok"))...)
	r, err := agent.NewRegistry(append(append(w.ReadTools(), w.WriteTools()...), lookTool(w))...)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(agent.Config{Provider: p, Tools: r, Approve: (&agent.Policy{Mode: agent.ModeBypass}).Approve})
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation()
	if _, err := a.Run(t.Context(), conv, agent.UserText("x")); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range conv.Messages() {
		if m.Result != nil {
			out = append(out, m.Result.Content)
		}
	}
	return out
}

// lookTool says the pages of fatto.pdf already looked at.
func lookTool(w Workspace) agent.Tool {
	return agent.NewTool("looked", "test", func(ctx context.Context, _ struct{}) (string, error) {
		at := filepath.Join(w.Dirs()[0], "fatto.pdf")
		data, err := os.ReadFile(at)
		b, _ := json.Marshal(w.LookedAt(ctx, at, data))
		return "seen " + string(b), err
	})
}

func editOf(source, text string) fake.Step {
	b, _ := json.Marshal(args{"path": "fatto.pdf", "from": from(source), "changes": []any{args{"action": "write", "text": text, "at": "top", "pages": "2"}}})
	return fake.Call("edit_pdf", string(b))
}

func TestLooked(t *testing.T) {
	_, w, _ := pdfTools(t, map[string]string{"modulo.pdf": onePDF("", "(Pagina due) Tj")})
	again := func() fake.Step { return editOf("modulo.pdf", "a") }
	look := fake.Call("looked", "{}")
	got := runOf(t, w, again(), look, again(), again(), again(), again(), editOf("fatto.pdf", "b"), look)
	for i, want := range []string{"parts from the top down", "seen [2]", "Wrote", "Wrote", "Wrote", "Not made again", "Wrote", "seen [2]"} {
		if i >= len(got) || !strings.Contains(got[i], want) {
			t.Fatalf("%d: want %q in %q", i, want, got)
		}
	}
	// what the user asks next is another run: it looks, and makes, anew
	if got = runOf(t, w, look, again()); got[0] != "seen null" || !strings.Contains(got[1], "Wrote") {
		t.Errorf("the next run: %q", got)
	}
}
