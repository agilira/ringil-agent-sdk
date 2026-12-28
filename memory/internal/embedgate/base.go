// base.go: how near two texts are, whatever the model
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package embedgate

import (
	"context"
	"math"
)

// MinNear is the nearness (Near.To) a memory found only by meaning must
// reach. Measured on 28/12 with 45 memories and 72 requests, Italian and
// English, half of them kept aside for the check: from 0.24 up,
// gemini-embedding-2 found 39 of the 41 memories wanted and none for the
// 33 requests no memory is about; qwen3-embedding:0.6b 37, and 2 of the 33.
const MinNear = 0.24

// Base is what every vector of a model has in common: the mean of the
// questions and of the texts below, about nothing in particular. A model
// puts all it reads in one corner (gemini-embedding-2: "ciao" and a bakery's
// closing day have a cosine of 0.63, more than many pairs that belong
// together): measured from that corner, what is left is what they say.
type Base struct{ Query, Text []float32 }

var (
	anyQueries = []string{"ciao", "grazie", "Fammi una pagina", "Scrivi un testo", "Che ore sono?",
		"Hello, can you help me?", "Correggi questo errore", "Crea un'immagine", "Quanto fa due più due?", "Riassumi questo documento"}
	anyTexts = []string{"Il gatto dorme sul divano.", "La riunione è alle tre.", "The bridge was built in 1920.", "Il fiume attraversa la città.",
		"Preferisce il tè al caffè.", "La fattura è stata spedita.", "The report has twelve pages.", "Mario Bianchi abita a Verona."}
)

// Base asks the model for its base, once for each model: the caller keeps
// it. False while resting or when a call fails, as Embed.
func (g *Gate) Base(ctx context.Context) (Base, bool) {
	texts := make(chan []float32, 1)
	go func() { texts <- g.mean(ctx, anyTexts, false) }()
	b := Base{Query: g.mean(ctx, anyQueries, true), Text: <-texts}
	return b, len(b.Query) > 0 && len(b.Query) == len(b.Text)
}

// mean is the mean direction of the vectors of texts; nil for a failure.
func (g *Gate) mean(ctx context.Context, texts []string, query bool) []float32 {
	vecs, ok := g.Embed(ctx, texts, query)
	if !ok || len(vecs) == 0 {
		return nil
	}
	sum := make([]float64, len(vecs[0]))
	for _, v := range vecs {
		n := norm(v)
		if len(v) != len(sum) || n == 0 || !Finite(v) {
			return nil
		}
		for i, x := range v {
			sum[i] += float64(x) / n
		}
	}
	out := make([]float32, len(sum))
	for i, x := range sum {
		out[i] = float32(x / float64(len(vecs)))
	}
	return out
}

// Finite: v holds numbers alone, no NaN nor infinity.
func Finite(v []float32) bool {
	n := norm(v)
	return !math.IsNaN(n) && !math.IsInf(n, 0)
}

func norm(v []float32) float64 {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	return math.Sqrt(n)
}

// Near measures texts against one question.
type Near struct {
	q, text       []float32 // the question from its base; the texts' base
	size          float64   // q's
	qText, square float64   // q by the texts' base, that base by itself
}

// Fits: the base is of vectors as long as q (another size asked of the
// same model makes it anew).
func (b Base) Fits(q []float32) bool {
	return len(q) > 0 && len(b.Query) == len(q) && len(b.Text) == len(q)
}

// To measures against the question q, which b fits.
func (b Base) To(q []float32) Near {
	n := Near{q: make([]float32, len(q)), text: b.Text}
	size := norm(q)
	if size == 0 {
		return n
	}
	for i, x := range q {
		n.q[i] = float32(float64(x)/size) - b.Query[i]
		n.qText += float64(n.q[i]) * float64(b.Text[i])
		n.square += float64(b.Text[i]) * float64(b.Text[i])
	}
	n.size = norm(n.q)
	return n
}

// Of is how near the text of vector v is to the question:
// the cosine of the two from their bases, -1 to 1; false for vectors that
// say nothing, or of another length.
func (n Near) Of(v []float32) (float64, bool) {
	size := norm(v)
	if len(v) != len(n.q) || size == 0 {
		return 0, false
	}
	var byQ, byText float64
	for i, x := range v {
		byQ += float64(x) * float64(n.q[i])
		byText += float64(x) * float64(n.text[i])
	}
	left := 1 - 2*byText/size + n.square // the text's own size from its base, squared
	if !(left > 1e-9) ||                 // also NaN, of a vector not finite
		!(n.size >= 1e-6) { // also NaN, of a query vector not finite
		return 0, false
	}
	return (byQ/size - n.qText) / (math.Sqrt(left) * n.size), true
}
