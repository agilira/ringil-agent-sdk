// images_test.go: generate_image's making, counting and saving
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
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
	if _, err := h.c.makeImages(context.Background(), imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: failed}, imageIn{Prompt: "a plate", Path: "cover.png"}, nil); err == nil || strings.Contains(err.Error(), "google") {
		t.Fatalf("made: %v", err)
	}
	made := &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}, Usage: agent.Usage{Cost: 0.02}}}
	if err := os.WriteFile(filepath.Join(h.dir, "cover.png"), []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := h.c.makeImages(context.Background(), imageModel{ref: providers.Ref{Provider: "google", Model: "b"}, maker: made}, imageIn{Prompt: "a plate", Path: "cover.png"}, nil)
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
	here := []imageModel{{ref: providers.Ref{Provider: "google", Model: "nano"}}, {ref: providers.Ref{Provider: "google", Model: "pro"}}}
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
		if m.ref.Model != c.want || ok != c.ok || (err != nil) != c.refused || (c.refused && !said) {
			t.Errorf("%q: %+v %v %v", c.chosen, m, ok, err)
		}
	}
}

// A model refusing says why; a path that is not an image's, or too many
// images to start from, are refused before any call.
func TestImagesRefused(t *testing.T) {
	h := imageCLI(t)
	refusing := &fakeMaker{res: &agent.ImageResult{Text: "I cannot."}, err: errors.New(agent.ErrMedia, "the model made no image. I cannot.")}
	model := imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: refusing}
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
	out, err := h.c.makeImages(context.Background(), imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: made}, imageIn{Prompt: "x", Path: "a.png"}, nil)
	if err != nil || !strings.Contains(out, "Made 1 of 2") || !strings.Contains(out, "(") || !strings.Contains(out, "others were not saved") {
		t.Fatalf("%q %v", out, err)
	}
}

// madeOf is a fake maker of one image, data.
func madeOf(data []byte) imageModel {
	return imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: &fakeMaker{res: &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: data}}}}}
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
		m := imageModel{ref: providers.Ref{Provider: "google", Model: "gpt-5"}, maker: &fakeMaker{res: &agent.ImageResult{Usage: u}, err: errors.New(code, "no")}}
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
		ref: providers.Ref{Provider: "replicate", Model: "black-forest-labs/flux-schnell"},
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

// An image asked for without its aspect has its set's, when that is one; of
// a mixed set it is asked, never paid for at a guess.
func TestAnImagesAspectIsItsSets(t *testing.T) {
	for i, x := range []struct {
		in   imageIn
		want string
		asks bool
	}{
		{imageIn{Set: []string{"16:9", "2:3"}, Aspect: "3:4"}, "3:4", false},
		{imageIn{Set: []string{"2:3", "2:3"}}, "2:3", false},
		{imageIn{Set: []string{"16:9", "2:3"}}, "", true},
		{imageIn{Set: []string{"wide"}}, "", false},
		{imageIn{}, "", false},
	} {
		if got, err := setAspect(x.in); got != x.want || (err != nil) != x.asks {
			t.Errorf("%d: %q %v, want %q", i, got, err, x.want)
		}
	}
}

// The images of one answer are made together, so many at once and no more,
// each saved under its own name (28/12: six in a row took a minute and a
// half).
func TestImagesAreMadeTogether(t *testing.T) {
	h := imageCLI(t)
	var mu sync.Mutex
	going, most := 0, 0
	full := make(chan struct{})
	model := imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: makerFunc(func(ctx context.Context, _ agent.ImageRequest) (*agent.ImageResult, error) {
		mu.Lock()
		if going++; going > most {
			if most = going; most == imagesAtOnce {
				close(full)
			}
		}
		mu.Unlock()
		select {
		case <-full:
		case <-time.After(10 * time.Second):
		}
		mu.Lock()
		going--
		mu.Unlock()
		return &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}, Usage: agent.Usage{Cost: 0.01}}, nil
	})}
	guard, line := &editGuard{}, &imageLine{}
	const all = imagesAtOnce + 2
	var wg sync.WaitGroup
	for range all {
		wg.Go(func() {
			if _, err := h.c.oneImage(t.Context(), model, imageIn{Prompt: "x", Path: "foto.png"}, guard, line); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if most != imagesAtOnce {
		t.Errorf("%d at once, want %d", most, imagesAtOnce)
	}
	if got, _ := filepath.Glob(filepath.Join(h.dir, "foto*.png")); len(got) != all {
		t.Errorf("saved %v", got)
	}
}

// One at a time when it must be seen what each cost, and when a wait is
// over: the run stopped.
func TestTheImageLine(t *testing.T) {
	l := &imageLine{}
	free, one := func(int) bool { return false }, func(int) bool { return true }
	leave, err := l.enter(t.Context(), one)
	if err != nil {
		t.Fatal("the first waits")
	}
	stopped, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := l.enter(stopped, one); err == nil {
		t.Fatal("two at once, told one at a time")
	}
	if _, err := l.enter(t.Context(), free); err != nil {
		t.Fatal(err)
	}
	next := make(chan error, 1)
	go func() {
		_, err := l.enter(t.Context(), func(going int) bool { return going > 1 })
		next <- err
	}()
	leave()
	if err := <-next; err != nil || l.going != 2 {
		t.Fatalf("%v, %d going", err, l.going)
	}
	for in, want := range map[string]bool{`{"path":"a.png"}`: false, `{"from":["a.png"]}`: true, `no`: true} {
		if startsFromOne(json.RawMessage(in)) != want {
			t.Errorf("%s: %v", in, !want)
		}
	}
}

// Near the month's limit the images are paid one at a time, so that the
// question comes before the one that passes it.
func TestNearTheMonthsLimit(t *testing.T) {
	for _, x := range []struct {
		limit, spent float64
		going        int
		want         bool
	}{{0, 99, 3, false}, {100, 1, 3, false}, {100, 99, 1, false}, {100, 99, 2, true}, {100, 100, 1, true}} {
		c := &cli{settings: &settings{}, spend: newLedger(t.TempDir())}
		c.settings.current.Store(&config{MonthlyLimit: x.limit})
		c.spend.Observe(agent.Event{Kind: agent.EventModel, Usage: agent.Usage{Cost: x.spent}})
		if got := c.nearLimit(x.going); got != x.want {
			t.Errorf("%+v: %v", x, got)
		}
		if c.spend.allow(x.limit); x.limit > 0 && c.nearLimit(3) {
			t.Errorf("%+v: held back after a yes", x)
		}
	}
}

// Images paid and lost: those going when the first is lost, and no more.
func TestLostImagesStop(t *testing.T) {
	g := &editGuard{}
	if g.losing(t.Context()) {
		t.Fatal("losing, nothing made")
	}
	g.done(t.Context(), imageIn{}, errors.New(errPaidLost, "x"))
	if !g.losing(t.Context()) || g.check(t.Context(), imageIn{}) != nil {
		t.Fatal("one lost: the next one waits, and may be made")
	}
	g.done(t.Context(), imageIn{}, errors.New(errPaidLost, "x"))
	if g.check(t.Context(), imageIn{}) == nil {
		t.Fatal("two lost: another was made")
	}
}

// An agent that makes one image of its set and waits is told of the
// others; none is told to one that asked for all, or gave no set.
func TestTheSetsImagesLeft(t *testing.T) {
	g, set := &editGuard{}, imageIn{Set: []string{"3:2", "1:1", "1:1", "1:1"}}
	twice := set
	twice.Count = 2
	for _, x := range []struct {
		in         imageIn
		sign, left int
	}{{set, 1, 3}, {twice, 1, 1}, {set, 1, 0}, {set, -1, 1}, {imageIn{}, 1, -1}, {imageIn{Set: []string{"1:1"}}, 1, 0}} {
		if g.begin(t.Context(), x.in, x.sign); g.left(t.Context(), x.in) != x.left {
			t.Errorf("%+v: %d left", x, g.left(t.Context(), x.in))
		}
	}
	if setLeft(0) != "" || setLeft(-1) != "" || !strings.Contains(setLeft(3), "3 are still to make") {
		t.Error(setLeft(3))
	}
}

func TestOneImageRollsBackBegunOnEarlyFailure(t *testing.T) {
	in := imageIn{Set: []string{"1:1", "1:1"}, Aspect: "1:1", Prompt: "x", Path: "a.png"}
	c := &cli{}
	guard, line := &editGuard{}, &imageLine{}

	// Fail in guard.check after guard.fail
	guard.fail(t.Context())
	if _, err := c.oneImage(t.Context(), imageModel{}, in, guard, line); err == nil {
		t.Fatal("expected guard.check error")
	}
	if got := guard.left(t.Context(), in); got != len(in.Set) {
		t.Fatalf("after guard.check failure left = %d, want %d", got, len(in.Set))
	}

	// Fail in line.enter with a canceled context while the line is held
	guard.done(t.Context(), in, errors.New(errPaidLost, "x"))
	leave, err := line.enter(t.Context(), func(int) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.oneImage(ctx, imageModel{}, in, guard, line); err != context.Canceled {
		t.Fatalf("expected context.Canceled from line.enter, got %v", err)
	}
	if got := guard.left(ctx, in); got != len(in.Set) {
		t.Fatalf("after line.enter failure left = %d, want %d", got, len(in.Set))
	}
}

func TestSetAspectErrorIsBounded(t *testing.T) {
	many := make([]string, 100)
	for i := range many {
		many[i] = "1:1"
	}
	many[1] = "16:9"
	_, err := setAspect(imageIn{Set: many})
	if !errors.HasCode(err, agent.ErrToolInput) {
		t.Fatalf("expected ErrToolInput, got %v", err)
	}
	if n := strings.Count(err.Error(), ","); n >= 25 {
		t.Fatalf("error reflected too many entries (%d commas): %s", n, err.Error())
	}
}
