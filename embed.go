// embed.go: turning text into vectors
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"context"
	"io"

	"github.com/agilira/go-errors"
)

// Embedder turns texts into vectors whose closeness reflects closeness of
// meaning. Implementations: provider/openai (any OpenAI-compatible
// /embeddings endpoint), or a local model behind the same interface.
type Embedder interface {
	// Embed returns one vector per text, in order, all of one length.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	// Model names the embedding model: vectors of different models are
	// not comparable, so stores keep it beside their vectors.
	Model() string
}

// QueryEmbedder is an Embedder for asymmetric models, which embed a
// question differently from the texts it should find (NVIDIA NIM,
// Cohere, Voyage, E5). Stores use EmbedQuery for searches when the
// embedder has it.
type QueryEmbedder interface {
	Embedder
	// EmbedQuery returns one vector per query, comparable with those
	// Embed returns for documents.
	EmbedQuery(ctx context.Context, queries []string) ([][]float32, error)
}

// ErrEmbed marks a failed embedding.
const ErrEmbed errors.ErrorCode = "EMBED_FAILED"

// Transcriber turns speech into text. Implementations: provider/openai
// (any OpenAI-compatible /audio/transcriptions endpoint: Whisper and its
// kin, hosted or local).
type Transcriber interface {
	// Transcribe returns what is said in audio, of the MIME type given
	// (audio/ogg, audio/mpeg, audio/wav, audio/webm, audio/mp4...).
	Transcribe(ctx context.Context, audio []byte, mime string) (string, error)
}

// Warmer is a Transcriber or Synthesizer that gets ready before it is
// called: its connection opened, so the first call does not pay for it
// (a dictation, on the microphone opening). Warm returns once ready, or
// when ctx ends; nothing comes of a failure but a first call as slow as
// without.
type Warmer interface {
	Warm(ctx context.Context)
}

// Warm warms v when it is a [Warmer].
func Warm(ctx context.Context, v any) {
	if w, ok := v.(Warmer); ok {
		w.Warm(ctx)
	}
}

// Synthesizer turns text into speech. Implementations: provider/openai
// (any OpenAI-compatible /audio/speech endpoint).
type Synthesizer interface {
	// Synthesize returns text spoken, and its MIME type.
	Synthesize(ctx context.Context, text string) (audio []byte, mime string, err error)
}

// SpeechStreamer is a Synthesizer whose audio can be played while it is
// still being made.
type SpeechStreamer interface {
	// SynthesizeStream returns text spoken, as it comes, and its MIME
	// type; the caller closes it. ctx ends it.
	SynthesizeStream(ctx context.Context, text string) (audio io.ReadCloser, mime string, err error)
}

// SpeechStream is s's speech as it comes, or all at once where s does not
// stream.
func SpeechStream(ctx context.Context, s Synthesizer, text string) (io.ReadCloser, string, error) {
	if st, ok := s.(SpeechStreamer); ok {
		return st.SynthesizeStream(ctx, text)
	}
	audio, mime, err := s.Synthesize(ctx, text)
	if err != nil {
		return nil, "", err
	}
	return io.NopCloser(bytes.NewReader(audio)), mime, nil
}
