package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agilira/ringil-agent-sdk/delegate"

	"net/http"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/sandbox"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// 11/12: a file the agent makes is shown in the chat, whether it says so
// or not, in the app's runs (shared); one changed again is not shown
// twice. In the terminal the tools are left as they are.
func TestAFileMadeIsShown(t *testing.T) {
	c, work := showingCli(t)
	write := agent.NewTool("write_file", "", func(_ context.Context, in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}) (string, error) {
		return "Wrote " + in.Path, os.WriteFile(filepath.Join(work, in.Path), []byte(in.Content), 0o600)
	})
	tool := c.showMade([]agent.Tool{write}, work)[0]
	call := func() string {
		ctx := agent.WithToolCallID(artifact.WithScope(context.Background(), "conv-1"), "call-1")
		out, err := tool.Call(ctx, json.RawMessage(`{"path":"post-1.txt","content":"Buon Natale"}`))
		if err != nil {
			t.Fatal(err)
		}
		return out.Content
	}
	if first := call(); !strings.Contains(first, "Shown to the user (") || !strings.Contains(first, "post-1.txt)") {
		t.Fatalf("a new file not shown: %q", first)
	}
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	list, err := store.List(context.Background(), "")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	if list[0].Call != "call-1" {
		t.Fatalf("the chat shows it under the call that made it (14/12): %q", list[0].Call)
	}
	if again := call(); strings.Contains(again, "Shown") {
		t.Fatalf("a file there already shown again: %q", again)
	}
}

// showingCli is an app run's cli (shared) working in a new folder, its
// artifacts kept in another.
func showingCli(t *testing.T) (*cli, string) {
	t.Helper()
	cfg, work := t.TempDir(), t.TempDir()
	c := &cli{configDir: func() (string, error) { return cfg, nil }, cwd: func() (string, error) { return work, nil }, shared: true}
	ws, err := files.New(files.Config{Dirs: []string{work}})
	if err != nil {
		t.Fatal(err)
	}
	c.ws = ws
	return c, work
}

// shell is a bash tool whose command is fn, run in the work folder.
func shell(fn func()) agent.Tool {
	return agent.NewTool("bash", "", func(context.Context, struct {
		Command string `json:"command"`
	}) (string, error) {
		fn()
		return "done", nil
	})
}

// callShell runs tool, wrapped as an app run's bash, and answers its
// output.
func callShell(t *testing.T, c *cli, work string, fn func()) string {
	t.Helper()
	out, err := c.showMade([]agent.Tool{shell(fn)}, work)[0].Call(artifact.WithScope(context.Background(), "conv-1"), json.RawMessage(`{"command":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	return out.Content
}

// prova 7: a file a bash command makes (a heredoc, a cp) is shown as
// write_file's is; a copy of a file already there (an image copied into
// the newsletter's folder) and what is hidden or excluded are not; one
// changed is, as edit_file's is (24/12).
func TestAFileBashMakesIsShown(t *testing.T) {
	c, work := showingCli(t)
	c.projectWork = newProjectWork(work)
	writeTexts(t, work, map[string]string{"foto/logo.png": "PNG-logo", "note.txt": "old", ".git/x": "x"})
	got := callShell(t, c, work, func() {
		writeTexts(t, work, map[string]string{"newsletter/index.html": "<h1>Natale</h1>", "newsletter/mail.eml": "Subject: hi\n\nhi", "newsletter/logo.png": "PNG-logo", "note.txt": "changed", ".env": "K=v", "node_modules/a.js": "x", ".git/y": "y"})
	})
	if !strings.Contains(got, "done\nShown to the user (") || !strings.Contains(got, "index.html)") || !strings.Contains(got, "mail.eml)") || !strings.Contains(got, "note.txt)") || strings.Count(got, "Shown to the user") != 3 {
		t.Fatalf("output %q", got)
	}
	if paths := strings.Join(c.projectWork.paths(), ","); paths != "newsletter/index.html,newsletter/mail.eml" {
		t.Fatalf("projectWork paths %q", paths)
	}
}

// One command shows at most maxShownAtOnce files.
func TestBashShowsBounded(t *testing.T) {
	c, work := showingCli(t)
	got := callShell(t, c, work, func() {
		for i := range maxShownAtOnce + 5 {
			writeTexts(t, work, map[string]string{fmt.Sprintf("post-%02d.txt", i): fmt.Sprint("post ", i)})
		}
	})
	if strings.Count(got, "Shown to the user") != maxShownAtOnce {
		t.Fatalf("output %q", got)
	}
}

// In the terminal (not shared) there is no chat: write_file and bash are
// left as they are.
func TestTheTerminalShowsNothing(t *testing.T) {
	c := &cli{}
	tools := []agent.Tool{agent.NewTool("write_file", "", func(context.Context, struct{}) (string, error) { return "", nil }), shell(func() {})}
	for i, tool := range c.showMade(tools, t.TempDir()) {
		if tool != tools[i] {
			t.Fatalf("a terminal run's %s shows what it makes", tool.Spec().Name)
		}
	}
}

// A run with no conversation (a workflow's, a trigger's) keeps nothing;
// a worker only when it may add artifacts (a restricted one, explore,
// may not), as add_artifact is given it.
func TestWhoShowsWhatItMakes(t *testing.T) {
	adds := map[string]bool{"general": true, "copy": false}
	for _, tc := range []struct {
		scope, worker  string
		isWorker, want bool
	}{{"conv-1", "", false, true}, {"", "", false, false}, {"conv-1", "general", true, true}, {"conv-1", "copy", true, false}, {"conv-1", "explore", true, false}} {
		if showsIn(tc.scope, tc.worker, tc.isWorker, adds) != tc.want {
			t.Errorf("%+v", tc)
		}
	}
	c, work := showingCli(t)
	got, err := c.showMade([]agent.Tool{shell(func() { writeTexts(t, work, map[string]string{"a.md": "x"}) })}, work)[0].Call(context.Background(), json.RawMessage(`{"command":"x"}`))
	if err != nil || strings.Contains(got.Content, "Shown to the user") {
		t.Fatalf("a run with no conversation showed %q", got.Content)
	}
}

// Build noise shows nothing: past maxNewAtOnce new files none, code and
// unknown files never; a file of a size nothing had is never read for
// its sum.
func TestBashShowsNoNoise(t *testing.T) {
	c, work := showingCli(t)
	got := callShell(t, c, work, func() {
		writeTexts(t, work, map[string]string{"main.go": "package main", "app.bin": "\x00\x01", "out/report.pdf": "%PDF-1.4"})
	})
	if strings.Count(got, "Shown to the user") != 1 || !strings.Contains(got, "report.pdf)") {
		t.Fatalf("output %q", got)
	}
	got = callShell(t, c, work, func() {
		for i := range maxNewAtOnce + 1 {
			writeTexts(t, work, map[string]string{fmt.Sprintf("dist/p%02d.html", i): "x"})
		}
	})
	if strings.Contains(got, "Shown to the user") {
		t.Fatalf("a build's files shown: %q", got)
	}
	cp := newCopies(map[string]int64{filepath.Join(work, "main.go"): 12})
	if cp.copyOf(filepath.Join(work, "app.bin"), 2) || len(cp.sums) != 0 {
		t.Fatal("a file of a size nothing had was summed")
	}
}

// A folder past maxListed (its folders counted) is not looked in again
// that run; a file already an artifact of the conversation (a worker's,
// a background command's) is not shown again; one command's window at
// a time in a folder.
func TestBashShowsOnce(t *testing.T) {
	c, work := showingCli(t)
	got := callShell(t, c, work, func() {
		writeTexts(t, work, map[string]string{"a.md": "x"})
		if _, ok := c.keepOne(artifact.WithScope(context.Background(), "conv-1"), filepath.Join(work, "a.md"), ""); !ok {
			t.Fatal("not kept")
		}
	})
	if strings.Contains(got, "Shown to the user") {
		t.Fatalf("an artifact shown again: %q", got)
	}
	big := t.TempDir()
	for i := range maxListed + 1 {
		if err := os.Mkdir(filepath.Join(big, fmt.Sprint(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tool := c.showMade([]agent.Tool{shell(func() {})}, big)[0].(bashShowing)
	if _, err := tool.Call(artifact.WithScope(context.Background(), "conv-1"), json.RawMessage(`{"command":"x"}`)); err != nil || !tool.big.Load() {
		t.Fatal("a folder past the bound not remembered")
	}
	unlock := lockWindow(work)
	taken := make(chan struct{})
	go func() { lockWindow(work)(); close(taken) }()
	select {
	case <-taken:
		t.Fatal("two windows at once in a folder")
	case <-time.After(20 * time.Millisecond):
	}
	unlock()
	<-taken
}

// 11/12: in the app a reply linked the files it made as on a web page.
func TestTheAppsFilesAreNotLinked(t *testing.T) {
	if got := (&cli{shared: true}).toldOf("write_file"); !strings.Contains(got, "Do not link it") {
		t.Errorf("the app's run not told: %q", got)
	}
	if got := (&cli{}).toldOf("write_file"); strings.Contains(got, "Do not link it") {
		t.Errorf("the terminal's run told: %q", got)
	}
}

// 14/12: in a chat of no project a file shown is said by its name and its
// work's title, never by a folder.
func TestShownByItsWork(t *testing.T) {
	c, work := showingCli(t)
	work = pathsec.Real(work) // works are recorded where they really are (workshop's root)
	dir := filepath.Join(work, "landing")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.StartWork(context.Background(), dir, "Landing Respiro"); err != nil {
		t.Fatal(err)
	}
	c.shop = &workshop{root: work}
	if got := c.shownName(filepath.Join(dir, "index.html")); got != "index.html in «Landing Respiro»" {
		t.Fatalf("%q", got)
	}
	c.shop.project = true
	if got := c.shownName(filepath.Join(dir, "index.html")); got != "landing/index.html" {
		t.Fatalf("a project's: %q", got)
	}
}

// audit 14/12: a worker writing in a work moves not the parent's.
func TestWorkerMovesNotTheParent(t *testing.T) {
	w := shopIn(t)
	sito := filepath.Join(w.root, "sito")
	if err := os.Mkdir(sito, 0o750); err != nil {
		t.Fatal(err)
	}
	moved := false
	w.start = func(string) error { moved = true; return nil }
	w.works = func() map[string]string { return map[string]string{sito: "Sito"} }
	ctx := delegate.WithCurrent(context.Background(), delegate.Info{Worker: "general"})
	if _, err := w.guard(&fakeWrite{name: "edit_file"}).Call(ctx, json.RawMessage(`{"path":`+strconv.Quote(filepath.Join(sito, "a.md"))+`}`)); err != nil || moved {
		t.Fatalf("%v, moved %v", err, moved)
	}
}

// 24/12: a work of another chat changed in this one is shown in this one
// too, once; code, and what is the agent's own, never.
func TestAWorkOfAnotherChatIsShownHere(t *testing.T) {
	c, work := showingCli(t)
	path := filepath.Join(work, "news.html")
	if err := os.WriteFile(path, []byte("<p>x</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	in := func(chat string) context.Context { return artifact.WithScope(context.Background(), chat) }
	for _, name := range []string{"main.go", "AGENTS.md", "CLAUDE.md", ".ringil/wiki/index.md", ".cursor/rules/style.md", ".claude/notes.md", ".note.md"} {
		if usersFile(filepath.Join(work, name)) {
			t.Errorf("%s is shown", name)
		}
	}
	if _, ok := c.keepOne(in("conv-1"), path, "Newsletter"); !ok {
		t.Fatal("not kept")
	}
	if got := c.shownHere(in("conv-1"), path); got != "" {
		t.Errorf("shown again in its chat: %q", got)
	}
	if got := c.shownHere(in("conv-2"), path); !strings.Contains(got, "Shown to the user (") {
		t.Errorf("not shown here: %q", got)
	}
	if got := c.shownHere(in("conv-2"), path) + c.shownHere(context.Background(), path); got != "" {
		t.Errorf("twice, or in no chat: %q", got)
	}
}

// A page the user had already, changed here by any tool, is seen here, once
// (audit 24/12: it was changed and nothing was to be seen).
func TestAUsersOwnFileChangedIsShown(t *testing.T) {
	for tool, input := range map[string]string{
		"edit_file":  `{"path":"news.html","old_string":"old","new_string":"new"}`,
		"write_file": `{"path":"news.html","content":"<p>new</p>"}`,
		"bash":       `{"command":"echo '<p>new</p>' > news.html"}`,
	} {
		t.Run(tool, func(t *testing.T) {
			if _, err := sandbox.Posix(); err != nil && tool == "bash" {
				t.Skip(err)
			}
			steps := []fake.Step{fake.Call("read_file", `{"path":"news.html"}`), fake.Call(tool, input), fake.Reply("fatto")}
			appAPI(t, "models: [openai:m]\n", steps, func(_ *harness, srv *serve.Server, call appCall) {
				p := newProject(t, call, `{"name":"Forno"}`)
				file := filepath.Join(p.Folder, "news.html")
				if err := os.WriteFile(file, []byte("<p>old</p>"), 0o600); err != nil {
					t.Fatal(err)
				}
				says(t, srv, p.ID, "cambia la pagina, usa il terminale")
				if got, _ := os.ReadFile(file); !strings.Contains(string(got), "new") {
					t.Fatalf("not changed: %s", got)
				}
				if n := strings.Count(must(t, call, "GET", "/v1/artifacts", "", http.StatusOK), `news.html"`); n == 0 {
					t.Error("not shown")
				}
			})
		})
	}
}

// A project in a hidden folder, or one never listed, has its pages shown:
// what counts is where they are in it, for a command's as for the others.
func TestAProjectInAHiddenFolderIsShown(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".clienti", "vendor", "forno")
	c := &cli{cwd: func() (string, error) { return root, nil }}
	if err := os.MkdirAll(filepath.Join(root, ".note"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, name := range []string{"news.html", ".note/a.md"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		got[path] = 1
	}
	if at := c.writtenAt(got); len(at) != 1 || at[filepath.Join(root, "news.html")].at.IsZero() {
		t.Errorf("%v", at)
	}
}

// A file is written again when its time changes, or its size, or what it
// says: two writes may fall in one tick of the disk's clock.
func TestWrittenAgainInTheSameTick(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	c := &cli{cwd: func() (string, error) { return dir, nil }}
	old := now.Add(-time.Hour)
	write := func(name, body string, at time.Time) string {
		path := filepath.Join(dir, name+".html")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	got := map[string]int64{}
	for _, name := range []string{"same", "other words", "longer", "later", "gone"} {
		got[write(name, "abc", now)] = 3
	}
	got[write("old", "abc", old)] = 3
	before := c.writtenAt(got)
	write("same", "abc", now)
	write("other words", "xyz", now)
	write("longer", "abcd", now)
	write("later", "abc", now.Add(time.Second))
	got[write("new", "abc", now)] = 3
	if err := os.Remove(filepath.Join(dir, "gone.html")); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, path := range rewrittenFiles(before, c.writtenAt(got)) {
		names = append(names, strings.TrimSuffix(filepath.Base(path), ".html"))
	}
	if !slices.Equal(names, []string{"later", "longer", "other words"}) {
		t.Errorf("%q", names)
	}
	if before[filepath.Join(dir, "same.html")].sum == "" || before[filepath.Join(dir, "old.html")].sum != "" {
		t.Error("only a file just written is read")
	}
}
