// recall_test.go: what a conversation is given, and whose it is
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package sqlite

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
)

func keep(t *testing.T, m agent.Memory, rec agent.MemoryRecord) agent.MemoryRecord {
	t.Helper()
	got, err := m.Put(t.Context(), rec)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func recall(t *testing.T, m agent.MemoryRecaller, q string) string {
	t.Helper()
	got, err := m.Recall(t.Context(), q, 5)
	if err != nil {
		t.Fatal(err)
	}
	return contents(got)
}

// 28/12: a bakery's closing day, said in its project, came up in every
// chat.
func TestAProjectsFactsStayThere(t *testing.T) {
	all := openIn(t, t.TempDir(), &conceptEmbedder{model: "concepts"})
	bakery, other, none := all.In("bakery"), all.In("other"), all.In("")
	rec := keep(t, bakery, agent.MemoryRecord{Content: "Fattura il lunedì"})
	if rec.Project != "bakery" {
		t.Fatalf("whose: %+v", rec)
	}
	keep(t, none, agent.MemoryRecord{Content: "Fattura a Luca"})
	keep(t, other, agent.MemoryRecord{Content: "Vive a Torino", Always: true})
	checkSees(t, "its project", bakery, true)
	checkSees(t, "another", other, false)
	checkSees(t, "none", none, false)
	checkSees(t, "the whole", all, true)
	if other.Delete(t.Context(), rec.ID) == nil {
		t.Error("another project deleted it")
	}
	// the same words in another project are its own
	if two := keep(t, other, agent.MemoryRecord{Content: "Fattura il lunedì"}); two.ID == rec.ID || two.Project != "other" {
		t.Errorf("taken for the other's: %+v", two)
	}
	checkDropped(t, all)
}

// checkSees: name sees the bakery's fact or not, everybody's always.
func checkSees(t *testing.T, name string, m *Store, want bool) {
	t.Helper()
	for how, got := range map[string]string{"recall": recall(t, m, "invoice"), "search": search(t, m, "fattura"), "recent": search(t, m, "")} {
		if strings.Contains(got, "lunedì") != want || !strings.Contains(got, "Luca") {
			t.Errorf("%s, %s: %q", name, how, got)
		}
	}
	if got := recall(t, m, "xyz"); got != "Vive a Torino" {
		t.Errorf("%s: about the person, and nothing else: %q", name, got)
	}
}

func checkDropped(t *testing.T, all *Store) {
	t.Helper()
	if err := all.DropProject(t.Context(), "bakery"); err != nil {
		t.Fatal(err)
	}
	if got := search(t, all, ""); strings.Count(got, "lunedì") != 1 || !strings.Contains(got, "Luca") {
		t.Errorf("a project removed: %q", got)
	}
}

func search(t *testing.T, m agent.Memory, q string) string {
	t.Helper()
	got, err := m.Search(t.Context(), q, 9)
	if err != nil {
		t.Fatal(err)
	}
	return contents(got)
}

// A word in common ("per", "una") is not what a question is about; a
// search asked for still finds it.
func TestRecallNeedsMeaning(t *testing.T) {
	m := openIn(t, t.TempDir(), &conceptEmbedder{model: "concepts"})
	keep(t, m, agent.MemoryRecord{Content: "La fattura per Rossi"})
	if got := recall(t, m, "una torta per il gatto"); got != "" {
		t.Errorf("recalled %q", got)
	}
	if got := search(t, m, "per"); got == "" {
		t.Error("the search lost the word")
	}
	// without meaning, the words are all there is
	words := openIn(t, t.TempDir(), nil)
	keep(t, words, agent.MemoryRecord{Content: "La fattura per Rossi"})
	if got := recall(t, words, "Rossi"); got == "" {
		t.Error("no embedder, nothing recalled")
	}
}

func TestWhatIsAlwaysRecalledIsBounded(t *testing.T) {
	m := openIn(t, t.TempDir(), nil)
	for i := range maxAlways + 5 {
		keep(t, m, agent.MemoryRecord{Content: "fatto " + strconv.Itoa(i), Always: true})
	}
	got, err := m.Recall(t.Context(), "xyz", 5)
	if err != nil || len(got) != maxAlways || got[0].Content != "fatto "+strconv.Itoa(maxAlways+4) {
		t.Fatalf("%d %q %v", len(got), contents(got[:1]), err)
	}
	keep(t, m, agent.MemoryRecord{Content: strings.Repeat("x", maxAlwaysBytes), Always: true})
	keep(t, m, agent.MemoryRecord{Content: "corto", Always: true})
	if got := recall(t, m, "xyz"); !strings.HasPrefix(got, "corto | xxx") || !strings.Contains(got, "fatto 24") {
		t.Errorf("a long one hid the others: %d bytes", len(got))
	}
}

func TestAFactChangesKind(t *testing.T) {
	m := openIn(t, t.TempDir(), nil).In("p")
	rec := keep(t, m, agent.MemoryRecord{Content: "niente emoji"})
	rec.Always = true
	if got := keep(t, m, rec); got.Project != "" || !got.Always || recall(t, m, "xyz") != "niente emoji" {
		t.Fatalf("%+v", got)
	}
}

// oneDatabase leaves in dir a database of version 1, with a memory.
func oneDatabase(t *testing.T, dir string) {
	t.Helper()
	s, err := New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, s, agent.MemoryRecord{Content: "La fattura di Rossi"})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dsn(filepath.Join(dir, File)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`ALTER TABLE records DROP COLUMN project; ALTER TABLE records DROP COLUMN always; DROP TABLE bases; PRAGMA user_version = 1;`); err != nil {
		t.Fatal(err)
	}
}

func TestVersionOneIsBroughtHere(t *testing.T) {
	dir := t.TempDir()
	oneDatabase(t, dir)
	emb := &conceptEmbedder{model: "concepts"}
	for range 2 { // and opened again
		m := openIn(t, dir, emb)
		if got := recall(t, m.In("p"), "invoice"); got != "La fattura di Rossi" {
			t.Fatalf("lost: %q", got)
		}
		_ = m.Close()
	}
}

// The base is asked of the model once, whatever the Stores.
func TestTheBaseIsKept(t *testing.T) {
	dir, emb := t.TempDir(), &conceptEmbedder{model: "concepts"}
	m := openIn(t, dir, emb)
	keep(t, m, agent.MemoryRecord{Content: "fattura"})
	recall(t, m, "invoice")
	_ = m.Close()
	before := emb.calls.Load()
	recall(t, openIn(t, dir, emb), "invoice")
	if n := emb.calls.Load() - before; n != 1 {
		t.Fatalf("%d calls for a question", n)
	}
	// vectors of another size: made again
	big := &wider{emb}
	if got, err := openIn(t, t.TempDir(), big).Recall(t.Context(), "invoice", 3); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	s := openIn(t, dir, big)
	if b, err := s.base(context.Background(), make([]float32, 6)); err != nil || len(b.Query) != 6 {
		t.Fatalf("%d %v", len(b.Query), err)
	}
}

type wider struct{ *conceptEmbedder }

func (w *wider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	out, err := w.conceptEmbedder.Embed(ctx, texts)
	for i := range out {
		out[i] = append(out[i], 0)
	}
	return out, err
}

func TestRecallWithTheEmbedderDown(t *testing.T) {
	emb := &conceptEmbedder{model: "concepts"}
	m := openIn(t, t.TempDir(), emb)
	keep(t, m, agent.MemoryRecord{Content: "La fattura di Rossi"})
	keep(t, m, agent.MemoryRecord{Content: "Vive a Torino", Always: true})
	emb.fail.Store(true)
	got, err := m.Recall(t.Context(), "Rossi", 5)
	if !errors.HasCode(err, agent.ErrMemoryPartial) || contents(got) != "Vive a Torino | La fattura di Rossi" {
		t.Fatalf("%q %v", contents(got), err)
	}
}

// Audit 28/12: a fact corrected in a project became the project's.
func TestAFactCorrectedStaysWhoseItWas(t *testing.T) {
	all := openIn(t, t.TempDir(), nil)
	general := keep(t, all.In(""), agent.MemoryRecord{Content: "commercialista: martedì"})
	person := keep(t, all, agent.MemoryRecord{Content: "Vive a Torino", Always: true})
	work, in := false, all.In("bakery")
	got, err := in.Update(t.Context(), general.ID, "commercialista: giovedì", &work)
	if err != nil || got.Project != "" || got.ID != general.ID || got.Content != "commercialista: giovedì" {
		t.Errorf("%+v %v", got, err)
	}
	if got, err := in.Update(t.Context(), person.ID, "Vive a Milano", nil); err != nil || !got.Always {
		t.Errorf("%+v %v", got, err)
	}
	own := keep(t, in, agent.MemoryRecord{Content: "chiuso"})
	if _, err := all.In("other").Update(t.Context(), own.ID, "aperto", nil); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Errorf("another project changed it: %v", err)
	}
}

// Audit 28/12: without meaning, "per" and "una" recalled a closing day.
func TestWordsOfAnyRequestRecallNothing(t *testing.T) {
	down := &conceptEmbedder{model: "concepts"}
	for name, m := range map[string]*Store{"none": openIn(t, t.TempDir(), nil), "down": openIn(t, t.TempDir(), down)} {
		keep(t, m, agent.MemoryRecord{Content: "Il forno è chiuso per ferie una settimana, come sempre"})
		down.fail.Store(true)
		if got, _ := m.Recall(t.Context(), "Fammi una pagina per un bar, come sempre", 5); len(got) != 0 {
			t.Errorf("%s: %q", name, contents(got))
		}
		if got, _ := m.Recall(t.Context(), "il forno in agosto", 5); len(got) != 1 {
			t.Errorf("%s: its word found nothing", name)
		}
	}
}

// Audit 28/12: asked for vectors of another size, the model's old ones
// found nothing ever again; one that answers nonsense is not believed.
func TestVectorsOfAnotherSizeAreMadeAgain(t *testing.T) {
	dir, emb := t.TempDir(), &conceptEmbedder{model: "concepts"}
	keep(t, openIn(t, dir, emb), agent.MemoryRecord{Content: "La fattura di Rossi"})
	if got := recall(t, openIn(t, dir, &wider{emb}), "invoice"); got == "" {
		t.Error("another size: nothing recalled")
	}
	dir = t.TempDir()
	bad := &nonsense{emb}
	keep(t, openIn(t, dir, bad), agent.MemoryRecord{Content: "La fattura di Rossi"})
	_, _ = openIn(t, dir, bad).Recall(t.Context(), "invoice", 5)
	if got := recall(t, openIn(t, dir, emb), "invoice"); got == "" {
		t.Error("its nonsense was kept")
	}
}

type nonsense struct{ *conceptEmbedder }

func (n *nonsense) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	out, err := n.conceptEmbedder.Embed(ctx, texts)
	for i := range out {
		out[i][0] = float32(math.NaN())
	}
	return out, err
}

// Audit 28/12: a fact of before, said again as the person's, was twice.
func TestAFactSaidAgainIsOne(t *testing.T) {
	m := openIn(t, t.TempDir(), nil)
	for _, always := range []bool{false, true, false} {
		keep(t, m, agent.MemoryRecord{Content: "Vive a Torino", Always: always})
	}
	if got := recall(t, m, "xyz"); got != "Vive a Torino" || search(t, m, "") != got {
		t.Fatalf("%q, %q", got, search(t, m, ""))
	}
}

// Audit 28/12: Put with an explicit ID from another project must not steal
// or overwrite a record belonging to a different project.
func TestPutWithIDRespectsProjectScope(t *testing.T) {
	all := openIn(t, t.TempDir(), nil)
	bakery, other := all.In("bakery"), all.In("other")
	rec := keep(t, bakery, agent.MemoryRecord{Content: "Chiuso il lunedì"})
	if _, err := other.Put(t.Context(), agent.MemoryRecord{ID: rec.ID, Content: "stolen"}); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound, got %v", err)
	}
	if got := search(t, bakery, ""); got != "Chiuso il lunedì" {
		t.Fatalf("bakery record modified: %q", got)
	}
	if got := search(t, other, ""); got != "" {
		t.Fatalf("other project gained record: %q", got)
	}
}

// Audit 28/12: Update on a deleted record or after DropProject must not
// resurrect the record.
func TestUpdateDoesNotResurrectDeletedRecord(t *testing.T) {
	all := openIn(t, t.TempDir(), nil)
	bakery := all.In("bakery")
	rec := keep(t, bakery, agent.MemoryRecord{Content: "Chiuso il lunedì"})
	if err := bakery.Delete(t.Context(), rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := bakery.Update(t.Context(), rec.ID, "riaperto", nil); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound after delete, got %v", err)
	}
	rec2 := keep(t, bakery, agent.MemoryRecord{Content: "Fattura il martedì"})
	if err := all.DropProject(t.Context(), "bakery"); err != nil {
		t.Fatal(err)
	}
	if _, err := bakery.Update(t.Context(), rec2.ID, "fattura il mercoledì", nil); !errors.HasCode(err, agent.ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound after DropProject, got %v", err)
	}
	if got := search(t, all, ""); got != "" {
		t.Fatalf("deleted records resurrected: %q", got)
	}
}
