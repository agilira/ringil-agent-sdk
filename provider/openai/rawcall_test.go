// rawcall_test.go: a tool call written as text never reaches the person
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package openai

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
)

// rawCall is one as it came on 24/12.
const rawCall = "Guardo.<｜DSML｜ calls>\n<｜DSML｜ invoke name=\"bash\">ls</｜DSML｜ invoke>\n</｜DSML｜ calls>"

// Not shown, cut at every place a stream may cut it.
func TestCallAsTextIsNotShown(t *testing.T) {
	runes := []rune(rawCall)
	for i := range runes {
		got, sink := collect()
		body := sse(content(t, string(runes[:i])), content(t, string(runes[i:])), `{"choices":[{"delta":{},"finish_reason":"stop"}]}`, `[DONE]`)
		resp, err := decodeStream(strings.NewReader(body), sink, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if shown := strings.Join(*got, ""); shown != "Guardo." || resp.Message.Text() != "Guardo." || !resp.CallAsText {
			t.Fatalf("cut at %d: shown %q, kept %q", i, shown, resp.Message.Text())
		}
	}
}

func TestCallAsTextInAWholeReply(t *testing.T) {
	whole, err := json.Marshal(rawCall)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := parseBody([]byte(`{"choices":[{"message":{"content":`+string(whole)+`},"finish_reason":"stop"}]}`), true)
	if err != nil || resp.Message.Text() != "Guardo." || !resp.CallAsText {
		t.Fatalf("whole: %+v %v", resp, err)
	}
}

// Text that only looks like one is whole: a page's tags, a comparison, a
// reply that ends where a mark would begin; and words about such a mark, in
// whatever kind of quotes (audit 24/12: only some were told, the rest of the
// answer lost).
func TestTextWithTagsIsWhole(t *testing.T) {
	const mark = "<｜DSML｜ calls>"
	for _, text := range []string{
		"<div>a < b</div>", "DSML", "a <", "a <｜", "<｜DSM fine", "The token " + mark + " opens a call. More follows.",
		"It writes `" + mark + "` and then", "Lo scrive ``" + mark + "``.", "So:\n```\n" + mark + "\n```\nis it.", "~~~\n" + mark + "\n~~~",
		"> ```\n> " + mark + "\n> ```", "- ```\n  " + mark + "\n  ```\n", "<code>" + mark + "</code>", "`a\n" + mark + "`",
		"One: ```\n" + rawCall + "\n```", "One:\n```\n" + rawCall + "\n```\nThat is all.", "One `" + rawCall + "` in a line.",
		"~~~\n" + rawCall + "\nls\n~~~\nand more", "    " + mark + "\n\nis indented.",
	} {
		if shown, resp := liveReply(t, text, true); shown != text || resp.Message.Text() != text || resp.CallAsText {
			t.Errorf("%q: shown %q", text, shown)
		}
	}
	// asked with no tools, no reply calls one: nothing is taken out
	if shown, resp := liveReply(t, rawCall, false); shown != rawCall || resp.CallAsText {
		t.Errorf("no tools: %q", shown)
	}
}

// A call is one whatever is before it, stray quotes and an earlier mention
// included.
func TestACallAfterAnyText(t *testing.T) {
	call := rawCall[len("Guardo."):]
	for _, before := range []string{"", "```ls``` ", "```\na\n```", "```\nnever closed\n", "it`s ", "It writes `<｜DSML｜ calls>` so: "} {
		if shown, resp := liveReply(t, before+call, true); shown != before || !resp.CallAsText {
			t.Errorf("%q: shown %q", before, shown)
		}
	}
	native := "<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>function<｜tool▁sep｜>bash\n```json\n{}\n```<｜tool▁call▁end｜><｜tool▁calls▁end｜>"
	if shown, resp := liveReply(t, "Ok. "+native, true); shown != "Ok. " || !resp.CallAsText {
		t.Errorf("native: %q", shown)
	}
	// stopped at the reply's length, in the middle of it
	if got, cut := withoutRaw("Ok. "+call[:len(call)/2]+" ls", true, true); got != "Ok. " || !cut {
		t.Errorf("unended: %q", got)
	}
}

// The model went on as if it had run: what it says of it goes too.
func TestACallTheModelWentOnAfter(t *testing.T) {
	native := "<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>function<｜tool▁sep｜>bash\n```json\n{}\n```<｜tool▁call▁end｜><｜tool▁calls▁end｜>"
	for _, c := range []string{rawCall[len("Guardo."):], native, "<｜DSML｜ invoke name=\"bash\">ls", "<｜DSML｜ invoke name=\"made_up\">x</｜DSML｜ invoke>"} {
		for _, before := range []string{"Guardo. ", "```\na\n```\n", "Vedi ```ls```: "} {
			if shown, resp := liveReply(t, before+c+"\n\nFatto: ho creato la pagina.", true); shown != before || !resp.CallAsText {
				t.Errorf("went on after %q: %q", c, shown)
			}
		}
	}
}

// However it comes in pieces, a reply is shown as when it comes whole.
func TestPiecesAreAsTheWhole(t *testing.T) {
	bits := []string{"<｜DSML｜ calls>", "</｜DSML｜ calls>", "<｜DSML｜ invoke name=\"bash\">", "</｜DSML｜ invoke>", "<｜tool▁call▁begin｜>f<｜tool▁sep｜>bash", "`", "\n```\n", "~~~", "ciao ", "<", "｜", "\n", "."}
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		text := ""
		for range 1 + r.IntN(9) {
			text += bits[r.IntN(len(bits))]
		}
		want, cut := withoutRaw(text, true, false)
		g := rawGate{}
		got := ""
		for left := text; left != ""; {
			n := 1 + r.IntN(len(left))
			got, left = got+g.pass(left[:n]), left[n:]
		}
		if got += g.rest(false); got != want || g.cut != cut || !strings.HasPrefix(text, got) || !cut && got != text {
			t.Fatalf("%q: %q, whole %q", text, got, want)
		}
	}
}

// liveReply is what is shown of a reply of text, a character at a time.
func liveReply(t *testing.T, text string, tools bool) (string, *agent.Response) {
	t.Helper()
	var shown strings.Builder
	var events []string
	for _, r := range text {
		events = append(events, content(t, string(r)))
	}
	resp, err := decodeStream(strings.NewReader(sse(append(events, `[DONE]`)...)), func(d string) error { shown.WriteString(d); return nil }, nil, tools)
	if err != nil {
		t.Fatal(err)
	}
	return shown.String(), resp
}

func content(t *testing.T, text string) string {
	t.Helper()
	b, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return `{"choices":[{"delta":{"content":` + string(b) + `}}]}`
}

// Streaming a large payload after a raw mark stays linear in memory and time.
func TestRawGateLinearOnLargeHeldStream(t *testing.T) {
	g := rawGate{}
	_ = g.pass(`<｜DSML｜ invoke name="bash">ls</｜DSML｜ invoke>`)
	chunk := "abcd"
	for range 64 * 1024 { // 256 KiB in 4-byte deltas
		if out := g.pass(chunk); out != "" {
			t.Fatalf("unexpected output while holding: %q", out)
		}
	}
	if !g.holding {
		t.Fatal("expected holding to stay latched")
	}
	if got := g.rest(false); got != "" || !g.cut {
		t.Fatalf("expected raw call cut, got len=%d cut=%v", len(got), g.cut)
	}
}

// A backtick, fence or </code> after an unquoted raw tool call does not
// bypass filtering when no matching opener appeared before it.
func TestQuotedDoesNotBypassUnopenedBacktick(t *testing.T) {
	call := "<｜DSML｜ invoke name=\"bash\">ls</｜DSML｜ invoke>"
	for _, after := range []string{"\n```\noutput\n```", " `ls` shows files", " ~~~\nx\n~~~", "</code>"} {
		got, cut := withoutRaw("Checking. "+call+after, true, false)
		if !cut || got != "Checking. " {
			t.Errorf("after %q: got %q cut=%v", after, got, cut)
		}
	}
}
