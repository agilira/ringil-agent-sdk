package artifact

import (
	"context"
	"os"
	"testing"
)

// keep adds a to s, failing the test on an error.
func keep(t *testing.T, s *Local, a Artifact) Artifact {
	t.Helper()
	got, err := s.Add(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// 13/12: an artifact is its file, which the agent goes on improving: an
// edit brings the record along (size, digest, when), in every chat that
// keeps it, its title and when it was made and opened kept; never
// "changed after the agent added it" for the agent's own edit.
func TestRefreshFollowsTheFile(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := made(t, dir, "index.html", "<h1>Natale</h1>", "c1")
	a.Title = "Landing page Natale"
	one := keep(t, s, a)
	b := a
	b.Scope = "c2"
	two := keep(t, s, b)
	keep(t, s, made(t, dir, "other.md", "# x", "c1"))
	if _, err := s.Opened(t.Context(), one.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.Path, []byte("<h1>Buon Natale</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	expect(t, StateOf(one) == Changed, "the edit not seen")
	var told []string // 14/12, Antonio: the chat opens it again, changed
	ctx := WithPublished(WithScope(t.Context(), "c1"), func(x Artifact) { told = append(told, x.ID) })
	if err := Refresh(ctx, s, a.Path); err != nil {
		t.Fatal(err)
	}
	expect(t, len(told) == 1 && told[0] == one.ID, "the run's chat told of its own only: %v", told)
	for _, id := range []string{one.ID, two.ID} {
		followed(t, s, id, id == one.ID)
	}
	expect(t, Refresh(t.Context(), s, "/nowhere/kept.md") == nil, "a path never kept")
}

// followed checks the artifact id came along with its file's edit.
func followed(t *testing.T, s *Local, id string, opened bool) {
	t.Helper()
	got, err := s.Get(t.Context(), id)
	expect(t, err == nil && StateOf(got) == Present && got.Title == "Landing page Natale" && got.Size == 20 && got.Updated.After(got.Created),
		"%s: %+v %v", id, got, err)
	expect(t, got.Opened.IsZero() != opened, "%s: opened %v", id, got.Opened)
}

// renaming lists the store as Refresh reads it, and renames the file's
// artifact right after (audit 13/12: a title given between the two).
type renaming struct {
	*Local
	id, title string
}

func (r renaming) List(ctx context.Context, scope string) ([]Artifact, error) {
	list, err := r.Local.List(ctx, scope)
	if err == nil {
		_, err = r.Rename(ctx, r.id, r.title)
	}
	return list, err
}

// Refresh brings along the file, never the title it read: one given
// meanwhile stays.
func TestRefreshKeepsATitleGivenMeanwhile(t *testing.T) {
	s, dir := newStore(t), t.TempDir()
	a := keep(t, s, made(t, dir, "index.html", "<h1>Natale</h1>", "c1"))
	if err := os.WriteFile(a.Path, []byte("<h1>Buon Natale</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Refresh(t.Context(), renaming{s, a.ID, "Landing page Natale"}, a.Path); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(t.Context(), a.ID)
	expect(t, err == nil && got.Title == "Landing page Natale" && got.Size == 20, "%+v %v", got, err)
}
