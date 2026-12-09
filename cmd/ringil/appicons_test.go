// appicons_test.go: the project icons found by meaning
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every icon the app offers has its words, and no words are for an icon
// it does not offer.
func TestIconWordsAreTheAppIcons(t *testing.T) {
	src, err := os.ReadFile("../../app/src/projectIcons.ts")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	body = body[strings.Index(body, "projectIcons: Record"):strings.Index(body, "export const projectIconNames")]
	var app []string
	for _, m := range regexp.MustCompile(`(?m)^  "?([a-z][a-z0-9-]*)"?: \[`).FindAllStringSubmatch(body, -1) {
		app = append(app, m[1])
	}
	var ours []string
	for n := range iconWords {
		ours = append(ours, n)
	}
	slices.Sort(app)
	slices.Sort(ours)
	if len(app) < 50 || !slices.Equal(app, ours) {
		t.Fatalf("the app's icons %v\nthe words' %v", app, ours)
	}
}

// axisEmbedder puts a text on the axis of the first word it holds of its
// list: "pizza" and the restaurant's words on one, Instagram's on another.
type axisEmbedder struct {
	axes  [][]string
	calls int
	fail  bool
	model string
	short bool // answers one vector fewer than asked
}

func (f *axisEmbedder) Model() string { return "fake" + f.model }

func (f *axisEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	f.calls++
	if f.fail {
		return nil, errors.New("down")
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, len(f.axes)+1)
		v[len(f.axes)] = 0.1 // every text a little alike
		for a, words := range f.axes {
			for _, w := range words {
				if strings.Contains(strings.ToLower(t), w) {
					v[a] = 1
				}
			}
		}
		out[i] = v
	}
	if f.short {
		out = out[1:]
	}
	return out, nil
}

func TestIconSearch(t *testing.T) {
	emb := &axisEmbedder{axes: [][]string{{"pizza", "restaurant"}, {"instagram", "reels"}}}
	var x iconIndex
	got, err := x.search(context.Background(), emb, "pizza")
	if err != nil || !slices.Equal(got, []string{"utensils"}) {
		t.Fatalf("pizza: %v %v", got, err)
	}
	got, _ = x.search(context.Background(), emb, "reels")
	if !slices.Equal(got, []string{"instagram"}) {
		t.Fatalf("reels: %v", got)
	}
	// the icons made once: one call for them, then one a search
	if emb.calls != 3 {
		t.Fatalf("%d calls", emb.calls)
	}
	// nothing near: every icon alike, the first 9 by name
	got, _ = x.search(context.Background(), emb, "zzz")
	if len(got) != maxIconHits {
		t.Fatalf("nothing near: %v", got)
	}
}

// A model down leaves no vectors: the next search makes them.
func TestIconSearchAfterAFailure(t *testing.T) {
	emb := &axisEmbedder{axes: [][]string{{"pizza", "restaurant"}}, fail: true}
	var x iconIndex
	if _, err := x.search(context.Background(), emb, "pizza"); err == nil {
		t.Fatal("no error")
	}
	emb.fail = false
	if got, err := x.search(context.Background(), emb, "pizza"); err != nil || !slices.Equal(got, []string{"utensils"}) {
		t.Fatalf("%v %v", got, err)
	}
}

// Another model makes the vectors again: those of the first are not
// comparable with its.
func TestIconSearchAnotherModel(t *testing.T) {
	emb := &axisEmbedder{axes: [][]string{{"pizza", "restaurant"}}}
	var x iconIndex
	if _, err := x.search(context.Background(), emb, "pizza"); err != nil {
		t.Fatal(err)
	}
	emb.model = "-2"
	if _, err := x.search(context.Background(), emb, "pizza"); err != nil || emb.calls != 4 {
		t.Fatalf("%v, %d calls", err, emb.calls)
	}
}

// A model that answers fewer vectors than texts is an error, never a
// panic, and leaves none kept.
func TestIconSearchShortAnswer(t *testing.T) {
	emb := &axisEmbedder{axes: [][]string{{"pizza"}}, short: true}
	var x iconIndex
	if _, err := x.search(context.Background(), emb, "pizza"); err == nil || x.vectors != nil {
		t.Fatalf("%v, kept %d", err, len(x.vectors))
	}
}
