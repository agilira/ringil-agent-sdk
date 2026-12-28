// conversations_test.go: the stored conversations over the API
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

func storedAPI(t *testing.T, steps ...fake.Step) *api {
	t.Helper()
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(steps...)})}, Store: store})
}

func (a *api) ran(conversation, input string) {
	a.t.Helper()
	body, _ := json.Marshal(map[string]string{"profile": "default", "conversation": conversation, "input": input})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
}

func (a *api) json(method, path string, want int, v any) {
	a.t.Helper()
	code, out := a.do(method, path, "")
	if code != want {
		a.t.Fatalf("%s %s: %d %s", method, path, code, out)
	}
	if v != nil {
		if err := json.Unmarshal([]byte(out), v); err != nil {
			a.t.Fatalf("%s %s: %v %s", method, path, err, out)
		}
	}
}

// A conversation is listed with the title of its first message.
func TestConversationsListed(t *testing.T) {
	a := storedAPI(t, fake.Reply("first answer"))
	a.ran("chat-1", "How do I   reset\nmy password?")
	var list []ConversationInfo
	a.json("GET", "/v1/conversations", http.StatusOK, &list)
	if len(list) != 1 || list[0].Title != "How do I reset my password?" || list[0].Running {
		t.Fatalf("%+v", list)
	}
}

// Its messages are read back in pages, the last by default.
func TestConversationPages(t *testing.T) {
	a := storedAPI(t, fake.Reply("first answer"), fake.Reply("second answer"))
	a.ran("chat-1", "one")
	a.ran("chat-1", "two")
	var h History
	a.json("GET", "/v1/conversations/chat-1/messages?limit=2", http.StatusOK, &h)
	if h.Total != 4 || h.From != 2 || len(h.Messages) != 2 || h.Messages[1].Text != "second answer" {
		t.Fatalf("last page %+v", h)
	}
	a.json("GET", "/v1/conversations/chat-1/messages?from=0&limit=1", http.StatusOK, &h)
	if h.Messages[0].Role != agent.RoleUser || h.Messages[0].Index != 0 {
		t.Fatalf("first page %+v", h)
	}
}

// It is renamed and deleted.
func TestConversationRenameDelete(t *testing.T) {
	a := storedAPI(t, fake.Reply("ok"))
	a.ran("chat-1", "hello")
	if code, out := a.do("PATCH", "/v1/conversations/chat-1", `{"title":"Password"}`); code != http.StatusNoContent {
		t.Fatalf("rename %d %s", code, out)
	}
	var list []ConversationInfo
	a.json("GET", "/v1/conversations", http.StatusOK, &list)
	if list[0].Title != "Password" {
		t.Fatalf("renamed %+v", list)
	}
	a.json("DELETE", "/v1/conversations/chat-1", http.StatusNoContent, nil)
	a.json("GET", "/v1/conversations", http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("after delete %+v", list)
	}
}

func TestConversationsRefusals(t *testing.T) {
	a := storedAPI(t)
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/v1/conversations/nope/messages", "", http.StatusNotFound}, // never created by a read
		{"GET", "/v1/conversations/x/messages?from=-1", "", http.StatusBadRequest},
		{"GET", "/v1/conversations/x/messages?limit=0", "", http.StatusBadRequest},
		{"GET", "/v1/conversations/bad%20id/messages", "", http.StatusBadRequest},
		{"PATCH", "/v1/conversations/bad%20id", `{"title":"x"}`, http.StatusBadRequest},
		{"DELETE", "/v1/conversations/bad%20id", "", http.StatusBadRequest},
		{"PATCH", "/v1/conversations/nope", `{"title":"x"}`, http.StatusNotFound},
		{"PATCH", "/v1/conversations/x", `{}`, http.StatusBadRequest},
		{"PATCH", "/v1/conversations/x", `{"pinned":"yes"}`, http.StatusBadRequest},
		{"DELETE", "/v1/conversations/nope", "", http.StatusNotFound},
	} {
		if code, out := a.do(c.method, c.path, c.body); code != c.code {
			t.Errorf("%s %s: %d %s", c.method, c.path, code, out)
		}
	}
}

// What was attached is named in the history, never sent again.
func TestHistoryNamesAttachments(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	m := historyMessage(3, agent.UserMessage("look", agent.Part{Type: agent.PartImage, MIME: "image/png", Data: png}))
	b, _ := json.Marshal(m)
	if len(m.Attachments) != 1 || m.Attachments[0].Bytes != int64(len(png)) || strings.Contains(string(b), "iVBOR") {
		t.Fatalf("%s", b)
	}
	video := historyMessage(4, agent.UserMessage("watch", agent.Part{Type: agent.PartVideo, MIME: "video/mp4", Data: make([]byte, 40)}))
	if len(video.Attachments) != 1 || video.Attachments[0].Type != agent.PartVideo || video.Attachments[0].Bytes != 40 {
		t.Fatalf("a video not named: %+v", video.Attachments)
	}
}

// A sound is named among a message's attachments, as a video is.
func TestHistoryNamesSounds(t *testing.T) {
	sound := historyMessage(5, agent.UserMessage("listen", agent.Part{Type: agent.PartAudio, MIME: "audio/mpeg", Data: make([]byte, 30)}))
	if len(sound.Attachments) != 1 || sound.Attachments[0].Type != agent.PartAudio || sound.Attachments[0].Bytes != 30 {
		t.Fatalf("a sound not named: %+v", sound.Attachments)
	}
}

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{
		"  hello \n\t world ":         "hello world",
		"a\x1b[31mb":                  "a[31mb",
		"bad\xfftitle":                "badtitle",
		"tab\there":                   "tab here",
		strings.Repeat("parola ", 40): strings.TrimSpace(strings.Repeat("parola ", 16)) + "…",
	} {
		if got := agent.CleanTitle(in); got != want || len(got) > agent.MaxTitle {
			t.Errorf("%q: %q (%d bytes)", in, got, len(got))
		}
	}
}

// Images and PDFs sent with the input reach the model as parts of the
// user's message; what is not one, or too many, is refused.
func TestRunAttachments(t *testing.T) {
	png := encodedPicture(t, 4, 4, true)
	pdf := []byte("%PDF-1.4\nscan")
	model := fake.New(fake.Reply("seen"))
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store})
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "c1", "attachments": []map[string]any{
		{"mime": "image/png", "data": png}, {"mime": "application/pdf", "data": pdf}}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	reqs := model.Requests()
	if len(reqs) != 1 || reqs[0].Messages[0].Images() != 2 {
		t.Fatalf("the model saw %d requests", len(reqs))
	}
	var list []ConversationInfo
	a.json("GET", "/v1/conversations", http.StatusOK, &list)
	if list[0].Title != "Image" {
		t.Fatalf("title %+v", list)
	}
	many := make([]map[string]any, maxAttachments+1)
	for i := range many {
		many[i] = map[string]any{"mime": "image/png", "data": png}
	}
	for name, atts := range map[string][]map[string]any{
		"fake png":   {{"mime": "image/png", "data": []byte("not a png")}},
		"text file":  {{"mime": "text/plain", "data": []byte("hello")}},
		"fake pdf":   {{"mime": "application/pdf", "data": []byte("hello")}},
		"fake video": {{"mime": "video/mp4", "data": []byte("not a video")}},
		"fake sound": {{"mime": "audio/mpeg", "data": []byte("not a sound")}},
		"voice webm": {{"mime": "audio/webm", "data": webmVoice}},
		"too many":   many,
	} {
		body, _ := json.Marshal(map[string]any{"profile": "default", "input": "x", "attachments": atts})
		if code, out := a.do("POST", "/v1/runs", string(body)); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
}

// Regression: a video sent over HTTP POST /v1/runs is parsed as PartVideo,
// titles the conversation "Video", and downloads with the matching extension.
func TestVideoAttachmentOverHTTP(t *testing.T) {
	mp4 := append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0}, make([]byte, 32)...)
	model := fake.New(fake.Reply("seen"))
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store})
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "cv1", "attachments": []map[string]any{
		{"mime": "video/mp4", "data": mp4}}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	reqs := model.Requests()
	if len(reqs) != 1 || len(reqs[0].Messages[0].Parts) != 1 || reqs[0].Messages[0].Parts[0].Type != agent.PartVideo {
		t.Fatalf("expected PartVideo, got %+v", reqs)
	}
	if got := first(t, a.conversations(), "cv1", false); got.Title != "Video" {
		t.Fatalf("title %q, want Video", got.Title)
	}
	resp := a.raw("GET", "/v1/conversations/cv1/messages/0/attachments/0", "Authorization", "Bearer "+token)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment-0.mp4") {
		t.Fatalf("download status=%d disposition=%q", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
}

// conversations lists the conversations afresh: a field left out would
// keep the value of a list decoded before.
func (a *api) conversations() []ConversationInfo {
	a.t.Helper()
	var list []ConversationInfo
	a.json("GET", "/v1/conversations", http.StatusOK, &list)
	return list
}

func (a *api) pin(id string, on bool) {
	a.t.Helper()
	body := `{"pinned":false}`
	if on {
		body = `{"pinned":true}`
	}
	if code, out := a.do("PATCH", "/v1/conversations/"+id, body); code != http.StatusNoContent {
		a.t.Fatalf("pin %s %v: %d %s", id, on, code, out)
	}
}

// first is the list's first conversation, checked to be id with pinned.
func first(t *testing.T, list []ConversationInfo, id string, pinned bool) ConversationInfo {
	t.Helper()
	if len(list) == 0 || list[0].ID != id || list[0].Pinned != pinned {
		t.Fatalf("want %s first (pinned %v): %+v", id, pinned, list)
	}
	return list[0]
}

// A pinned conversation comes first, whatever its date, and keeps its
// title through a run; each names the agent that answered it last.
func TestConversationPinAndProfile(t *testing.T) {
	a := storedAPI(t, fake.Reply("a"), fake.Reply("b"), fake.Reply("c"))
	a.ran("old", "first")
	a.ran("new", "second")
	a.pin("old", true)
	list := a.conversations()
	if got := first(t, list, "old", true); got.Title != "first" || got.Profile != "default" {
		t.Fatalf("%+v", got)
	}
	if list[1].Pinned || list[1].Profile != "default" {
		t.Fatalf("%+v", list[1])
	}
	a.ran("old", "third") // a run does not unpin it nor retitle it
	if got := first(t, a.conversations(), "old", true); got.Title != "first" {
		t.Fatalf("after a run %+v", got)
	}
	a.pin("old", false)
	first(t, a.conversations(), "old", false) // the latest: the run just now
}

// A run on a project marks its conversation: the next runs of it keep
// the project, another is refused, and the list is filtered by it.
func TestConversationProject(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		seen = append(seen, ProjectOf(ctx))
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","project":"launch-q4","input":"hi"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","input":"again"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","project":"other","input":"x"}`, http.StatusBadRequest)
	a.runBody(`{"profile":"default","conversation":"c2","input":"none"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","project":"../x","input":"x"}`, http.StatusBadRequest)
	if strings.Join(seen, ",") != "launch-q4,launch-q4," {
		t.Fatalf("ProjectOf %q", seen)
	}
	a.onlyConversation("?project=launch-q4", "c1")
	a.onlyConversation("?project=", "c2")
}

// A model asked with a new conversation's first run is kept with it: the
// next runs get it (ModelOf), one may ask another for itself, PATCH
// changes it ("" Automatic), the list says it; a bad one is refused.
func TestConversationModel(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		seen = append(seen, ModelOf(ctx))
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","model":"openai:gpt-5.5","input":"hi"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","input":"again"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","model":"anthropic:claude-x","input":"once"}`, http.StatusCreated)
	if got := first(t, a.conversations(), "c1", false); got.Model != "openai:gpt-5.5" {
		t.Fatalf("listed %+v", got)
	}
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"model":""}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	a.runBody(`{"profile":"default","conversation":"c1","input":"auto"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","model":"ollama:qwen3:8b","input":"one-off"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","model":"Bad","input":"x"}`, http.StatusBadRequest)
	if code, _ := a.do("PATCH", "/v1/conversations/c1", `{"model":"x\u001b"}`); code != http.StatusBadRequest {
		t.Fatalf("a bad model changed: %d", code)
	}
	if strings.Join(seen, ",") != "openai:gpt-5.5,openai:gpt-5.5,anthropic:claude-x,,ollama:qwen3:8b" {
		t.Fatalf("ModelOf %q", seen)
	}
}

// A new conversation keeps the model its first run asked, not one a
// conversation of the same id left in its labels.
func TestConversationModelFresh(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ls := store.(agent.LabelStore)
	if err := ls.Label(context.Background(), "c9", func(l *agent.Labels) { l.Model = "old:left" }); err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c9","input":"hi"}`, http.StatusCreated)
	if l, _ := ls.Labels(context.Background(), "c9"); l.Model != "" {
		t.Fatalf("kept %q", l.Model)
	}
}

// runBody posts a run and waits for its end when it starts.
func (a *api) runBody(body string, want int) {
	a.t.Helper()
	code, out := a.do("POST", "/v1/runs", body)
	if code != want {
		a.t.Fatalf("%s: %d %s", body, code, out)
	}
	if code != http.StatusCreated {
		return
	}
	var s Snapshot
	_ = json.Unmarshal([]byte(out), &s)
	a.until(s.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
}

// onlyConversation: the list filtered by query holds only id.
func (a *api) onlyConversation(query, id string) {
	a.t.Helper()
	var list []ConversationInfo
	a.json("GET", "/v1/conversations"+query, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != id {
		a.t.Fatalf("%s: %+v", query, list)
	}
}

// Two runs on one new conversation, each with its own project, at once:
// one of them is refused, never both run.
func TestConversationProjectRace(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("a"), fake.Reply("b"))})}, Store: store})
	first, err := a.srv.StartFrom(Request{Profile: "default", Conversation: "race", Project: "x", Input: agent.UserText("hi")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.srv.Wait(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.srv.StartFrom(Request{Profile: "default", Conversation: "race", Project: "y", Input: agent.UserText("hi")}); status(err) != http.StatusBadRequest {
		t.Fatalf("a run of another project on it: %v", err)
	}
}

// A conversation is moved to a project, and out of it.
func TestConversationMovedToAProject(t *testing.T) {
	a := storedAPI(t, fake.Reply("ok"))
	a.ran("c1", "hi")
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"project":"q1-plan"}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	a.onlyConversation("?project=q1-plan", "c1")
	if code, _ := a.do("PATCH", "/v1/conversations/c1", `{"project":"../x"}`); code != http.StatusBadRequest {
		t.Fatal("a bad project was taken")
	}
	if code, _ := a.do("PATCH", "/v1/conversations/c1", `{"project":""}`); code != http.StatusNoContent {
		t.Fatal("out of the project")
	}
	a.onlyConversation("?project=", "c1")
}

// While a run is waiting on a conversation, History answers its prior
// messages and the run's input without opening the locked session file.
func TestHistoryWhileRunWaiting(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var srv *Server
	ran := false
	p := approvalProfile(t, &srv, &ran, fake.Reply("first answer"), fake.Call("delete_file", `{}`), fake.Reply("done"))
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	srv = a.srv
	a.ran("chat-live", "hello")
	run := a.start(`{"profile":"default","conversation":"chat-live","input":"write it"}`)
	snap := a.until(run.ID, func(s Snapshot) bool { return s.State == Waiting })
	var h History
	a.json("GET", "/v1/conversations/chat-live/messages", http.StatusOK, &h)
	if h.Total != 3 || h.Messages[2].Text != "write it" {
		t.Fatalf("live history: %+v", h)
	}
	a.do("POST", "/v1/runs/"+run.ID+"/approvals/"+snap.Pending[0].ID, `{"allow":true}`)
	a.until(run.ID, func(s Snapshot) bool { return s.State == Completed })
}

// A message's image comes back as itself for the app to show, a PDF only
// as a download; one not there is a 404; while a run holds the
// conversation, from the run.
func TestRunAttachmentsBack(t *testing.T) {
	png := encodedPicture(t, 4, 4, true)
	wantPNG, _, err := picture.ForModel(png)
	if err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.4\nscan")
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("seen"))})}, Store: store})
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "c1", "input": "look", "attachments": []map[string]any{
		{"mime": "image/png", "data": png}, {"mime": "application/pdf", "data": pdf}}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	checkServed(t, a.attachmentAt(0), "image/png", "", string(wantPNG))
	checkServed(t, a.attachmentAt(1), "application/octet-stream", "attachment", string(pdf))
	for path, want := range map[string]int{
		"/v1/conversations/c1/messages/0/attachments/2":   http.StatusNotFound,
		"/v1/conversations/c1/messages/9/attachments/0":   http.StatusNotFound,
		"/v1/conversations/c1/messages/1/attachments/0":   http.StatusNotFound,
		"/v1/conversations/nope/messages/0/attachments/0": http.StatusNotFound,
		"/v1/conversations/c1/messages/x/attachments/0":   http.StatusBadRequest,
	} {
		if resp := a.raw("GET", path, "Authorization", "Bearer "+token); resp.StatusCode != want {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
}

// checkServed: resp is the file (data), as kind, never run here (nosniff,
// a sandbox), downloaded when disposition is "attachment".
func checkServed(t *testing.T, resp *http.Response, kind, disposition, data string) {
	t.Helper()
	h := resp.Header
	if resp.StatusCode != http.StatusOK || h.Get("Content-Type") != kind || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(h.Get("Content-Disposition"), disposition) ||
		h.Get("Cross-Origin-Resource-Policy") != "same-origin" || h.Get("Cache-Control") != "no-store" ||
		body2(resp) != data {
		t.Fatalf("%s: %d %v", kind, resp.StatusCode, h)
	}
}

// attachmentAt is the n-th attachment of c1's first message.
func (a *api) attachmentAt(n int) *http.Response {
	return a.raw("GET", "/v1/conversations/c1/messages/0/attachments/"+strconv.Itoa(n), "Authorization", "Bearer "+token)
}

func body2(resp *http.Response) string {
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return string(b)
}

// The profiles say whether their model reads images, when the host says
// (asked at each listing); left out when it does not.
func TestProfilesSayImages(t *testing.T) {
	reads := false
	eyes := profile(t, "eyes", agent.Config{Provider: fake.New()})
	eyes.Images = func() bool { return reads }
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()}), eyes}})
	var list []ProfileInfo
	a.json("GET", "/v1/profiles", http.StatusOK, &list)
	if list[0].Images != nil || list[1].Images == nil || *list[1].Images {
		t.Fatalf("%+v", list)
	}
	reads = true
	a.json("GET", "/v1/profiles", http.StatusOK, &list)
	if !*list[1].Images {
		t.Fatal("not asked anew")
	}
}

// 03/12: "again" sends a conversation's last message once more, as it was
// sent: without the context the agent added to it, which the new run adds
// afresh. The history keeps the first try. With an index that is not the
// last message's (a page left behind), it is refused; so with an input of
// its own, or no conversation.
func TestRunAgain(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	cfg := agent.Config{
		Provider: fake.New(fake.Reply("one"), fake.Reply("two")),
		Context: func(context.Context) ([]agent.ContextBlock, error) {
			n++
			return []agent.ContextBlock{{Name: "now", Text: "turn " + strconv.Itoa(n)}}, nil
		},
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", cfg)}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","input":"hi"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","again":2}`, http.StatusConflict) // not the last
	a.runBody(`{"profile":"default","conversation":"c1","again":0}`, http.StatusCreated)
	sess, err := store.Open(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	msgs := sess.Messages()
	_ = sess.Close()
	if len(msgs) != 4 || msgs[0].Text() != "hi" || msgs[2].Text() != "hi" {
		t.Fatalf("history %+v", msgs)
	}
	if ctxs := contextOf(msgs[2]); len(ctxs) != 1 || ctxs[0] != "turn 2" {
		t.Fatalf("the context sent again: %q", ctxs)
	}
	a.runBody(`{"profile":"default","conversation":"c1","again":2,"input":"other"}`, http.StatusBadRequest)
	a.runBody(`{"profile":"default","conversation":"none","again":0}`, http.StatusNotFound)
	a.runBody(`{"profile":"default","again":0}`, http.StatusBadRequest)
	a.runBody(`{"profile":"default","conversation":"c1","again":-1}`, http.StatusBadRequest)
}

// contextOf is the text of msg's context parts.
func contextOf(msg agent.Message) []string {
	var out []string
	for _, p := range msg.Parts {
		if p.Type == agent.PartContext {
			out = append(out, p.Text)
		}
	}
	return out
}

// 03/12: a search the model ran by itself is in the history, and in its
// model event while the run goes: what it searched and the pages found.
func TestHistoryAndEventSay(t *testing.T) {
	search := agent.SearchPart("neon", []agent.Page{{Title: "N", URL: "https://a.example/n"}})
	m := agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{search, {Type: agent.PartText, Text: "ok"}}}
	h := historyMessage(1, m)
	w := wire(agent.Event{Kind: agent.EventModel, Searches: []agent.Part{search}})
	for _, got := range [][]wireSearch{h.Searches, w.Searches} {
		if len(got) != 1 || got[0].Query != "neon" || got[0].Found[0].URL != "https://a.example/n" {
			t.Fatalf("%+v", got)
		}
	}
	if h.Text != "ok" {
		t.Fatalf("%q", h.Text)
	}
}

// The memories recalled for a turn go to the app with its message and on
// the recalled event, ID and text (05/12): the chat shows them.
func TestRecalledGoesToTheApp(t *testing.T) {
	block := "<memories>\nheader\n" + `{"id":"a1","text":"mai di venerdì"}` + "\n</memories>"
	m := agent.UserMessage("venerdì?", agent.Part{Type: agent.PartContext, Source: agent.ContextMemory, Text: block})
	want := []wireMemory{{ID: "a1", Text: "mai di venerdì"}}
	if h := historyMessage(0, m); len(h.Recalled) != 1 || h.Recalled[0] != want[0] || h.Text != "venerdì?" {
		t.Fatalf("history %+v", h)
	}
	w := wire(agent.Event{Kind: agent.EventRecalled, Memories: []agent.MemoryRecord{{ID: "a1", Content: "mai di venerdì"}}})
	if len(w.Recalled) != 1 || w.Recalled[0] != want[0] {
		t.Fatalf("event %+v", w)
	}
}

// trips is a store of three chats, chat-3 the latest.
func trips(t *testing.T) *api {
	t.Helper()
	a := storedAPI(t, fake.Reply("a"), fake.Reply("b"), fake.Reply("c"))
	a.ran("chat-1", "Plan the trip")
	a.ran("chat-2", "Budget for the trip")
	a.ran("chat-3", "Reset a password")
	return a
}

// listed is the list at path: X-Total-Count and the ids, in order.
func (a *api) listed(path string) (string, string) {
	a.t.Helper()
	resp := a.raw("GET", path, "Authorization", "Bearer "+token)
	var list []ConversationInfo
	_ = json.NewDecoder(resp.Body).Decode(&list)
	_ = resp.Body.Close()
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	return resp.Header.Get("X-Total-Count"), strings.Join(ids, ",")
}

// The list is searched by title, case ignored, and read in pages; the
// count before the page is in X-Total-Count.
func TestConversationsSearchedAndPaged(t *testing.T) {
	a := trips(t)
	for path, want := range map[string]string{
		"?q=TRIP":                             "2 chat-2,chat-1",
		"?q=trip+bùdget":                      "1 chat-2", // every word, any order, accents aside
		"?offset=1&limit=1":                   "3 chat-2",
		"?offset=1":                           "3 chat-2,chat-1",
		"?offset=9&limit=5":                   "3 ",
		"?offset=9223372036854775807&limit=1": "3 ", // offset+limit would overflow
	} {
		if total, ids := a.listed("/v1/conversations" + path); total+" "+ids != want {
			t.Fatalf("%s: %s %s, want %s", path, total, ids, want)
		}
	}
	for _, bad := range []string{"limit=0", "limit=201", "offset=-1", "limit=x"} {
		if code, _ := a.do("GET", "/v1/conversations?"+bad, ""); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, code)
		}
	}
}

// The sidebar's reads: the pinned, the latest others, and one chat alone.
func TestConversationsPinnedAndOne(t *testing.T) {
	a := trips(t)
	if code, out := a.do("PATCH", "/v1/conversations/chat-1", `{"pinned":true}`); code != http.StatusNoContent {
		t.Fatalf("pin %d %s", code, out)
	}
	if _, ids := a.listed("/v1/conversations?pinned=false&limit=1"); ids != "chat-3" {
		t.Fatalf("the latest unpinned: %s", ids)
	}
	if _, ids := a.listed("/v1/conversations?pinned=true"); ids != "chat-1" {
		t.Fatalf("the pinned: %s", ids)
	}
	var one ConversationInfo
	a.json("GET", "/v1/conversations/chat-2", http.StatusOK, &one)
	if one.Title != "Budget for the trip" {
		t.Fatalf("one %+v", one)
	}
	a.json("GET", "/v1/conversations/nope", http.StatusNotFound, nil)
}

// A chat keeps the thinking level chosen for it, auto among them; a level
// that is not one is refused, and "" gives it back to its agent.
func TestConversationThinking(t *testing.T) {
	a := trips(t)
	for _, c := range []struct {
		body, want string
		code       int
	}{
		{`{"thinking":"high"}`, "high", http.StatusNoContent},
		{`{"thinking":"auto"}`, "auto", http.StatusNoContent},
		{`{"thinking":"huge"}`, "auto", http.StatusBadRequest},
		{`{"thinking":""}`, "", http.StatusNoContent},
	} {
		if code, out := a.do("PATCH", "/v1/conversations/chat-1", c.body); code != c.code {
			t.Fatalf("%s: %d %s", c.body, code, out)
		}
		var one ConversationInfo
		a.json("GET", "/v1/conversations/chat-1", http.StatusOK, &one)
		if one.Thinking != c.want {
			t.Fatalf("%s: %q", c.body, one.Thinking)
		}
	}
}

// A chat's memory turned off is kept with it (16/12): asked with its first
// message or later, its next runs have none (MemoryOf), the list says it,
// "" gives it back; anything else is refused.
func TestConversationMemory(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		seen = append(seen, MemoryOf(ctx))
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","memory":"off","input":"hi"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","input":"again"}`, http.StatusCreated)
	if got := first(t, a.conversations(), "c1", false); got.Memory != agent.MemoryOff {
		t.Fatalf("listed %+v", got)
	}
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"memory":""}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	a.runBody(`{"profile":"default","conversation":"c1","input":"remember"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c2","input":"another"}`, http.StatusCreated)
	if code, out := a.do("PATCH", "/v1/conversations/c2", `{"memory":"off"}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	a.runBody(`{"profile":"default","conversation":"c2","input":"forget"}`, http.StatusCreated)
	if strings.Join(seen, ",") != "off,off,,,off" {
		t.Fatalf("MemoryOf %q", seen)
	}
	a.runBody(`{"profile":"default","conversation":"c3","memory":"on","input":"x"}`, http.StatusBadRequest)
	if code, _ := a.do("PATCH", "/v1/conversations/c1", `{"memory":"later"}`); code != http.StatusBadRequest {
		t.Fatalf("a memory that is not one changed: %d", code)
	}
}

// A chat taken off the sidebar (16/12) says when, in the list; pinned
// again it is back, and taking it off unpins it: never both.
func TestConversationHidden(t *testing.T) {
	a := storedAPI(t, fake.Reply("a"))
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	a.srv.now = func() time.Time { return at }
	a.ran("c1", "hi")
	a.pin("c1", true)
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"hidden":true}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	if got := first(t, a.conversations(), "c1", false); !got.Hidden.Equal(at) || got.Pinned {
		t.Fatalf("hidden: %+v", got)
	}
	a.pin("c1", true)
	if got := first(t, a.conversations(), "c1", true); !got.Hidden.IsZero() {
		t.Fatalf("pinned again: %+v", got)
	}
	a.do("PATCH", "/v1/conversations/c1", `{"hidden":true}`)
	a.do("PATCH", "/v1/conversations/c1", `{"hidden":false}`)
	if got := first(t, a.conversations(), "c1", false); !got.Hidden.IsZero() {
		t.Fatalf("shown again: %+v", got)
	}
}

// A chat opened (21/12) says when, in the list, and its own updated
// stays: opening is no work done in it; "opened":false changes nothing.
func TestConversationOpened(t *testing.T) {
	a := storedAPI(t, fake.Reply("a"))
	a.ran("c1", "hi")
	updated := first(t, a.conversations(), "c1", false).Updated
	at := time.Now().Add(time.Hour)
	a.srv.now = func() time.Time { return at }
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"opened":true}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	if got := first(t, a.conversations(), "c1", false); !got.Opened.Equal(at) || !got.Updated.Equal(updated) {
		t.Fatalf("opened: %+v (updated was %v)", got, updated)
	}
	if code, _ := a.do("PATCH", "/v1/conversations/c1", `{"opened":false}`); code != http.StatusBadRequest {
		t.Fatalf("nothing changed taken: %d", code)
	}
	if code, _ := a.do("PATCH", "/v1/conversations/nonexistent", `{"opened":true}`); code != http.StatusNotFound {
		t.Fatalf("nonexistent opened: %d", code)
	}
	later := at.Add(time.Minute)
	a.srv.now = func() time.Time { return later }
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"hidden":true,"opened":true}`); code != http.StatusNoContent {
		t.Fatalf("hidden+opened: %d %s", code, out)
	}
	if got := first(t, a.conversations(), "c1", false); !got.Hidden.Equal(later) || got.Opened.After(got.Hidden) {
		t.Fatalf("hidden+opened unhid the chat: %+v", got)
	}
}

// The models of a new conversation's generations are kept with it, as its
// model: the next runs get them (MediaOf), an empty map too, PATCH sets
// one kind ("" gives it back to the host) and leaves the others, the list
// says them. What a message asks to make is that run's (WorkOf) and goes
// with the message: the history says it. A kind or a work that is not one
// is refused.
func TestConversationMediaAndWork(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		seen = append(seen, MediaOf(ctx)["image"]+"|"+MediaOf(ctx)["video"]+"|"+WorkOf(ctx))
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","media":{"image":"google:nano","video":"google:veo"},"work":"web","input":"hi"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","media":{},"input":"again"}`, http.StatusCreated)
	if code, out := a.do("PATCH", "/v1/conversations/c1", `{"media":{"video":"minimax:h3","image":""}}`); code != http.StatusNoContent {
		t.Fatalf("%d %s", code, out)
	}
	a.runBody(`{"profile":"default","conversation":"c1","work":"animation","input":"cheaper"}`, http.StatusCreated)
	if got := first(t, a.conversations(), "c1", false); !reflect.DeepEqual(got.Media, map[string]string{"video": "minimax:h3"}) {
		t.Fatalf("listed %+v", got)
	}
	historyWorks(t, a, "c1", "web,,animation")
	a.runBody(`{"profile":"default","conversation":"c1","again":4,"input":""}`, http.StatusCreated) // the last message once more, as kept
	historyWorks(t, a, "c1", "web,,animation,animation")
	a.runBody(`{"profile":"default","conversation":"c1","again":6,"work":"web"}`, http.StatusBadRequest) // as it was, or nothing
	a.runBody(`{"profile":"default","conversation":"c2","input":"a new chat"}`, http.StatusCreated)
	for _, body := range []string{`{"profile":"default","media":{"music":"x:y"},"input":"x"}`, `{"profile":"default","media":{"image":"Bad"},"input":"x"}`, `{"profile":"default","work":"novel","input":"x"}`, `{"profile":"default","work":"video","input":"x"}`} {
		a.runBody(body, http.StatusBadRequest)
	}
	for _, body := range []string{`{"media":{"music":""}}`, `{"media":{"image":"x\u001b"}}`} {
		if code, _ := a.do("PATCH", "/v1/conversations/c1", body); code != http.StatusBadRequest {
			t.Fatalf("%s changed: %d", body, code)
		}
	}
	if strings.Join(seen, ",") != "google:nano|google:veo|web,google:nano|google:veo|,|minimax:h3|animation,|minimax:h3|animation,||" {
		t.Fatalf("MediaOf, WorkOf %q", seen)
	}
}

// A message's mentions (the chat's @, 15/12) are kept with it and given
// back as they were sent, the message sent again keeps them; bad ones
// are refused.
func TestConversationMentions(t *testing.T) {
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := Profile{Name: "default", New: func(ctx context.Context) (Instance, error) {
		a, err := agent.New(agent.Config{Provider: fake.New(fake.Reply("ok"))})
		return Instance{Agent: a}, err
	}}
	a := newAPI(t, Config{Profiles: []Profile{p}, Store: store})
	a.runBody(`{"profile":"default","conversation":"c1","input":"none here"}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","input":"look at @Logo è and @src/a.go","mentions":[{"text":"@Logo è","kind":"gallery","name":"Logo è.png"},{"text":"@src/a.go","kind":"file","name":"src/a.go"}]}`, http.StatusCreated)
	a.runBody(`{"profile":"default","conversation":"c1","again":2}`, http.StatusCreated)
	var history struct{ Messages []HistoryMessage }
	a.json("GET", "/v1/conversations/c1/messages", http.StatusOK, &history)
	var got []string
	for _, m := range history.Messages {
		if m.Role != agent.RoleUser {
			continue
		}
		if m.Text != "look at @Logo è and @src/a.go" && m.Text != "none here" {
			t.Fatalf("the text changed: %q", m.Text)
		}
		b, _ := json.Marshal(m.Mentions)
		got = append(got, string(b))
	}
	m := `[{"text":"@Logo è","kind":"gallery","name":"Logo è.png"},{"text":"@src/a.go","kind":"file","name":"src/a.go"}]`
	want := "null|" + m + "|" + m
	if strings.Join(got, "|") != want {
		t.Fatalf("got %s", strings.Join(got, "|"))
	}
	for _, bad := range []string{
		`[{"text":"@Logo","kind":"gallery"}]`,                                      // not in the text
		`[{"text":"Logo","kind":"gallery"}]`,                                       // no @
		`[{"text":"@x","kind":"chat"}]`,                                            // no such kind
		`[{"text":"@x\u001b","kind":"file"}]`,                                      // a control
		`[{"text":"@x","kind":"file","name":"` + strings.Repeat("a", 1025) + `"}]`, // too long
	} {
		a.runBody(`{"profile":"default","conversation":"c2","input":"@x here","mentions":`+bad+`}`, http.StatusBadRequest)
	}
	a.runBody(`{"profile":"default","conversation":"c1","again":4,"mentions":[{"text":"@x","kind":"file"}]}`, http.StatusBadRequest)
}

// historyWorks: the user's messages of conversation, in its history, say
// they asked to make want (comma-separated, "" for nothing).
func historyWorks(t *testing.T, a *api, conversation, want string) {
	t.Helper()
	var history struct{ Messages []HistoryMessage }
	a.json("GET", "/v1/conversations/"+conversation+"/messages", http.StatusOK, &history)
	var works []string
	for _, m := range history.Messages {
		if m.Role == agent.RoleUser {
			works = append(works, m.Work)
		}
	}
	if got := strings.Join(works, ","); got != want {
		t.Fatalf("the history says %q", got)
	}
}

// webmVoice is the start of a WebM, as a browser records a voice: taken
// for a video by its bytes, never a sound sent (its tracks are not read).
var webmVoice = append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm'}, make([]byte, 32)...)

// A sound sent over HTTP, labelled as browsers do, is a PartAudio, titles the conversation "Audio",
// and downloads with its format's extension.
func TestAudioAttachmentOverHTTP(t *testing.T) {
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 32)...)
	model := fake.New(fake.Reply("heard"))
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store})
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "cv1", "attachments": []map[string]any{
		{"mime": "audio/MP3", "data": mp3}}}) // as a browser may label it
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	reqs := model.Requests()
	if len(reqs) != 1 || len(reqs[0].Messages[0].Parts) != 1 || reqs[0].Messages[0].Parts[0].Type != agent.PartAudio {
		t.Fatalf("expected PartAudio, got %+v", reqs)
	}
	if got := first(t, a.conversations(), "cv1", false); got.Title != "Audio" {
		t.Fatalf("title %q, want Audio", got.Title)
	}
	resp := a.raw("GET", "/v1/conversations/cv1/messages/0/attachments/0", "Authorization", "Bearer "+token)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment-0.mp3") {
		t.Fatalf("download status=%d disposition=%q", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
}

// A kind there is no more (a site, an email: "web" since 24/12) is no label
// in the chats that had it.
func TestAWorkKindGoneIsNoLabel(t *testing.T) {
	for _, kind := range []string{"website", "email", "novel"} {
		if got := workOf([]agent.Part{{Type: agent.PartContext, Source: askedWork, Text: workSaid + kind + "."}}); got != "" {
			t.Errorf("%s: %q", kind, got)
		}
	}
	if got := workOf(withWork(agent.UserText("x"), "web").Parts); got != "web" {
		t.Errorf("web: %q", got)
	}
}

// The app's search asks both the archived chats and the others: the
// archived come last, whatever changed last.
func TestConversationsArchivedOrNot(t *testing.T) {
	a := trips(t)
	if code, body := a.do("POST", "/v1/conversations/batch", `{"action":"archive","ids":["chat-3"]}`); code != http.StatusOK {
		t.Fatalf("archive: %d %s", code, body)
	}
	for path, want := range map[string]string{
		"":                               "2 chat-2,chat-1",
		"?archived=true":                 "1 chat-3",
		"?archived=any":                  "3 chat-2,chat-1,chat-3",
		"?archived=any&limit=2":          "3 chat-2,chat-1",
		"?archived=any&q=password":       "1 chat-3",
		"?archived=any&offset=2&limit=2": "3 chat-3",
	} {
		if total, ids := a.listed("/v1/conversations" + path); total+" "+ids != want {
			t.Errorf("%s: %s %s, want %s", path, total, ids, want)
		}
	}
}

// Calls asked for together go to the app at once, before those that wait
// start (28/12: the images' places); one alone starts by itself.
func TestCallsAskedTogetherGoToTheApp(t *testing.T) {
	calls := []agent.ToolCall{{ID: "a", Name: "x", Input: []byte(`{"n":1}`)}, {ID: "b", Name: "x", Input: []byte(`{`)}}
	w := wire(agent.Event{Kind: agent.EventModel, Calls: calls})
	if len(w.Calls) != 2 || w.Calls[0].ID != "a" || string(w.Calls[0].Input) != `{"n":1}` {
		t.Fatalf("%+v", w.Calls)
	}
	if _, err := json.Marshal(w); err != nil {
		t.Fatal(err)
	}
	// a file's text is not told twice
	calls[1].Input = []byte(`"` + strings.Repeat("x", maxWaitingInput) + `"`)
	if w := wire(agent.Event{Kind: agent.EventModel, Calls: calls}); w.Calls[0].Input == nil || w.Calls[1].Input != nil {
		t.Fatal("inputs")
	}
	if w := wire(agent.Event{Kind: agent.EventModel, Calls: calls[:1]}); w.Calls != nil {
		t.Fatalf("%+v", w.Calls)
	}
}
