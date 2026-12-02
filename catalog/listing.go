// listing.go: a provider's own list of its models
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package catalog

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// Format is how a provider's list of models reads.
type Format string

// The formats of the providers' lists.
const (
	FormatOpenAI     Format = "openai"     // {"data":[{"id","created"}]}: OpenAI and the compatible ones
	FormatAnthropic  Format = "anthropic"  // /v1/models, with capabilities
	FormatMistral    Format = "mistral"    // OpenAI's shape, with capabilities
	FormatGoogle     Format = "google"     // Gemini's own /v1beta/models
	FormatElevenLabs Format = "elevenlabs" // a bare array of voices' models
	FormatOllama     Format = "ollama"     // /api/tags
)

// Listed is a model as its provider lists it. Known are the capabilities
// the provider declares, present or not; Caps those of them it has. Hint
// are capabilities the list suggests without declaring them, used only
// when no other source knows the model.
type Listed struct {
	ID            string
	Title         string
	Caps          Set
	Known         Set
	Hint          Set
	ContextWindow int
	created       int64
}

// ParseListing reads a provider's list of models, newest first when the
// list dates them. Names are bounded and repeated ones kept once.
func ParseListing(f Format, body []byte) ([]Listed, error) {
	parse, ok := parsers[f]
	if !ok {
		return nil, errors.New(ErrCatalog, "no model list format "+string(f))
	}
	out, err := parse(body)
	if err != nil {
		return nil, errors.Wrap(err, ErrCatalog, "the provider's list of models is not one")
	}
	if len(out) > maxModels {
		return nil, errors.New(ErrCatalog, "the provider's list of models is too long")
	}
	return clean(out), nil
}

var parsers = map[Format]func([]byte) ([]Listed, error){
	FormatOpenAI: parseOpenAI, FormatAnthropic: parseAnthropic, FormatMistral: parseMistral,
	FormatGoogle: parseGoogle, FormatElevenLabs: parseElevenLabs, FormatOllama: parseOllama,
}

// clean drops empty, overlong and repeated names and sorts newest first,
// keeping the list's order among models of the same date.
func clean(in []Listed) []Listed {
	seen := map[string]bool{}
	out := in[:0]
	for _, m := range in {
		if !goodID(m.ID) || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		m.Title = bound(m.Title)
		m.ContextWindow = max(m.ContextWindow, 0)
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b Listed) int { return cmp.Compare(b.created, a.created) })
	return out
}

// bound is a title as it can be shown: too long, or with a character
// that is not text, it is none.
func bound(s string) string {
	if len(s) > maxName || !printable(s) {
		return ""
	}
	return s
}

// goodID: a model's name from a list is not empty, not too long, and only
// text: no control or invisible formatting character that would move a
// terminal's cursor or reorder what the app shows.
func goodID(id string) bool {
	return id != "" && len(id) <= maxName && printable(id)
}

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// parseOpenAI reads OpenAI's {"data":[…]}, or the bare list some
// compatible servers answer (Together's).
func parseOpenAI(body []byte) ([]Listed, error) {
	var list struct {
		Data []struct {
			ID      string `json:"id"`
			Created int64  `json:"created"`
		} `json:"data"`
	}
	target := any(&list)
	if trimmed := bytes.TrimLeft(body, " \t\r\n"); len(trimmed) > 0 && trimmed[0] == '[' {
		target = &list.Data
	}
	if err := json.Unmarshal(body, target); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list.Data))
	for _, m := range list.Data {
		out = append(out, Listed{ID: m.ID, created: m.Created})
	}
	return out, nil
}

type supported struct {
	Supported bool `json:"supported"`
}

type anthropicModel struct {
	ID           string `json:"id"`
	Title        string `json:"display_name"`
	CreatedAt    string `json:"created_at"`
	Lifecycle    string `json:"lifecycle"`
	MaxInput     int    `json:"max_input_tokens"`
	Capabilities *struct {
		Image       supported `json:"image_input"`
		PDF         supported `json:"pdf_input"`
		ServerTools struct {
			WebSearch supported `json:"web_search"`
		} `json:"server_tools"`
	} `json:"capabilities"`
}

// parseAnthropic: the list declares images, PDF and web search; every
// model writes text. Retired models are left out.
func parseAnthropic(body []byte) ([]Listed, error) {
	var list struct {
		Data []anthropicModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list.Data))
	for _, m := range list.Data {
		if m.Lifecycle == "retired" {
			continue
		}
		l := Listed{ID: m.ID, Title: m.Title, ContextWindow: m.MaxInput, created: unix(m.CreatedAt)}
		l.Known, l.Caps = SetOf(Text), SetOf(Text)
		if c := m.Capabilities; c != nil {
			l.Known |= SetOf(Images, PDF, WebSearch)
			l.Caps |= flags(map[Capability]bool{Images: c.Image.Supported, PDF: c.PDF.Supported, WebSearch: c.ServerTools.WebSearch.Supported})
		}
		out = append(out, l)
	}
	return out, nil
}

func unix(rfc3339 string) int64 {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func flags(m map[Capability]bool) Set {
	var s Set
	for c, on := range m {
		if on {
			s |= SetOf(c)
		}
	}
	return s
}

type mistralModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Created  int64  `json:"created"`
	Context  int    `json:"max_context_length"`
	Archived bool   `json:"archived"`
	Caps     struct {
		Chat       bool `json:"completion_chat"`
		Vision     bool `json:"vision"`
		Transcribe bool `json:"audio_transcription"`
		Speech     bool `json:"audio_speech"`
		Embedding  bool `json:"embedding"`
	} `json:"capabilities"`
}

// parseMistral: the list declares chat, vision, transcription, speech
// and embeddings. Archived fine-tunings are left out.
func parseMistral(body []byte) ([]Listed, error) {
	var list struct {
		Data []mistralModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list.Data))
	for _, m := range list.Data {
		if m.Archived {
			continue
		}
		c := m.Caps
		out = append(out, Listed{
			ID: m.ID, Title: m.Name, ContextWindow: m.Context, created: m.Created,
			Known: SetOf(Text, Images, Transcribe, Speech, Embed),
			Caps:  flags(map[Capability]bool{Text: c.Chat, Images: c.Vision, Transcribe: c.Transcribe, Speech: c.Speech, Embed: c.Embedding}),
		})
	}
	return out, nil
}

// parseGoogle: Gemini's own list says only how a model is called.
// embedContent is declared (embeddings); generateContent suggests text,
// predict images and predictLongRunning video, for models no other
// source knows.
func parseGoogle(body []byte) ([]Listed, error) {
	var list struct {
		Models []struct {
			Name    string   `json:"name"`
			Title   string   `json:"displayName"`
			Input   int      `json:"inputTokenLimit"`
			Methods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list.Models))
	for _, m := range list.Models {
		l := Listed{ID: strings.TrimPrefix(m.Name, "models/"), Title: m.Title, ContextWindow: m.Input, Known: SetOf(Embed)}
		l.Caps = flags(map[Capability]bool{Embed: slices.Contains(m.Methods, "embedContent")})
		l.Hint = flags(map[Capability]bool{
			Text:     slices.Contains(m.Methods, "generateContent"),
			ImageGen: slices.Contains(m.Methods, "predict"),
			VideoGen: slices.Contains(m.Methods, "predictLongRunning"),
		})
		out = append(out, l)
	}
	return out, nil
}

// parseElevenLabs: the list declares speech; it holds the voice models
// only (transcription's come from the rules).
func parseElevenLabs(body []byte) ([]Listed, error) {
	var list []struct {
		ID     string `json:"model_id"`
		Name   string `json:"name"`
		Speech bool   `json:"can_do_text_to_speech"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list))
	for _, m := range list {
		out = append(out, Listed{ID: m.ID, Title: m.Name, Known: SetOf(Speech), Caps: flags(map[Capability]bool{Speech: m.Speech})})
	}
	return out, nil
}

// parseOllama: a local server's models, with nothing declared.
func parseOllama(body []byte) ([]Listed, error) {
	var list struct {
		Models []struct {
			Name     string `json:"name"`
			Modified string `json:"modified_at"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := make([]Listed, 0, len(list.Models))
	for _, m := range list.Models {
		out = append(out, Listed{ID: m.Name, created: unix(m.Modified)})
	}
	return out, nil
}
