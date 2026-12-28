// images_test.go: generate_image's making, counting and saving
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/internal/picture"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// fakeMaker answers every request with res and err, and counts them.
type fakeMaker struct {
	res   *agent.ImageResult
	err   error
	calls int
	last  agent.ImageRequest
}

func (f *fakeMaker) MakeImages(_ context.Context, req agent.ImageRequest) (*agent.ImageResult, error) {
	f.calls++
	f.last = req
	return f.res, f.err
}

func (f *fakeMaker) Model() string { return "m" }

// pngData is the smallest PNG header: enough to be taken for one.
var pngData = []byte("\x89PNG\r\n\x1a\n0000")

// imageCLI is a harness with a workspace in its folder.
func imageCLI(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "")
	ws, err := files.New(files.Config{Dirs: []string{h.dir}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws = ws
	return h
}

// A model that fails is paid all the same, and no other is asked in its
// place: their prices differ (07/12). The images made are saved, never
// over a file, and their cost counted.
func TestImagesNoFallBackAndCount(t *testing.T) {
	h := imageCLI(t)
	failed := &fakeMaker{res: &agent.ImageResult{Usage: agent.Usage{Cost: 0.01}}, err: errors.New(agent.ErrProviderResponse, "no")}
	if _, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "a"}, maker: failed}, imageIn{Prompt: "a plate", Path: "cover.png"}, nil); err == nil || strings.Contains(err.Error(), "google") {
		t.Fatalf("made: %v", err)
	}
	made := &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}, Usage: agent.Usage{Cost: 0.02}}}
	if err := os.WriteFile(filepath.Join(h.dir, "cover.png"), []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "b"}, maker: made}, imageIn{Prompt: "a plate", Path: "cover.png"}, nil)
	if err != nil || !strings.Contains(out, "cover-2.png") {
		t.Fatalf("%q %v", out, err)
	}
	if data, _ := os.ReadFile(filepath.Join(h.dir, "cover.png")); string(data) != "theirs" {
		t.Error("a file was written over")
	}
	if got := h.c.ledger().Spent().Total; math.Abs(got-0.03) > 1e-9 {
		t.Errorf("spent %v, want both", got)
	}
}

// The chat's image model is the one chosen for it, else the first; one
// chosen that is not here is said, never replaced by another.
func TestImagesPickModel(t *testing.T) {
	here := []imageModel{{ref: modelRef{"google", "nano"}}, {ref: modelRef{"google", "pro"}}}
	for _, c := range []struct {
		here         []imageModel
		chosen, want string
		ok, refused  bool
	}{
		{here, "", "nano", true, false},          // the first
		{here, "google:pro", "pro", true, false}, // the chosen
		{here, "google:veo", "", true, true},     // chosen, not here: said
		{nil, "", "", false, false},              // none makes images
	} {
		m, ok, err := pickModel(c.here, c.chosen, "image")
		said := err != nil && !strings.Contains(err.Error(), c.chosen) && strings.Contains(err.Error(), "Tell the user")
		if m.ref.model != c.want || ok != c.ok || (err != nil) != c.refused || (c.refused && !said) {
			t.Errorf("%q: %+v %v %v", c.chosen, m, ok, err)
		}
	}
}

// A model refusing says why; a path that is not an image's, or too many
// images to start from, are refused before any call.
func TestImagesRefused(t *testing.T) {
	h := imageCLI(t)
	refusing := &fakeMaker{res: &agent.ImageResult{Text: "I cannot."}, err: errors.New(agent.ErrMedia, "the model made no image. I cannot.")}
	model := imageModel{ref: modelRef{"google", "a"}, maker: refusing}
	if _, err := h.c.makeImages(context.Background(), model, imageIn{Prompt: "x", Path: "a.png"}, nil); err == nil || !strings.Contains(err.Error(), "I cannot") {
		t.Fatalf("%v", err)
	}
	for _, in := range []imageIn{
		{Prompt: "x", Path: "a.txt"},
		{Prompt: "x", Path: filepath.Join(h.dir, "..", "out.png")},
		{Prompt: "x", Path: ".env.png"},
		{Prompt: "x", Path: "a.png", From: make([]string, 9)},
	} {
		if _, err := h.c.makeImages(context.Background(), model, in, nil); err == nil {
			t.Errorf("%+v made", in)
		}
	}
	if refusing.calls != 1 {
		t.Errorf("%d calls", refusing.calls)
	}
}

// Images saved before one could not be are an answer, not an error: they
// were paid and are there; the model is told the others were not saved.
func TestImagesSavedInPart(t *testing.T) {
	h := imageCLI(t)
	made := &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}, {Type: agent.PartImage, MIME: "image/png"}}}}
	out, err := h.c.makeImages(context.Background(), imageModel{ref: modelRef{"google", "a"}, maker: made}, imageIn{Prompt: "x", Path: "a.png"}, nil)
	if err != nil || !strings.Contains(out, "Made 1 of 2") || !strings.Contains(out, "(") || !strings.Contains(out, "others were not saved") {
		t.Fatalf("%q %v", out, err)
	}
}

// madeOf is a fake maker of one image, data.
func madeOf(data []byte) imageModel {
	return imageModel{ref: modelRef{"google", "a"}, maker: &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: data}}}}}
}

// photoPNG is a w x h PNG of noise, opaque: as large as a photo made.
func photoPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(3, 4))
	for i := range m.Pix {
		m.Pix[i] = byte(r.Uint32())
		if i%4 == 3 {
			m.Pix[i] = 255
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// 21/12: an image made at 2K, a PNG past MaxImageBytes, is an image to
// start from: the change asked of it is made from it (it was refused,
// and the agent made another cat).
func TestImagesStartFromALargeMade(t *testing.T) {
	h := imageCLI(t)
	big := photoPNG(t, 2048, 1536)
	if len(big) <= agent.MaxImageBytes {
		t.Skipf("%d bytes", len(big))
	}
	if err := os.WriteFile(filepath.Join(h.dir, "gatto.png"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	refs, err := h.c.references(context.Background(), []string{"gatto.png"})
	if err != nil || len(refs) != 1 || agent.CheckImage(refs[0].MIME, refs[0].Data) != nil {
		t.Fatalf("%v", err)
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(refs[0].Data)); err != nil || c.Width != 2048 {
		t.Fatalf("%+v %v", c, err)
	}
}

// 21/12, Antonio (in the code, not the prompt): once the image to change
// could not be read, an image from nothing is refused in that run, never
// made and called the change; made from an image again, or in another
// run (the terminal's chat keeps one guard for its turns), it is not.
func TestEditGuard(t *testing.T) {
	type runKey struct{}
	g := &editGuard{runOf: func(ctx context.Context) string { s, _ := ctx.Value(runKey{}).(string); return s }}
	one := context.WithValue(context.Background(), runKey{}, "one")
	two := context.WithValue(context.Background(), runKey{}, "two")
	fresh, edit := imageIn{Prompt: "x"}, imageIn{Prompt: "x", From: []string{"a.png"}}
	if g.check(one, fresh) != nil {
		t.Fatal("refused before any failure")
	}
	g.fail(one)
	if err := g.check(one, fresh); !errors.HasCode(err, agent.ErrToolInput) || !strings.Contains(err.Error(), "could not be used") {
		t.Fatalf("%v", err)
	}
	if g.check(two, fresh) != nil {
		t.Fatal("another run held")
	}
	if g.check(one, edit) != nil {
		t.Fatal("another try from an image refused")
	}
	g.done(one, edit, errors.New(agent.ErrToolInput, "no"))
	if g.check(one, fresh) == nil {
		t.Fatal("a failed try ended the hold")
	}
	g.done(one, edit, nil)
	if g.check(one, fresh) != nil {
		t.Fatal("the hold outlived an image made from one")
	}
}

// One run's hold is its own: another run's success or failure neither
// ends nor makes it.
func TestEditGuardRunsApart(t *testing.T) {
	type runKey struct{}
	g := &editGuard{runOf: func(ctx context.Context) string { s, _ := ctx.Value(runKey{}).(string); return s }}
	one := context.WithValue(context.Background(), runKey{}, "one")
	two := context.WithValue(context.Background(), runKey{}, "two")
	fresh, edit := imageIn{Prompt: "x"}, imageIn{Prompt: "x", From: []string{"a.png"}}
	g.fail(one)
	g.done(two, edit, nil)
	if g.check(one, fresh) == nil {
		t.Fatal("another run's success ended run one's hold")
	}
	g.fail(two)
	g.done(two, edit, nil)
	if g.check(one, fresh) == nil {
		t.Fatal("another run's failure/success cleared run one's hold")
	}
}

// 23/12: images paid and lost twice in a run are not asked a third time
// in it, from an image or not; a failure not paid does not count.
func TestEditGuardPaidLost(t *testing.T) {
	type runKey struct{}
	g := &editGuard{runOf: func(ctx context.Context) string { s, _ := ctx.Value(runKey{}).(string); return s }}
	one := context.WithValue(context.Background(), runKey{}, "one")
	h := imageCLI(t)
	fails := func(u agent.Usage, code errors.ErrorCode) {
		m := imageModel{ref: modelRef{"google", "gpt-5"}, maker: &fakeMaker{res: &agent.ImageResult{Usage: u}, err: errors.New(code, "no")}}
		_, err := h.c.makeImages(one, m, imageIn{Prompt: "x", Path: "a.png"}, nil)
		g.done(one, imageIn{Prompt: "x"}, err)
	}
	tokens := agent.Usage{Output: 1000} // Google's: tokens, no cost said
	fails(agent.Usage{}, agent.ErrProviderResponse)
	fails(agent.Usage{}, agent.ErrProviderResponse)
	fails(tokens, agent.ErrMedia) // refused: other words may do
	fails(tokens, agent.ErrMedia)
	fails(tokens, agent.ErrProviderResponse)
	if err := g.check(one, imageIn{Prompt: "x"}); err != nil {
		t.Fatalf("held too soon: %v", err)
	}
	fails(agent.Usage{Cost: 0.01}, agent.ErrProviderResponse) // Replicate's: its cost
	for _, in := range []imageIn{{Prompt: "x"}, {Prompt: "x", From: []string{"a.png"}}} {
		if g.check(one, in) == nil {
			t.Error("a third try let through")
		}
	}
	if err := g.check(context.Background(), imageIn{Prompt: "x"}); err != nil {
		t.Errorf("another run held: %v", err)
	}
}

// Outside a run (no ID) the guard holds all the same.
func TestEditGuardNoRun(t *testing.T) {
	g := &editGuard{}
	g.fail(context.Background())
	if g.check(context.Background(), imageIn{Prompt: "x"}) == nil {
		t.Fatal("not held")
	}
}

// Regression: canceling a run while an image is being made returns
// context.Canceled instead of errPaidLost (so editGuard.lost is not bumped).
func TestMakeWithCancelIsNotPaidLost(t *testing.T) {
	h := imageCLI(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := imageModel{
		ref: modelRef{provider: "replicate", model: "black-forest-labs/flux-schnell"},
		maker: makerFunc(func(context.Context, agent.ImageRequest) (*agent.ImageResult, error) {
			return &agent.ImageResult{Usage: agent.Usage{Cost: 0.003}}, context.Canceled
		}),
	}
	if _, err := h.c.makeWith(ctx, m, agent.ImageRequest{Prompt: "x"}); err != context.Canceled {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

type makerFunc func(context.Context, agent.ImageRequest) (*agent.ImageResult, error)

func (f makerFunc) Model() string { return "m" }
func (f makerFunc) MakeImages(ctx context.Context, req agent.ImageRequest) (*agent.ImageResult, error) {
	return f(ctx, req)
}

// A picture too large to start from is said so, not called damaged.
func TestRefusedStart(t *testing.T) {
	if err := refusedStart("p.png", errors.New(picture.ErrTooLarge, "x")); !strings.Contains(err.Error(), "too large") {
		t.Fatalf("%v", err)
	}
	if err := refusedStart("p.png", errors.New(picture.ErrInput, "x")); !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("%v", err)
	}
}

// An image to start from that cannot be read marks the guard; any other
// failure does not.
func TestImagesFromFailedMarks(t *testing.T) {
	h := imageCLI(t)
	marked := false
	mark := func() { marked = true }
	if _, err := h.c.makeImages(context.Background(), madeOf(pngData), imageIn{Prompt: "x", Path: "a.png", From: []string{"none.png"}}, mark); err == nil || !marked {
		t.Fatalf("%v marked=%v", err, marked)
	}
	marked = false
	if _, err := h.c.makeImages(context.Background(), madeOf(pngData), imageIn{Prompt: "x", Path: "a.txt"}, mark); err == nil || marked {
		t.Fatalf("%v marked=%v", err, marked)
	}
}

// 21/12, Antonio: an image made in a chat is ours at 1K, never a size the
// agent chose (it took 2K unasked); a size it still sends is not obeyed.
func TestImagesChatSize(t *testing.T) {
	h := imageCLI(t)
	model := madeOf(pngData)
	if _, err := h.c.makeImages(context.Background(), model, imageIn{Prompt: "x", Path: "a.png"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := model.maker.(*fakeMaker).last.Size; got != "1K" {
		t.Fatalf("size %q", got)
	}
	var in imageIn
	if err := json.Unmarshal([]byte(`{"prompt":"x","path":"a.png","size":"4K"}`), &in); err != nil {
		t.Fatal(err)
	}
	if req, err := h.c.imageRequest(context.Background(), imageModel{edits: true}, in, nil); err != nil || req.Size != "1K" {
		t.Fatalf("%q %v", req.Size, err)
	}
}

// 21/12 (audit): an image open beside the chat past MaxImageBytes, a 2K
// one made here, is shown the model at its bounds, said by its own type;
// to a model that does not see, only said.
func TestOpenLargeImageShown(t *testing.T) {
	data := photoPNG(t, 2048, 1536)
	p := filepath.Join(t.TempDir(), "gatto.png")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	a := artifact.Artifact{Path: p}
	text, parts := describeImage(a, int64(len(data)), true)
	if len(parts) != 1 || !strings.Contains(text, "image/png") || !strings.Contains(text, "shown to you") {
		t.Fatalf("%q %d", text, len(parts))
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(parts[0].Data))
	if err != nil || c.Width != picture.ModelSide || agent.CheckImage(parts[0].MIME, parts[0].Data) != nil {
		t.Fatalf("%+v %v", c, err)
	}
	if _, parts := describeImage(a, int64(len(data)), false); len(parts) != 0 {
		t.Fatal("shown to a model that does not see")
	}
}

// Regression: imagePart bounds the read to maxOpenImage so a file that grows
// after stat is refused rather than read whole into memory.
func TestImagePartBoundedRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "grew.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxOpenImage + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := imagePart(artifact.Artifact{Path: p}, 100, true); ok {
		t.Fatal("expected imagePart to refuse file that grew past maxOpenImage")
	}
}

// The model is told to say how many images it will make; one that does not
// has its image all the same.
func TestSetIsAskedFor(t *testing.T) {
	tool := agent.NewTool("x", "X.", func(_ context.Context, in imageIn) (string, error) { return in.Path, nil })
	var doc struct {
		Required   []string
		Properties map[string]any
	}
	if err := json.Unmarshal(tool.Spec().InputSchema, &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Required, []string{"set", "prompt", "path"}) || doc.Properties["set"] == nil {
		t.Fatalf("%v", doc.Required)
	}
	if out, err := tool.Call(context.Background(), json.RawMessage(`{"prompt":"x","path":"a.png"}`)); err != nil || out.Content != "a.png" {
		t.Fatalf("%+v %v", out, err)
	}
}

// An image asked for without its aspect has the one its set says; one that
// failed is still to make, and another set starts anew.
func TestAnImagesAspectIsItsSets(t *testing.T) {
	var s imageSets
	set := []string{"16:9", "2:3", "1:1"}
	next := func(run string, in imageIn, err error) string {
		got := s.aspect(run, in)
		s.done(run, in, err)
		return got
	}
	for i, x := range []struct {
		run  string
		in   imageIn
		err  error
		want string
	}{
		{"r", imageIn{Set: set}, nil, "16:9"},
		{"r", imageIn{Set: set}, context.Canceled, "2:3"},
		{"other", imageIn{Set: set}, nil, "16:9"},
		{"r", imageIn{Set: set, Aspect: "3:4"}, nil, "3:4"},
		{"r", imageIn{Set: set}, nil, "1:1"},
		{"r", imageIn{Set: set}, nil, "16:9"}, // the same set once more
		{"r", imageIn{Set: []string{"2:3"}}, nil, "2:3"},
		{"r", imageIn{Set: []string{"wide", "2:3"}}, nil, ""},
		{"r", imageIn{Set: []string{"wide", "2:3"}}, nil, "2:3"},
		{"r", imageIn{}, nil, ""},
	} {
		if got := next(x.run, x.in, x.err); got != x.want {
			t.Errorf("%d: %q, want %q", i, got, x.want)
		}
	}
}

// When more than 64 runs accumulate, only the oldest entry is evicted so
// recent active runs keep their place, and completed sets are removed.
func TestImageSetsEvictsOldestNotActive(t *testing.T) {
	var s imageSets
	in := imageIn{Set: []string{"16:9", "2:3"}}
	for i := range 65 {
		s.done(fmt.Sprintf("r%d", i), in, nil)
	}
	s.done("active", in, nil)
	for i := 65; i <= 70; i++ {
		s.done(fmt.Sprintf("r%d", i), in, nil)
	}
	if len(s.runs) > 64 {
		t.Fatalf("runs grew to %d, want <= 64", len(s.runs))
	}
	if got := s.aspect("active", in); got != "2:3" {
		t.Fatalf("active aspect = %q, want %q", got, "2:3")
	}
	s.done("active", in, nil)
	if _, ok := s.runs["active"]; ok {
		t.Fatal("completed set was not removed from runs")
	}
}
