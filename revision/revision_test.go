package revision

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func shelf(t *testing.T) *Shelf {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "revisions"))
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	return s
}

func files(md string) Files { return Files{"documento.md": md} }

var (
	person = Author{By: Person}
	turn1  = Author{By: Agent, Run: "run-1"}
	turn2  = Author{By: Agent, Run: "run-2"}
)

func record(t *testing.T, s *Shelf, a Author, before, after Files) {
	t.Helper()
	if err := s.Record("doc", a, before, after); err != nil {
		t.Fatal(err)
	}
}

func steps(t *testing.T, s *Shelf) ([]Step, int) {
	t.Helper()
	all, at, err := s.Steps("doc")
	if err != nil {
		t.Fatal(err)
	}
	return all, at
}

func TestOneTurnIsOneStepHoweverManyEdits(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("a"))
	record(t, s, turn1, files("a"), files("ab"))
	record(t, s, turn1, files("ab"), files("abc"))
	all, at := steps(t, s)
	if len(all) != 1 || at != 0 || all[0].Files["documento.md"] != "abc" || all[0].By != Agent || all[0].Run != "run-1" {
		t.Fatalf("steps %+v at %d", all, at)
	}
}

func TestThePersonsWritingBetweenTurnsIsItsOwnStep(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("agent"))
	record(t, s, person, files("agent"), files("agent + me"))
	record(t, s, person, files("agent + me"), files("agent + me, more"))
	record(t, s, turn2, files("agent + me, more"), files("agent again"))
	all, _ := steps(t, s)
	var by []string
	for _, st := range all {
		by = append(by, st.By+":"+st.Files["documento.md"])
	}
	want := []string{"agent:agent", "person:agent + me, more", "agent:agent again"}
	if len(by) != len(want) {
		t.Fatalf("steps %v", by)
	}
	for i := range want {
		if by[i] != want[i] {
			t.Fatalf("steps %v, want %v", by, want)
		}
	}
}

func TestBackUndoesTheAgentsTurnNotThePersonsText(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("draft"))
	record(t, s, person, files("draft"), files("draft, my words"))
	record(t, s, turn2, files("draft, my words"), files("DRAFT, MY WORDS, FORMATTED"))
	back, err := s.Back("doc", nop)
	if err != nil {
		t.Fatal(err)
	}
	if back.Files["documento.md"] != "draft, my words" {
		t.Fatalf("back to %q", back.Files["documento.md"])
	}
	fwd, err := s.Forward("doc", nop)
	if err != nil || fwd.Files["documento.md"] != "DRAFT, MY WORDS, FORMATTED" {
		t.Fatalf("forward to %+v, %v", fwd, err)
	}
	if _, err := s.Forward("doc", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("forward past the last: %v", err)
	}
}

func TestNothingBeforeTheFirstStep(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("only"))
	if _, err := s.Back("doc", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("back from the first: %v", err)
	}
	if _, err := s.Back("none", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("back on a document with no steps: %v", err)
	}
}

// A write after Back keeps the steps ahead: the state gone back to is
// a step again, after them, and the write one after it.
func TestAWriteAfterBackKeepsTheStepsAhead(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("one"))
	record(t, s, turn2, files("one"), files("two"))
	if _, err := s.Back("doc", nop); err != nil {
		t.Fatal(err)
	}
	record(t, s, person, files("one"), files("one, mine"))
	all, at := steps(t, s)
	want := []string{"one", "two", "one", "one, mine"}
	if len(all) != len(want) || at != 3 {
		t.Fatalf("steps %+v at %d", all, at)
	}
	for i, w := range want {
		if all[i].Files["documento.md"] != w {
			t.Fatalf("step %d: %+v", i, all[i])
		}
	}
	if _, err := s.Forward("doc", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("forward after a new write: %v", err)
	}
}

// The agent still writing after the person went back loses nobody's
// text: the person's step stays, to go back to (audit 16/12).
func TestTheAgentWritingAfterBackKeepsThePersonsText(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("A1"))
	record(t, s, person, files("A1"), files("A1 P2"))
	if _, err := s.Back("doc", nop); err != nil {
		t.Fatal(err)
	}
	record(t, s, turn1, files("A1"), files("A1 A3"))
	all, _ := steps(t, s)
	kept := false
	for _, st := range all {
		kept = kept || st.Files["documento.md"] == "A1 P2"
	}
	if !kept || all[len(all)-1].Files["documento.md"] != "A1 A3" {
		t.Fatalf("steps %+v", all)
	}
}

func TestTheSameAuthorAfterBackStartsANewStep(t *testing.T) {
	// back, then the person writes again: the step gone back to stays as it was
	s := shelf(t)
	record(t, s, person, nil, files("mine"))
	record(t, s, turn1, files("mine"), files("theirs"))
	if _, err := s.Back("doc", nop); err != nil {
		t.Fatal(err)
	}
	record(t, s, person, files("mine"), files("mine, again"))
	all, _ := steps(t, s)
	if len(all) != 4 || all[0].Files["documento.md"] != "mine" || all[2].Files["documento.md"] != "mine" || all[3].Files["documento.md"] != "mine, again" {
		t.Fatalf("steps %+v", all)
	}
}

// A folder has one Shelf in the process: its writers take turns on it.
func TestOneShelfForAFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "revisions")
	a, _ := Open(dir)
	b, _ := Open(dir + string(filepath.Separator))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	c, _ := Open(link)
	if a != b || a != c {
		t.Fatal("two shelves on one folder")
	}
}

// A book damaged by hand never panics: its position is bounded, a step
// whose text is gone is left out and the others stay.
func TestADamagedBookStillWorks(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("one"))
	record(t, s, turn2, files("one"), files("two"))
	record(t, s, person, files("two"), files("three"))
	book := filepath.Join(s.dir, "doc", bookFile)
	for _, at := range []string{"5", "-7"} {
		data, _ := os.ReadFile(book)
		damaged := regexp.MustCompile(`"at":-?\d+`).ReplaceAll(data, []byte(`"at":`+at))
		if err := os.WriteFile(book, damaged, 0o600); err != nil {
			t.Fatal(err)
		}
		record(t, s, person, files("three"), files("three, more"))
	}
	if err := os.Remove(filepath.Join(s.dir, "doc", textsDir, digest("two"))); err != nil {
		t.Fatal(err)
	}
	all, at := steps(t, s)
	if len(all) == 0 || at != len(all)-1 || all[at].Files["documento.md"] != "three, more" {
		t.Fatalf("steps %+v at %d", all, at)
	}
	record(t, s, turn1, files("three, more"), files("four"))
}

func TestAChangeFromOutsideIsAStepOfItsOwn(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("agent"))
	// the file was edited in another program, then the person writes
	record(t, s, person, files("edited elsewhere"), files("edited elsewhere, then mine"))
	all, _ := steps(t, s)
	if len(all) != 3 || all[1].By != Outside || all[1].Files["documento.md"] != "edited elsewhere" {
		t.Fatalf("steps %+v", all)
	}
}

func TestTheStateBeforeTheFirstWriteIsKept(t *testing.T) {
	// a document there before Ringil wrote it: going back reaches it
	s := shelf(t)
	record(t, s, turn1, files("as it was"), files("as the agent left it"))
	back, err := s.Back("doc", nop)
	if err != nil || back.Files["documento.md"] != "as it was" || back.By != Outside {
		t.Fatalf("back to %+v, %v", back, err)
	}
}

func TestTheStyleTravelsWithTheText(t *testing.T) {
	s := shelf(t)
	plain := Files{"documento.md": "text"}
	styled := Files{"documento.md": "text", "stile.json": `{"page":{"size":"A4"}}`}
	record(t, s, person, nil, plain)
	record(t, s, turn1, plain, styled)
	back, err := s.Back("doc", nop)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := back.Files["stile.json"]; has {
		t.Fatalf("back keeps a style the step had not: %+v", back.Files)
	}
}

func TestStepsSurviveAReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "revisions")
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Record("doc", turn1, nil, files("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Record("doc", turn2, files("one"), files("two")); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	back, err := again.Back("doc", nop)
	if err != nil || back.Files["documento.md"] != "one" {
		t.Fatalf("back after reopen %+v, %v", back, err)
	}
}

func TestOnlyTheLastStepsAreKept(t *testing.T) {
	s := shelf(t)
	s.Max = 3
	prev := Files(nil)
	for i, md := range []string{"a", "b", "c", "d", "e"} {
		a := Author{By: Agent, Run: string(rune('0' + i))}
		record(t, s, a, prev, files(md))
		prev = files(md)
	}
	all, at := steps(t, s)
	if len(all) != 3 || at != 2 || all[0].Files["documento.md"] != "c" {
		t.Fatalf("steps %+v at %d", all, at)
	}
	// the texts of the steps dropped are gone from the disk too
	if n := blobs(t, s); n != 3 {
		t.Fatalf("%d texts kept for 3 steps", n)
	}
}

func TestATextRewrittenInAStepLeavesNoOldCopy(t *testing.T) {
	s := shelf(t)
	record(t, s, person, nil, files("a"))
	record(t, s, person, files("a"), files("ab"))
	record(t, s, person, files("ab"), files("abc"))
	if n := blobs(t, s); n != 1 {
		t.Fatalf("%d texts kept for one step", n)
	}
}

func TestMoveFollowsTheDocument(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("one"))
	record(t, s, turn2, files("one"), files("two"))
	if err := s.Move("doc", "doc-moved"); err != nil {
		t.Fatal(err)
	}
	back, err := s.Back("doc-moved", nop)
	if err != nil || back.Files["documento.md"] != "one" {
		t.Fatalf("back after move %+v, %v", back, err)
	}
	if all, _, _ := s.Steps("doc"); len(all) != 0 {
		t.Fatalf("the old id keeps %d steps", len(all))
	}
}

func TestAnIDIsNeverAPath(t *testing.T) {
	s := shelf(t)
	for _, id := range []string{"", "..", "../x", "a/b", `a\b`} {
		if err := s.Record(id, person, nil, files("x")); err == nil {
			t.Fatalf("id %q accepted", id)
		}
	}
}

func TestWalkApplyFailureLeavesPositionUnchanged(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("one"))
	record(t, s, turn2, files("one"), files("two"))
	if _, err := s.Back("doc", func(Step) error { return errors.New("read-only") }); err == nil {
		t.Fatal("expected apply error")
	}
	if _, at, err := s.Steps("doc"); err != nil || at != 1 {
		t.Fatalf("at moved despite failed apply: at=%d err=%v", at, err)
	}
	if _, err := s.Back("doc", func(Step) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Forward("doc", func(Step) error { return errors.New("read-only") }); err == nil {
		t.Fatal("expected forward apply error")
	}
	if _, at, err := s.Steps("doc"); err != nil || at != 0 {
		t.Fatalf("at moved despite failed forward apply: at=%d err=%v", at, err)
	}
}

func blobs(t *testing.T, s *Shelf) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(s.dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Base(filepath.Dir(p)) == "texts" {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// nop writes nothing: the walk alone.
func nop(Step) error { return nil }

// Back and Forward go to a step that changes the document: one that left
// it as it is now (the person's writing undone back to the agent's text,
// 17/12) is gone past, else the bar's Undo would seem to do nothing.
func TestBackGoesPastAStepThatLeftTheDocumentAsItIs(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, files("start"), files("draft"))
	record(t, s, person, files("draft"), files("draft, mine"))
	record(t, s, person, files("draft, mine"), files("draft"))
	back, err := s.Back("doc", nop)
	if err != nil || back.Files["documento.md"] != "start" {
		t.Fatalf("back to %+v, %v", back, err)
	}
	fwd, err := s.Forward("doc", nop)
	if err != nil || fwd.Files["documento.md"] != "draft" {
		t.Fatalf("forward to %+v, %v", fwd, err)
	}
	if _, err := s.Forward("doc", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("forward past the last: %v", err)
	}
}

func TestNoStepBackWhenAllLeftItAsItIs(t *testing.T) {
	s := shelf(t)
	record(t, s, turn1, nil, files("same"))
	record(t, s, person, files("same"), files("same, mine"))
	record(t, s, person, files("same, mine"), files("same"))
	if _, err := s.Back("doc", nop); !errors.Is(err, ErrNoStep) {
		t.Fatalf("back with nothing different behind: %v", err)
	}
}

// Reach says whether Back and Forward would change the document: the
// bar's Undo and Redo, on or off.
func TestReachSaysWhereBackAndForwardGo(t *testing.T) {
	s := shelf(t)
	reach := func(when string, back, fwd bool) {
		t.Helper()
		b, f, err := s.Reach("doc")
		if err != nil || b != back || f != fwd {
			t.Fatalf("%s: back %v forward %v (%v), want %v %v", when, b, f, err, back, fwd)
		}
	}
	reach("no steps", false, false)
	record(t, s, turn1, nil, files("one"))
	reach("one step", false, false)
	record(t, s, turn2, files("one"), files("two"))
	reach("two steps", true, false)
	if _, err := s.Back("doc", nop); err != nil {
		t.Fatal(err)
	}
	reach("gone back", false, true)
	// the steps ahead stay, after the step gone back to: "two" is behind
	record(t, s, person, files("one"), files("one"))
	reach("a write after back", true, false)
}

// A change made at once (the bar's style, 18/12) is a step of its own:
// never joined to the writing before it, nor to what comes after, so
// that Back takes it alone away.
func TestAChangeAtOnceIsAStepOfItsOwn(t *testing.T) {
	s := shelf(t)
	style := Author{By: Person, Alone: true}
	record(t, s, person, nil, files("me"))
	record(t, s, style, files("me"), Files{"documento.md": "me", "documento.style.json": "a"})
	record(t, s, style, Files{"documento.md": "me", "documento.style.json": "a"}, Files{"documento.md": "me", "documento.style.json": "b"})
	record(t, s, person, Files{"documento.md": "me", "documento.style.json": "b"}, Files{"documento.md": "me, more", "documento.style.json": "b"})
	all, _ := steps(t, s)
	var got []string
	for _, st := range all {
		got = append(got, st.Files["documento.md"]+"|"+st.Files["documento.style.json"])
	}
	want := []string{"me|", "me|a", "me|b", "me, more|b"}
	if len(got) != len(want) {
		t.Fatalf("steps %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("steps %v, want %v", got, want)
		}
	}
	// kept as it is when read again
	again, err := Open(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	reread, _, _ := again.Steps("doc")
	if !reread[1].Alone || reread[0].Alone {
		t.Fatalf("%+v", reread)
	}
}
