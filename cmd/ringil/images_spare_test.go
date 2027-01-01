// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/cmd/ringil/internal/providers"
	"github.com/agilira/ringil-agent-sdk/pathsec"
	"github.com/agilira/ringil-agent-sdk/provider/fake"
	"github.com/agilira/ringil-agent-sdk/serve"
	"github.com/agilira/ringil-agent-sdk/tools/files"
)

// makesImages gives a run that makes images, and how many were paid.
func makesImages(t *testing.T) (dir string, make func(in imageIn) error, paid func() int) {
	t.Helper()
	h := imageCLI(t)
	dir = filepath.Join(h.dir, "site") // beside the harness's own files, which name the images
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ws, err := files.New(files.Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	h.c.ws = ws
	var mu sync.Mutex
	n := 0
	m := imageModel{ref: providers.Ref{Provider: "google", Model: "a"}, maker: makerFunc(func(context.Context, agent.ImageRequest) (*agent.ImageResult, error) {
		mu.Lock()
		defer mu.Unlock()
		n++
		return &agent.ImageResult{Images: []agent.Part{{Type: agent.PartImage, MIME: "image/png", Data: pngData}}}, nil
	})}
	return dir, func(in imageIn) error {
			_, err := h.c.makeImages(context.Background(), m, in, nil)
			return err
		}, func() int {
			mu.Lock()
			defer mu.Unlock()
			return n
		}
}

func page(t *testing.T, dir, name string, images ...string) {
	t.Helper()
	var b strings.Builder
	for _, i := range images {
		b.WriteString(`<img src="img/` + i + `">`)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func forPage(i int) imageIn { return imageIn{Prompt: "x", Path: fmt.Sprintf("img/f%d.png", i)} }

// 27/12: six images in a page, "I make a couple again", and eight more
// were made and paid, none put in it.
func TestImagesMadeAgainEnd(t *testing.T) {
	dir, one, paid := makesImages(t)
	for i := range 6 {
		if err := one(forPage(i)); err != nil {
			t.Fatal(i, err)
		}
	}
	page(t, dir, "index.html", "f0.png", "f1.png", "f2.webp", "f3.png", "f4.png", "f5.png")
	if err := errors.Join(one(forPage(6)), one(forPage(7))); err != nil {
		t.Fatal(err)
	}
	err := one(forPage(8))
	if err == nil || !strings.Contains(err.Error(), "f6.png, f7.png") || strings.Contains(err.Error(), "f0.png") {
		t.Fatal(err)
	}
	// the two in place of two others: those are left over now
	page(t, dir, "index.html", "f6.png", "f7.png", "f2.png", "f3.png", "f4.png", "f5.png")
	if one(forPage(20)) == nil {
		t.Fatal("made again without end, two at a time")
	}
	if paid() != 8 {
		t.Fatalf("%d paid", paid())
	}
}

// Who asks for a page of many images has them: those in it never count.
func TestImagesAPageTakesAreNotBounded(t *testing.T) {
	dir, one, paid := makesImages(t)
	var in []string
	for i := range 30 {
		if err := one(forPage(i)); err != nil {
			t.Fatal(i, err)
		}
		in = append(in, fmt.Sprintf("f%d.png", i))
		page(t, dir, "index.html", in...)
	}
	if paid() != 30 {
		t.Fatal(paid())
	}
}

func TestImagesBeforeAPage(t *testing.T) {
	_, one, paid := makesImages(t)
	for i := range 12 {
		if err := one(forPage(i)); (err == nil) != (i < maxSpareBefore) {
			t.Fatalf("image %d: %v", i, err)
		}
	}
	if paid() != maxSpareBefore {
		t.Fatal(paid())
	}
}

// By themselves they are what was asked for: many, not without end; and
// not held by those of a page.
func TestImagesAlone(t *testing.T) {
	dir, one, _ := makesImages(t)
	page(t, dir, "index.html")
	for i := range 3 {
		if err := one(forPage(i)); (err == nil) != (i < 2) {
			t.Fatal(i, err)
		}
	}
	for i := range maxAlone + 2 {
		if err := one(imageIn{Prompt: "x", Path: fmt.Sprintf("p%d.png", i), Alone: true}); (err == nil) != (i < maxAlone-2) {
			t.Fatalf("image %d: %v", i, err)
		}
	}
}

// Asked for all at once, no more are paid than one after the other.
func TestImagesAtOnce(t *testing.T) {
	dir, one, paid := makesImages(t)
	page(t, dir, "index.html")
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() { _ = one(forPage(i)) })
	}
	wg.Wait()
	if paid() != maxSpareInPage {
		t.Fatalf("%d paid", paid())
	}
}

// One that failed was not made; another run counts its own.
func TestSpareImagesFailedAndRuns(t *testing.T) {
	var s spareImages
	dir := t.TempDir()
	page(t, dir, "index.html")
	for range 5 {
		done, err := s.take(spareKey{"one", dir}, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		done(0, nil)
	}
	for i := range 3 {
		done, err := s.take(spareKey{"one", dir}, 1, 0)
		if (err == nil) != (i < 2) {
			t.Fatal(i, err)
		}
		if err == nil {
			done(1, []string{filepath.Join(dir, fmt.Sprintf("a%d.png", i))})
		}
	}
	if _, err := s.take(spareKey{"two", dir}, 1, 0); err != nil {
		t.Fatal(err)
	}
}

func TestNamesImage(t *testing.T) {
	for _, x := range []struct {
		text, img string
		want      bool
	}{
		{`src="img/hero.png"`, "hero.png", true}, {`url(hero.webp)`, "hero.png", true}, {`hero@2x.webp`, "hero.png", true}, {`Hero.PNG`, "hero.png", true},
		{`superhero.png`, "hero.png", false}, {`hero-2.png`, "hero.png", false}, {`my-hero.png my/hero.jpg`, "hero.png", true}, {`the hero`, "hero.png", false},
		{`our hero. He`, "hero.png", false}, {`line-height:1.5`, "1.png", false}, {`src="1.png"`, "1.png", true},
		{`src="torta%20nera.png"`, "torta nera.png", true}, {`l&#39;uovo.png`, "l'uovo.png", true}, {`pane &amp; vino.png`, "pane & vino.png", true},
		{`caff\u00e8.png`, "caffè.png", true}, {`caff%c3%a8.png`, "caffè.png", true}, {"caffe\u0300.png", "caffè.png", true},
		{"`img/f${i}.png`", "f7.png", true}, {`'img/f' + i + '.png'`, "f7.png", true}, {`{{ range }}img/f{{ . }}.png`, "f7.png", true},
		{`p{margin:0}`, "p1.png", false}, {`100%`, "a.png", false},
	} {
		if namesImage(plainText(x.text), "/x/"+x.img) != x.want {
			t.Errorf("%q names %q: not %v", x.text, x.img, x.want)
		}
	}
}

// Four at once are four, however many calls ask for them together.
func TestImagesSeveralAtOnce(t *testing.T) {
	for _, x := range []struct {
		page, alone bool
		most        int
	}{{true, false, maxSpareInPage}, {false, false, maxSpareBefore}, {false, true, maxAlone}} {
		s, key := &spareImages{}, spareKey{turn: "one"}
		if !x.alone {
			key.work = t.TempDir()
		}
		if x.page {
			page(t, key.work, "index.html")
		}
		var wg sync.WaitGroup
		var paid atomic.Int64
		for range 30 {
			wg.Go(func() {
				if done, err := s.take(key, 4, 0); err == nil {
					paid.Add(4)
					done(4, []string{"/x/a.png", "/x/b.png", "/x/c.png", "/x/d.png"})
				}
			})
		}
		wg.Wait()
		if n := int(paid.Load()); n != x.most/4*4 {
			t.Errorf("%+v: %d paid", x, n)
		}
	}
}

func TestImagesTooManyInOneCall(t *testing.T) {
	dir, one, _ := makesImages(t)
	page(t, dir, "index.html")
	if err := one(imageIn{Prompt: "x", Path: "img/a.png", Count: 4}); err == nil || !strings.Contains(err.Error(), "Make 2 at most") {
		t.Fatal(err)
	}
}

// The images a page shows leave room for those by themselves.
func TestImagesShownLeaveRoom(t *testing.T) {
	var s spareImages
	dir := t.TempDir()
	page(t, dir, "index.html", "a.png")
	for i := range maxAlone + 5 {
		done, err := s.take(spareKey{"one", dir}, 1, 0)
		if err != nil {
			t.Fatal(i, err)
		}
		done(1, []string{filepath.Join(dir, "a.png")})
	}
	if _, err := s.take(spareKey{turn: "one"}, 4, 0); err != nil {
		t.Fatal(err)
	}
}

// Those by themselves are counted with the page's; paid and not saved, too.
func TestImagesCountedOnce(t *testing.T) {
	var s spareImages
	dir := t.TempDir()
	for i := range 8 {
		if done, err := s.take(spareKey{"one", dir}, 1, 0); err == nil {
			done(1, nil) // paid, lost
		} else {
			t.Fatal(i, err)
		}
	}
	if _, err := s.take(spareKey{"one", dir}, 1, 0); err == nil {
		t.Fatal("paid and lost without end")
	}
	n := 0
	for range maxAlone {
		if done, err := s.take(spareKey{turn: "one"}, 1, 0); err == nil {
			n++
			done(1, []string{"/x/a.png"})
		}
	}
	if n != maxAlone-8 {
		t.Fatalf("%d more by themselves", n)
	}
}

// A brief is no page yet; a file too big to read may show them all.
func TestImagesBesideNotes(t *testing.T) {
	dir := t.TempDir()
	page(t, dir, "brief.md")
	if _, is, whole := notShown(nil, dir); is || !whole {
		t.Fatal(is, whole)
	}
	if err := os.WriteFile(filepath.Join(dir, "big.html"), make([]byte, maxReadBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, is, whole := notShown(nil, dir); !is || whole {
		t.Fatal(is, whole)
	}
}

// Moved in the turn, under another name, and in the page: they are in it.
func TestImagesMovedAreStillCountedRight(t *testing.T) {
	var s spareImages
	dir := pathsec.Real(t.TempDir())
	key, moved := spareKey{"one", dir}, map[string]string{}
	for i := range 6 {
		done, err := s.take(key, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(dir, fmt.Sprintf("f%d.png", i))
		done(1, []string{at})
		moved[at] = filepath.Join(dir, "foto", fmt.Sprintf("gusto-%c.png", 'a'+i))
	}
	s.follow(moved)
	page(t, dir, "index.html", "gusto-a.png", "gusto-b.png", "gusto-c.png", "gusto-d.png", "gusto-e.png", "gusto-f.png")
	if _, err := s.take(key, 2, 0); err != nil {
		t.Fatal(err)
	}
}

// What the user asked for they have, and a couple made again; what they
// did not is bounded.
func TestImagesAsked(t *testing.T) {
	chat := []judged{{N: 1, Who: whoUser, Said: "Fammi 40 foto per il catalogo"}, {N: 2, Who: "ringil", Said: "Ne faccio 90"}}
	for _, x := range []struct {
		a    imagesForm
		want int
	}{
		{imagesForm{Message: 1, Count: 40}, 40}, {imagesForm{Message: 2, Count: 90}, 0}, {imagesForm{Count: 40}, 0},
		{imagesForm{Message: 1, Many: true}, manyImages}, {imagesForm{Message: 1}, 0}, {imagesForm{Message: 1, Count: 9999}, mostImages}, {imagesForm{Message: 1, Count: -3}, 0},
	} {
		if got := x.a.many(chat); got != x.want {
			t.Errorf("%+v: %d", x.a, got)
		}
	}
	var s spareImages
	dir := t.TempDir()
	for i := range 45 {
		done, err := s.take(spareKey{"one", dir}, 1, 40)
		if (err == nil) != (i < 42) {
			t.Fatal(i, err)
		}
		if err == nil {
			done(1, []string{fmt.Sprintf("/x/a%d.png", i)})
		}
	}
}

// The judge is asked at the bound alone, once in a run; what it cannot
// say is no number.
func TestImagesAskedOfTheJudge(t *testing.T) {
	judge := fake.New(fake.Reply("no"), fake.Reply("no"), fake.Reply(saidJSON(imagesForm{Message: 2, Count: 12})))
	c := newHarness(t, "").c
	c.runConversation, c.answers, c.server, c.judge, c.noJudge = "c-1", &userAnswers{}, &serve.Server{}, judge, false
	c.answers.add("c-1", answeredCall{tool: "x", input: "{}", yes: true, words: "fammi 12 foto"})
	for i, want := range []int{0, 12, 12} {
		if got := c.imagesAsked(t.Context(), "one"); got != want {
			t.Fatalf("%d: %d, want %d", i, got, want)
		}
	}
	if n := len(judge.Requests()); n != 3 {
		t.Fatalf("%d requests", n)
	}
	if c.automating = true; c.imagesAsked(t.Context(), "two") != 0 {
		t.Fatal("nobody asks in an automation")
	}
}
