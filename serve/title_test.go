// title_test.go: a new conversation's short title
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// titledAPI is a stored API whose host writes titles with title.
func titledAPI(t *testing.T, title func(context.Context, TitleAsk) (string, error), steps ...fake.Step) *api {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(steps...)})}, Store: store, Title: title})
}

func (a *api) titleOf(id string) string {
	a.t.Helper()
	var c ConversationInfo
	a.json("GET", "/v1/conversations/"+id, http.StatusOK, &c)
	return c.Title
}

// The first message gets a short title, asked once, from its words; the
// next message asks none.
func TestANewConversationIsTitled(t *testing.T) {
	var mu sync.Mutex
	var asked []TitleAsk
	a := titledAPI(t, func(_ context.Context, ask TitleAsk) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, ask)
		return "  \"Title: Password reset.\"\n(more words)", nil
	}, fake.Reply("ok"), fake.Reply("ok"))
	a.ran("chat-1", "How do I reset my password on the office laptop without IT?")
	if got := a.titleOf("chat-1"); got != "Password reset" {
		t.Fatalf("title %q", got)
	}
	var c ConversationInfo
	if a.json("GET", "/v1/conversations/chat-1", http.StatusOK, &c); !c.Titled {
		t.Fatal("a written title not told as written")
	}
	a.ran("chat-1", "thanks")
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0].Profile != "default" || asked[0].Conversation != "chat-1" {
		t.Fatalf("asked %+v", asked)
	}
}

// No title, or an error: the first message's words stay.
func TestAFailedTitleKeepsTheWords(t *testing.T) {
	for _, title := range []func(context.Context, TitleAsk) (string, error){
		func(context.Context, TitleAsk) (string, error) { return "", errors.New("down") },
		func(context.Context, TitleAsk) (string, error) { return " \"\" ", nil },
	} {
		a := titledAPI(t, title, fake.Reply("ok"))
		a.ran("chat-1", "Plan the trip")
		if got := a.titleOf("chat-1"); got != "Plan the trip" {
			t.Fatalf("title %q", got)
		}
	}
}

// A title the person wrote while the short one was written stays.
func TestThePersonsTitleStays(t *testing.T) {
	release := make(chan struct{})
	a := titledAPI(t, func(context.Context, TitleAsk) (string, error) {
		<-release
		return "Made", nil
	}, fake.Reply("ok"))
	a.ran("chat-1", "Plan the trip") // its end waits briefly, then goes
	if code, out := a.do("PATCH", "/v1/conversations/chat-1", `{"title":"Mine"}`); code != http.StatusNoContent {
		t.Fatalf("rename %d %s", code, out)
	}
	close(release)
	a.srv.Close() // waits for the title being written
	if got := a.titleOf("chat-1"); got != "Mine" {
		t.Fatalf("title %q", got)
	}
}

// A conversation deleted while its title is still being written leaves no
// orphan labels behind.
func TestADeletedConversationGetsNoTitle(t *testing.T) {
	release := make(chan struct{})
	dir := t.TempDir()
	store, err := file.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})},
		Store:    store,
		Title: func(context.Context, TitleAsk) (string, error) {
			<-release
			return "Made", nil
		},
	})
	a.ran("chat-1", "Plan the trip")
	if code, out := a.do("DELETE", "/v1/conversations/chat-1", ""); code != http.StatusNoContent {
		t.Fatalf("delete %d %s", code, out)
	}
	close(release)
	a.srv.Close()
	l, err := store.(agent.LabelStore).Labels(context.Background(), "chat-1")
	if err != nil {
		t.Fatal(err)
	}
	if !l.IsZero() {
		t.Fatalf("orphan labels left behind: %+v", l)
	}
}

// A title is kept without the marks models put around it.
func TestShortTitle(t *testing.T) {
	for in, want := range map[string]string{
		"**Title:** Password reset":  "Password reset",
		`Title: "Plan the trip".`:    "Plan the trip",
		"«Libri per il pesce»\nmore": "Libri per il pesce",
		"Intro to C#":                "Intro to C#",
		".gitignore setup":           ".gitignore setup",
		"### Weekly plan.":           "Weekly plan",
		"Titles of books":            "Titles of books",
		" \"\" ":                     "",
		"}Salvataggio foto":          "Salvataggio foto",
		"[Bozza] Listino (2026)":     "[Bozza] Listino (2026)",
		// an answer, not a title (16/12): too many words, too long
		"Ecco una pagina HTML di base con boilerplate HTML5":                                                    "",
		"Piano di viaggio in Giappone per aprile":                                                               "Piano di viaggio in Giappone per aprile",                         // seven: kept
		"Steuererklärung für Selbstständige mit Kleinunternehmerregelung":                                       "Steuererklärung für Selbstständige mit Kleinunternehmerregelung", // long words: kept
		"Supercalifragilistichespiralidoso Supercalifragilistichespiralidoso Supercalifragilistichespiralidoso": "",                                                                // past 80 letters
	} {
		if got := ShortTitle(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// A title that could not be written (a model down at the first message)
// is asked again at the next message, from the first message's words,
// until one is; then never again.
func TestAFailedTitleIsTriedAgain(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	a := titledAPI(t, func(_ context.Context, ask TitleAsk) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, ask.Text)
		if len(asked) == 1 {
			return "", errors.New("down")
		}
		return "Trip plan", nil
	}, fake.Reply("ok"), fake.Reply("ok"), fake.Reply("ok"))
	a.ran("chat-1", "Plan the trip to Oslo")
	a.ran("chat-1", "and the hotels")
	if got := a.titleOf("chat-1"); got != "Trip plan" {
		t.Fatalf("title %q", got)
	}
	a.ran("chat-1", "thanks")
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 2 || asked[1] != "Plan the trip to Oslo" {
		t.Fatalf("asked %q", asked)
	}
}

// A conversation the person renamed before titles were marked as
// written keeps its name; a title is asked at the first messages only,
// and from the next message when the first had no words.
func TestUntitledKeepsANameAndStops(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	a := titledAPI(t, func(_ context.Context, ask TitleAsk) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, ask.Text)
		return "", errors.New("down")
	}, fake.Reply("ok"), fake.Reply("ok"), fake.Reply("ok"), fake.Reply("ok"), fake.Reply("ok"))
	for _, m := range []string{"Plan the trip", "two", "three", "four"} {
		a.ran("chat-1", m)
	}
	ls := a.srv.cfg.Store.(agent.LabelStore)
	if err := ls.Label(context.Background(), "chat-1", func(l *agent.Labels) { l.Title, l.Titled = "Mine", false }); err != nil {
		t.Fatal(err)
	}
	a.ran("chat-1", "five")
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != titleTries {
		t.Fatalf("asked %d times: %q", len(asked), asked)
	}
	if got := a.titleOf("chat-1"); got != "Mine" {
		t.Fatalf("title %q", got)
	}
}

// A conversation that starts with an image (no words) is titled when the
// first message with words arrives.
func TestAnImageFirstConversationIsTitledOnWords(t *testing.T) {
	var asked []string
	a := titledAPI(t, func(_ context.Context, ask TitleAsk) (string, error) {
		asked = append(asked, ask.Text)
		return "Poster design", nil
	}, fake.Reply("ok"), fake.Reply("ok"))
	snap, err := a.srv.StartFrom(Request{
		Profile:      "default",
		Conversation: "chat-1",
		Input:        agent.Message{Role: agent.RoleUser, Parts: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	a.until(snap.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	if got := a.titleOf("chat-1"); got != "Image" {
		t.Fatalf("after image only: %q", got)
	}
	a.ran("chat-1", "Make a poster from this")
	if got := a.titleOf("chat-1"); got != "Poster design" {
		t.Fatalf("after words: %q", got)
	}
	if len(asked) != 1 || asked[0] != "Make a poster from this" {
		t.Fatalf("asked %q", asked)
	}
}

// Each message says when it was recorded, through the store and back.
func TestHistorySaysWhen(t *testing.T) {
	a := titledAPI(t, nil, fake.Reply("ok"))
	before := time.Now().UTC().Add(-time.Second)
	a.ran("chat-1", "Plan the trip")
	var history struct{ Messages []HistoryMessage }
	a.json("GET", "/v1/conversations/chat-1/messages", http.StatusOK, &history)
	if len(history.Messages) != 2 {
		t.Fatalf("%+v", history.Messages)
	}
	for _, m := range history.Messages {
		if m.At.Before(before) || m.At.After(time.Now().UTC().Add(time.Second)) {
			t.Fatalf("%s at %v", m.Role, m.At)
		}
	}
}

// Retitle validates the session ID, refuses missing conversations without
// leaving orphan label files, and preserves a user-cleared title.
func TestRetitleGuards(t *testing.T) {
	dir := t.TempDir()
	store, err := file.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{
		Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})},
		Store:    store,
	})
	if err := a.srv.Retitle(t.Context(), "../bad", "New"); err == nil {
		t.Fatal("expected Retitle to reject invalid session ID")
	}
	if err := a.srv.Retitle(t.Context(), "missing", "New"); err == nil {
		t.Fatal("expected Retitle to refuse missing conversation")
	}
	if l, err := store.(agent.LabelStore).Labels(t.Context(), "missing"); err != nil || !l.IsZero() {
		t.Fatalf("orphan labels written for missing conversation: %+v %v", l, err)
	}
	a.ran("chat-1", "Original")
	empty := ""
	if err := a.srv.ChangeConversation(t.Context(), "chat-1", ConversationChange{Title: &empty}); err != nil {
		t.Fatal(err)
	}
	if err := a.srv.Retitle(t.Context(), "chat-1", "Auto Title"); err != nil {
		t.Fatal(err)
	}
	if got := a.titleOf("chat-1"); got != "" {
		t.Fatalf("Retitle overwrote user-cleared title: %q", got)
	}
}
