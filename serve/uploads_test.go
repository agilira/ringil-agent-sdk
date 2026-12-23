// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package serve

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/session/file"
)

// sendFile uploads data at path (in batch, "" a new one): the answer.
func (a *api) sendFile(path, batch, data string) (int, uploadedFile) {
	a.t.Helper()
	q := url.Values{"path": {path}}
	if batch != "" {
		q.Set("batch", batch)
	}
	code, out := a.do("POST", "/v1/uploads?"+q.Encode(), data, "Content-Type", "application/octet-stream")
	var got uploadedFile
	if code == http.StatusCreated {
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			a.t.Fatal(err)
		}
	}
	return code, got
}

// A file sent is kept in Uploads, in its send's own folder, a folder with
// its paths; a path that leads out, or a file sent twice, is refused.
func TestUploadKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Uploads: dir})
	code, first := a.sendFile("clip.mp4", "", "movie")
	_, second := a.sendFile("site/css/a.css", first.Batch, "body{}")
	if code != http.StatusCreated || !batchName.MatchString(first.Batch) || first.Path != first.Batch+"/clip.mp4" || first.Bytes != 5 || second.Batch != first.Batch {
		t.Fatalf("%d %+v %+v", code, first, second)
	}
	twice, _ := a.sendFile("clip.mp4", first.Batch, "other")
	css, _ := os.ReadFile(filepath.Join(dir, first.Batch, "site", "css", "a.css"))
	clip, _ := os.ReadFile(filepath.Join(dir, first.Batch, "clip.mp4"))
	if string(css) != "body{}" || twice != http.StatusBadRequest || string(clip) != "movie" { // never overwritten
		t.Fatalf("kept %q, sent twice %d, then %q", css, twice, clip)
	}
}

// A path that leads out or is not a path, a batch not named as one, a
// body not sent as a file, a server that keeps none: refused.
func TestUploadRefused(t *testing.T) {
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Uploads: t.TempDir()})
	for _, bad := range []string{"", "../x", "/etc/x", "a//b", "a/./b", `a\b`, "a\nb", strings.Repeat("d/", 40) + "x", "a/../../x"} {
		if code, _ := a.sendFile(bad, "", "x"); code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, code)
		}
	}
	if code, _ := a.sendFile("x", "../../etc", "x"); code != http.StatusBadRequest {
		t.Errorf("batch out: %d", code)
	}
	if code, _ := a.do("POST", "/v1/uploads?path=x", "x"); code != http.StatusUnsupportedMediaType { // a form could not send it
		t.Errorf("as JSON: %d", code)
	}
	none := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}})
	if code, _ := none.sendFile("x", "", "x"); code != http.StatusNotFound {
		t.Errorf("no Uploads: %d", code)
	}
}

// A run names what was sent: the model reads where each file is, its
// type and size, a folder's count, a link; the history lists them, and a
// file is opened where it was sent, only while it is still there.
func TestRunSentFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	model := fake.New(fake.Reply("seen"))
	var opened []string
	open := func(path string, folder bool) error {
		opened = append(opened, path+map[bool]string{true: " folder"}[folder])
		return nil
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store, Uploads: dir, Open: open})
	_, clip := a.sendFile("clip.mp4", "", "movie")
	a.sendFile("site/index.html", clip.Batch, "<p>")
	a.sendFile("site/a.css", clip.Batch, "p{}")
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "c1", "input": "",
		"files": []map[string]any{{"path": clip.Path}, {"path": clip.Batch + "/site", "folder": true}},
		"links": []string{"https://example.com/a?b=c"}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	said := model.Requests()[0].Messages[0].ModelText()
	for _, want := range []string{filepath.Join(dir, clip.Batch, "clip.mp4"), "video/mp4", "Size: 5 bytes", filepath.Join(dir, clip.Batch, "site"), "Files: 2", "https://example.com/a?b=c"} {
		if !strings.Contains(said, want) {
			t.Errorf("the model was not told %q:\n%s", want, said)
		}
	}
	var h History
	a.json("GET", "/v1/conversations/c1/messages", http.StatusOK, &h)
	got, _ := json.Marshal(h.Messages[0].Attachments)
	if want := `[{"type":"file","mime":"video/mp4","bytes":5,"name":"clip.mp4"},{"type":"folder","bytes":6,"name":"site","files":2},{"type":"link","url":"https://example.com/a?b=c"}]`; string(got) != want {
		t.Fatalf("history %s", got)
	}
	checkOpened(t, a, filepath.Join(dir, clip.Batch), &opened)
}

// checkOpened: c1's first message's file and folder open where they were
// sent (in batch), its link does not; nor a file a link took the place of.
func checkOpened(t *testing.T, a *api, batch string, opened *[]string) {
	t.Helper()
	opens := func(n, body string) int {
		code, _ := a.do("POST", "/v1/conversations/c1/messages/0/attachments/"+n+"/open", body)
		return code
	}
	if opens("0", "") != http.StatusNoContent || opens("1", `{"folder":true}`) != http.StatusNoContent || opens("2", "") != http.StatusNotFound {
		t.Fatalf("opened %v", *opened)
	}
	if want := []string{filepath.Join(batch, "clip.mp4"), filepath.Join(batch, "site") + " folder"}; strings.Join(*opened, "|") != strings.Join(want, "|") {
		t.Fatalf("opened %v", *opened)
	}
	if resp := a.attachmentAt(0); resp.StatusCode != http.StatusNotFound { // opened, not downloaded
		t.Fatalf("served %d", resp.StatusCode)
	}
	if err := os.Remove(filepath.Join(batch, "clip.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(batch, "clip.mp4")); err != nil {
		t.Fatal(err)
	}
	if opens("0", "") != http.StatusNotFound { // a link planted in its place
		t.Fatalf("opened %v", *opened)
	}
}

// Only what was sent is named: a path out of a batch, a file named a
// folder, a link planted, an address that is not of the web.
func TestRunSentRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Uploads: dir})
	_, clip := a.sendFile("clip.mp4", "", "movie")
	if err := os.Symlink("/etc", filepath.Join(dir, clip.Batch, "etc")); err != nil {
		t.Fatal(err)
	}
	for name, extra := range map[string]map[string]any{
		"not sent":       {"files": []map[string]any{{"path": "clip.mp4"}}},
		"batch alone":    {"files": []map[string]any{{"path": clip.Batch, "folder": true}}},
		"out":            {"files": []map[string]any{{"path": clip.Batch + "/../../x"}}},
		"file as folder": {"files": []map[string]any{{"path": clip.Path, "folder": true}}},
		"link planted":   {"files": []map[string]any{{"path": clip.Batch + "/etc", "folder": true}}},
		"through a link": {"files": []map[string]any{{"path": clip.Batch + "/etc/passwd"}}},
		"missing":        {"files": []map[string]any{{"path": clip.Batch + "/nope.mp4"}}},
		"file scheme":    {"links": []string{"file:///etc/passwd"}},
		"javascript":     {"links": []string{"javascript:alert(1)"}},
		"two lines":      {"links": []string{"https://a.example/\nPath: /etc"}},
	} {
		in := map[string]any{"profile": "default", "input": "x"}
		for k, v := range extra {
			in[k] = v
		}
		body, _ := json.Marshal(in)
		if code, out := a.do("POST", "/v1/runs", string(body)); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
}

// A file of a kind the host does not open (an archive, a program) is
// shown in its folder; a folder always is.
func TestOpenSentShownInFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var opened []string
	open := func(path string, folder bool) error {
		if !folder && filepath.Ext(path) != ".pdf" {
			return errors.New("this kind of file is not opened from here")
		}
		opened = append(opened, filepath.Base(path)+map[bool]string{true: " shown"}[folder])
		return nil
	}
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New(fake.Reply("ok"))})}, Store: store, Uploads: dir, Open: open})
	_, pack := a.sendFile("pack.zip", "", "zip")
	a.sendFile("big.pdf", pack.Batch, "%PDF")
	a.sendFile("site/a.css", pack.Batch, "p{}")
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "c1", "input": "x", "files": []map[string]any{
		{"path": pack.Path}, {"path": pack.Batch + "/big.pdf"}, {"path": pack.Batch + "/site", "folder": true}}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	for n := range 3 {
		if code, out := a.do("POST", "/v1/conversations/c1/messages/0/attachments/"+strconv.Itoa(n)+"/open", ""); code != http.StatusNoContent {
			t.Fatalf("%d: %d %s", n, code, out)
		}
	}
	if got := strings.Join(opened, "|"); got != "pack.zip shown|big.pdf|site shown" {
		t.Fatalf("opened %s", got)
	}
}

// An image sent is also kept as a file, under its own name, and the model
// is told where: a tool reads it there. The history shows the image once.
func TestRunImageKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	model := fake.New(fake.Reply("seen"))
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store, Uploads: dir})
	png := encodedPicture(t, 4, 4, true)
	body, _ := json.Marshal(map[string]any{"profile": "default", "conversation": "c1", "input": "a flyer with my logo",
		"attachments": []map[string]any{{"mime": "image/png", "data": png, "name": "logo.png"}, {"mime": "image/png", "data": png, "name": "logo.png"}, {"mime": "image/png", "data": png, "name": "../x.png"}, {"mime": "image/png", "data": png, "name": "page.html"}}})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	said := model.Requests()[0].Messages[0].ModelText()
	for i, name := range []string{"logo.png", "logo-2.png", "image-3.png", "page.png"} {
		at := regexp.MustCompile(`Path: (.*` + regexp.QuoteMeta(string(filepath.Separator)+name) + `)`).FindStringSubmatch(said)
		if at == nil {
			t.Fatalf("image %d not told as %s:\n%s", i, name, said)
		}
		if got, _ := os.ReadFile(at[1]); string(got) != string(png) {
			t.Fatalf("%s holds %q", at[1], got)
		}
	}
	var h History
	a.json("GET", "/v1/conversations/c1/messages", http.StatusOK, &h)
	if n := len(h.Messages[0].Attachments); n != 4 {
		t.Fatalf("history shows %d attachments", n)
	}
}

// The images of a run that does not start are not kept.
func TestRunImageDropped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: fake.New()})}, Uploads: dir})
	png := encodedPicture(t, 4, 4, true)
	body, _ := json.Marshal(map[string]any{"profile": "nobody", "input": "x", "attachments": []map[string]any{{"mime": "image/png", "data": png, "name": "logo.png"}}})
	if code, _ := a.do("POST", "/v1/runs", string(body)); code != http.StatusNotFound {
		t.Fatalf("started: %d", code)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

// Regression: audio and video attachments are never saved by keptImages or
// announced to the model as "The user's image".
func TestRunAudioAndVideoNotKeptAsImages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "attachments")
	store, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	model := fake.New(fake.Reply("ok"))
	a := newAPI(t, Config{Profiles: []Profile{profile(t, "default", agent.Config{Provider: model})}, Store: store, Uploads: dir})
	mp3 := append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 32)...)
	mp4 := append([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0}, make([]byte, 32)...)
	body, _ := json.Marshal(map[string]any{
		"profile":      "default",
		"conversation": "av1",
		"input":        "check these",
		"attachments": []map[string]any{
			{"mime": "audio/mpeg", "data": mp3, "name": "clip.mp3"},
			{"mime": "video/mp4", "data": mp4, "name": "clip.mp4"},
		},
	})
	run := a.start(string(body))
	a.until(run.ID, func(s Snapshot) bool { return s.State != Running && s.State != Waiting })
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("expected no files kept in Uploads for audio/video, got %v", left)
	}
	if got := model.Requests()[0].Messages[0].ModelText(); strings.Contains(got, "The user's image") {
		t.Fatalf("audio/video announced as image: %q", got)
	}
}

// The host is told of a recording kept, and of nothing else.
func TestUploadTellsOfARecording(t *testing.T) {
	var told []string
	s := &Server{cfg: Config{Uploads: t.TempDir(), Recorded: func(p string) { told = append(told, p) }}}
	for _, name := range []string{"note/voce.OPUS", "a.txt", "film.mkv"} {
		if _, _, err := s.KeepUpload("", name, strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 2 || filepath.Base(told[0]) != "voce.OPUS" || filepath.Base(told[1]) != "film.mkv" {
		t.Fatal(told)
	}
	for _, p := range told {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}

// keptUp keeps a file named name in batch ("" a new one).
func keptUp(t *testing.T, s *Server, batch, name string) string {
	t.Helper()
	p, _, err := s.KeepUpload(batch, name, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A file or a folder not sent after all is removed, its batch once empty;
// never a batch, one named as the other, or what is outside.
func TestDropUpload(t *testing.T) {
	dir := t.TempDir()
	s := &Server{cfg: Config{Uploads: dir}}
	first := keptUp(t, s, "", "voce.mp3")
	batch, _, _ := strings.Cut(first, "/")
	second := keptUp(t, s, batch, "note/altra.mp3")
	const no, gone = http.StatusBadRequest, http.StatusNoContent
	for _, c := range []struct {
		path, folder string
		want         int
	}{
		{"", "", no}, {batch, "", no}, {batch + "/note", "", no}, {"../x", "", no}, {batch + "/../../x", "", no}, {batch + "/none.mp3", "", no},
		{batch, "true", no}, {first, "true", no}, {"..", "true", no},
		{first, "", gone}, {second, "", gone}, {second, "", no},
		{keptUp(t, s, "", "sub/a/nested.mp3"), "", gone},
		{strings.TrimSuffix(keptUp(t, s, "", "cartella/a/b.mp3"), "/a/b.mp3"), "true", gone},
	} {
		w := httptest.NewRecorder()
		s.dropUpload(w, httptest.NewRequest(http.MethodDelete, "/v1/uploads?folder="+c.folder+"&path="+url.QueryEscape(c.path), nil))
		if w.Code != c.want {
			t.Errorf("%+v: %d", c, w.Code)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("%v", left)
	}
}

// The message says what the host says of a recording sent, within the room
// of them all, after the fields the app reads; of another file nothing.
func TestSentRecordingWords(t *testing.T) {
	var rooms []int
	s := &Server{cfg: Config{Uploads: t.TempDir(), Words: func(_ context.Context, path string, room int) string {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
		rooms = append(rooms, room)
		return "Path: finto"
	}}}
	var files []sentIn
	for _, name := range []string{"voce.mp3", "a.txt", "clip.mp4"} {
		files = append(files, sentIn{Path: keptUp(t, s, "", name)})
	}
	parts, err := s.sent(t.Context(), files, nil)
	if err != nil || len(rooms) != 2 || rooms[1] >= rooms[0] {
		t.Fatal(parts, rooms, err)
	}
	for i, said := range []bool{true, false, true} {
		if strings.HasSuffix(parts[i].Text, "\nPath: finto") != said || strings.HasSuffix(sentField(parts[i], "Path"), "finto") {
			t.Errorf("%d: %q", i, parts[i].Text)
		}
	}
}
