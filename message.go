// message.go: conversation messages, tool calls and usage
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agilira/go-errors"
)

// ErrImage: an image the model APIs would not take.
const ErrImage errors.ErrorCode = "IMAGE"

// Role identifies who produced a [Message].
type Role string

// Roles of a conversation. The system prompt is not a message: it travels in
// [Request.System], so providers that want it separate get it separate and
// host context never leaks into the stored conversation.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
	// RoleSystem is an instruction from the host in the middle of the
	// conversation, with the authority of the system prompt: it comes
	// after the turn it concerns, so the system prompt and the history
	// before it stay as they were, and in the provider's cache. Providers
	// send it as their API allows (Claude: a mid-conversation system
	// message; OpenAI-compatible servers, many of which take a system
	// message only first: a marked user message).
	RoleSystem Role = "system"
)

// SystemText returns a mid-conversation system message holding text.
func SystemText(text string) Message {
	return Message{Role: RoleSystem, Parts: []Part{{Type: PartText, Text: text}}}
}

// ContextMemory is the Source of the memories recalled for a turn; the
// host's blocks have "host:" and their name (ContextBlock.Name).
const (
	ContextMemory = "memory"
	contextHost   = "host:"
	noticeSource  = "notice:"
)

// PartType identifies the kind of content a [Part] carries.
type PartType string

// Part types. Others (reasoning) will be added as new constants and
// fields; Part is a struct so that adding them does not break existing
// code.
const (
	// PartText is plain text.
	PartText PartType = "text"
	// PartImage is an image a user sent: MIME and Data. It is kept whole
	// in the conversation; [CheckImage] says which ones are accepted.
	PartImage PartType = "image"
	// PartDocument is a PDF: MIME and Data, checked by [CheckDocument].
	// It travels where images do (a tool's result, a user's message) and
	// is counted with them: kept for the latest turns, a note after.
	// Adapters whose model reads PDFs send it; the others leave it out
	// with a note.
	PartDocument PartType = "document"
	// PartVideo is a video: MIME and Data, checked by [CheckVideo]. It
	// travels and counts as images and documents do; adapters whose model
	// sees video send it inline (OpenRouter's video_url, Gemini's video),
	// the others leave it out with a note ([UnseenNote]).
	PartVideo PartType = "video"
	// PartAudio is a sound: MIME and Data, checked by [CheckAudio]. It
	// travels and counts as the other attachments do; adapters whose model
	// hears it send it inline in the formats their API takes (OpenAI's and
	// OpenRouter's input_audio, Gemini's audio), the others leave it out
	// with a note ([UnseenNote]).
	PartAudio PartType = "audio"
	// PartContext is text the host added to a user message, not the
	// user's words: the memories recalled for it and the run's context
	// (Config.Context). It goes to the model with the message and stays in
	// the conversation, as mature agents keep their reminders: the system
	// prompt and the history before it never change between turns, so the
	// provider's prompt cache keeps them. [Message.Text] leaves it out;
	// [Message.ModelText] includes it.
	//
	// Source says which: ContextMemory, or "host:" and the name of one of
	// the host's blocks (Config.Context). A turn adds only what is new:
	// memories not recalled earlier in the conversation, and each block
	// when it changed (as Claude Code adds its reminders), so the history
	// does not grow by the same text each turn.
	PartContext PartType = "context"
	// PartReasoning is what a model thought before it answered, as its
	// provider gave it: Text (possibly empty: Claude omits it by default),
	// and Signature, opaque, which the provider checks when the thinking
	// comes back to it; Redacted marks thinking the provider encrypted
	// whole (in Signature). Source names the provider that made it
	// ("anthropic", "openai:<model>"): providers send back only their own.
	// It is part of an assistant message, before its text; [Message.Text]
	// and [Message.ModelText] leave it out.
	PartReasoning PartType = "reasoning"
	// PartSearch is a web search the model ran by itself
	// (Request.WebSearch): Text is what it searched, Found the pages it
	// found. Part of an assistant message, before its text, which cites
	// them as links; adapters do not send it back, and [Message.Text] and
	// [Message.ModelText] leave it out. Make one with [SearchPart].
	PartSearch PartType = "search"
)

// webSearchName is the name of the host's web search tool: with one, the
// model's own search is not asked.
const webSearchName = "web_search"

// Page is a page a web search found.
type Page struct {
	Title string `json:"title,omitempty"`
	URL   string `json:"url"`
	// Site names the page's site when its link does not (a redirect): set
	// only from what the provider says of the site, never from the page's
	// own title, which its author writes (audit 03/12).
	Site string `json:"site,omitempty"`
}

// CiteSources is text followed by a link to each page that supports it,
// once each, named by its site: "… [9to5google.com](<https://…>)", as the
// app shows a source. An address that is not http(s), or has spaces or
// angle brackets, is left out.
func CiteSources(text string, pages []Page) string {
	var b strings.Builder
	b.WriteString(text)
	seen := map[string]bool{}
	for _, p := range pages {
		site, ok := sourceSite(p)
		if !ok || seen[p.URL] {
			continue
		}
		seen[p.URL] = true
		b.WriteString(" [")
		b.WriteString(site)
		b.WriteString("](<")
		b.WriteString(p.URL)
		b.WriteString(">)")
	}
	return b.String()
}

// Cite is a page a text cites, after its byte End: where the cited part
// ends (Gemini's citations say it).
type Cite struct {
	End  int
	Page Page
}

// CiteAt is text with each page it cites as a link right after the part
// it supports, as CiteSources writes them; a site once at each place (a
// sentence backed by two pages of one site has one chip). An End out of
// the text is its end; one inside a character, after it.
func CiteAt(text string, cites []Cite) string {
	at := map[int][]Page{}
	var places []int
	for _, c := range cites {
		end := placeAfter(text, c.End)
		if _, ok := at[end]; !ok {
			places = append(places, end)
		}
		at[end] = append(at[end], c.Page)
	}
	slices.Sort(places)
	var b strings.Builder
	from := 0
	for _, end := range places {
		b.WriteString(text[from:end])
		b.WriteString(CiteSources("", oneASite(at[end])))
		from = end
	}
	b.WriteString(text[from:])
	return b.String()
}

// placeAfter is where a citation ending at end goes: inside the text,
// after a character it falls in, and after the punctuation that closes
// the part (live 03/12: a chip before the full stop left it alone).
func placeAfter(text string, end int) int {
	end = min(max(end, 0), len(text))
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	for end < len(text) {
		r, n := utf8.DecodeRuneInString(text[end:])
		if !strings.ContainsRune(".,;:!?)]»\"'", r) {
			break
		}
		end += n
	}
	return end
}

// oneASite is pages with one page of each site.
func oneASite(pages []Page) []Page {
	var out []Page
	seen := map[string]bool{}
	for _, p := range pages {
		site, ok := sourceSite(p)
		if ok && !seen[site] {
			seen[site] = true
			out = append(out, p)
		}
	}
	return out
}

// sourceSite is the site a page is named by: its host, or its Site when
// that is a domain (a link through a redirect); not ok for a link that is
// not one (not http, spaces, angle brackets).
func sourceSite(p Page) (string, bool) {
	u, err := url.Parse(p.URL)
	if err != nil || !webLink(u, p.URL) {
		return "", false
	}
	site := u.Hostname()
	if len(p.Site) <= 253 && domainName.MatchString(p.Site) {
		site = p.Site
	}
	return strings.TrimPrefix(strings.ToLower(site), "www."), true
}

// webLink: link, parsed as u, is a whole web address of a site: http(s),
// valid text without spaces or angle brackets, its host a name or an
// address (url.Parse takes "evil](x)", which would break the link, audit
// 03/12).
func webLink(u *url.URL, link string) bool {
	if (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(link, " \t\r\n<>") || !utf8.ValidString(link) {
		return false
	}
	host := u.Hostname()
	return len(host) <= 253 && (domainName.MatchString(host) || net.ParseIP(host) != nil) // a DNS name at most
}

// domainName is a site's name ("blog.google").
var domainName = regexp.MustCompile(`^(?i)[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// SearchPart is a web search the model ran: what it searched and the
// pages found.
func SearchPart(query string, found []Page) Part {
	p := Part{Type: PartSearch, Text: query}
	for _, pg := range found {
		p.AddPage(pg)
	}
	return p
}

// maxFound bounds the pages kept of one search, far above any answer's.
const maxFound = 50

// maxWidget bounds a search's own rendering (Google's is a few KiB).
const maxWidget = 256 << 10

// SetWidget keeps the search's own rendering, HTML its provider wants shown
// as it is under the answer (Google's Search Suggestions); one too big is
// left out.
func (p *Part) SetWidget(html string) {
	if html == "" || len(html) > maxWidget {
		return
	}
	p.MIME, p.Data = "text/html", []byte(html)
}

// Widget is the search's own rendering, "" when it has none.
func (p Part) Widget() string {
	if p.Type != PartSearch || p.MIME != "text/html" {
		return ""
	}
	return string(p.Data)
}

// OwnSearch says whether an adapter with a search of its own uses it for
// req: WebSearch, and the conversation has no call of the host's
// web_search (audit 03/12: a call to a tool not sent, or one named as the
// provider's own, may be refused; the host's then goes on searching).
func OwnSearch(req *Request) bool {
	if !req.WebSearch {
		return false
	}
	for _, m := range req.Messages {
		for _, c := range m.Calls {
			if c.Name == webSearchName {
				return false
			}
		}
	}
	return true
}

// SearchTools are req's tools for an adapter with a search of its own:
// with OwnSearch, the host's web_search is left out, the model's own
// searching instead.
func SearchTools(req *Request) []ToolSpec {
	if !OwnSearch(req) {
		return req.Tools
	}
	out := make([]ToolSpec, 0, len(req.Tools))
	for _, t := range req.Tools {
		if t.Name != webSearchName {
			out = append(out, t)
		}
	}
	return out
}

// SearchParts are a search of several queries as parts, one a query (at
// least one), as the app shows each; the pages found go with the last.
func SearchParts(queries []string, found []Page) []Part {
	queries = DistinctQueries(queries)
	if len(queries) == 0 {
		queries = []string{""}
	}
	out := make([]Part, len(queries))
	for i, q := range queries {
		out[i] = SearchPart(q, nil)
	}
	for _, pg := range found {
		out[len(out)-1].AddPage(pg)
	}
	return out
}

// MaxQueries bounds the queries of one search a provider says: past it a
// stream that would pile parts, and a cost, up is cut (audit 03/12: 60,000
// queries in one delta).
const MaxQueries = 16

// DistinctQueries are the queries, each once and not empty, in order, at
// most MaxQueries: a query said twice is one search, paid once.
func DistinctQueries(qs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, q := range qs {
		if len(out) == MaxQueries {
			break
		}
		if q != "" && !seen[q] {
			seen[q] = true
			out = append(out, q)
		}
	}
	return out
}

// AddPage adds a page a search found, once, up to maxFound; a link that is not one
// (not http, spaces, angle brackets) is left out: the app shows each as
// a link.
func (p *Part) AddPage(pg Page) {
	if _, ok := sourceSite(pg); !ok || len(p.Found) >= maxFound {
		return
	}
	// the title and the site come from the web: on one line, bounded
	pg.Title, pg.Site = oneLine(pg.Title, maxPageTitle), oneLine(pg.Site, maxPageTitle)
	for _, f := range p.Found {
		if f.URL == pg.URL {
			return
		}
	}
	p.Found = append(p.Found, pg)
}

// maxPageTitle bounds a page's title and site, in runes.
const maxPageTitle = 300

// oneLine is s on one line, its controls made spaces, at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.FieldsFunc(strings.ToValidUTF8(s, ""), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

// Attached says p is an attachment: an image, a document, a video or a
// sound.
func (p Part) Attached() bool {
	switch p.Type {
	case PartImage, PartDocument, PartVideo, PartAudio:
		return true
	}
	return false
}

// Part is one piece of message content.
type Part struct {
	Type PartType `json:"type"`
	Text string   `json:"text,omitempty"`
	// MIME and Data are an image's: image/jpeg, image/png, image/gif or
	// image/webp, and its bytes; or a search's own rendering, text/html,
	// that its provider wants shown as it is (Google's Search Suggestions).
	MIME string `json:"mime,omitempty"`
	Data []byte `json:"data,omitempty"`
	// Signature and Redacted are a reasoning part's; Source a reasoning
	// part's, a context part's, or a notice's text (NoticeText).
	Signature string `json:"signature,omitempty"`
	Redacted  bool   `json:"redacted,omitempty"`
	Source    string `json:"source,omitempty"`
	// Found are a search's pages (PartSearch).
	Found []Page `json:"found,omitempty"`
}

// Reasoning is m's reasoning parts made by source, exactly (a provider's
// name, as in PartReasoning: "openai:gpt-5" is not "openai:gpt-5-mini").
func (m Message) Reasoning(source string) []Part {
	var out []Part
	for _, p := range m.Parts {
		if p.Type == PartReasoning && p.Source == source {
			out = append(out, p)
		}
	}
	return out
}

// MaxImageBytes bounds an image: the smallest limit of the main model
// APIs.
const MaxImageBytes = 5 << 20

// MaxDocumentBytes bounds a PDF: in base64 it must fit, with the rest of
// a request, in the 32 MB a request of the main model APIs may be.
// MaxDocumentPages bounds the PDF pages a request may carry (Anthropic's
// limit; others are near).
const (
	MaxDocumentBytes = 20 << 20
	MaxDocumentPages = 100
)

// How a PDF names its pages in plain sight: the page tree's /Count, and
// each page object ("/Type /Page", not "/Pages").
var (
	pageTree   = regexp.MustCompile(`<<[^<>]*/Type\s*/Pages\b[^<>]*>>`)
	treeCount  = regexp.MustCompile(`/Count\s+(\d{1,7})`)
	pageObject = regexp.MustCompile(`/Type\s*/Page\b`)
)

// DocumentPages counts a PDF's pages without parsing it: by its page
// tree's count (the largest: the root's, also after incremental updates,
// which leave old page objects behind), else by its page objects. 0 when
// it keeps them in compressed object streams (Word, qpdf, pdfTeX): a host
// that parsed it knows better.
func DocumentPages(data []byte) int {
	most := 0
	for _, tree := range pageTree.FindAll(data, -1) {
		if m := treeCount.FindSubmatch(tree); m != nil {
			n, _ := strconv.Atoi(string(m[1]))
			most = max(most, n)
		}
	}
	if most > 0 {
		return most
	}
	return len(pageObject.FindAllIndex(data, -1))
}

// CheckDocument accepts a PDF the model APIs take: at most
// MaxDocumentBytes, and a PDF by its bytes, whatever its label says.
func CheckDocument(mime string, data []byte) error {
	switch {
	case len(data) == 0 || len(data) > MaxDocumentBytes:
		return errors.New(ErrImage, "a document must be 1 byte to 20 MiB")
	case mime != "application/pdf" || !strings.HasPrefix(string(data[:min(len(data), 5)]), "%PDF-"):
		return errors.New(ErrImage, "documents must be PDF")
	}
	return nil
}

// MaxVideoBytes bounds a video: in base64, with its request, under the
// 20 MB Gemini takes inline, the room its adapter keeps for attachments
// (OpenRouter states no bound of its own).
const MaxVideoBytes = 13 << 20

// isoVideoBrands are the major brands of an ISO media file (ftyp) that
// are a video: MP4's and QuickTime's, never a sound (M4A) or a picture
// (HEIC, AVIF) in the same box.
var isoVideoBrands = map[string]string{
	"isom": "video/mp4", "iso2": "video/mp4", "iso4": "video/mp4", "iso5": "video/mp4", "iso6": "video/mp4",
	"mp41": "video/mp4", "mp42": "video/mp4", "mp71": "video/mp4", "avc1": "video/mp4", "M4V ": "video/mp4",
	"M4VP": "video/mp4", "M4VH": "video/mp4", "mmp4": "video/mp4", "dash": "video/mp4", "MSNV": "video/mp4",
	"XAVC": "video/mp4", "qt  ": "video/quicktime",
}

// videoType is the video format data is, by its bytes, or "": MP4 or
// QuickTime by its ftyp box's major brand (a sound in an MP4 of a video
// brand passes: its tracks are not parsed), WebM by its EBML header's
// DocType element (never Matroska, which neither OpenRouter nor Gemini
// take).
func videoType(data []byte) string {
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return isoVideoBrands[string(data[8:12])]
	}
	if len(data) >= 5 && string(data[:4]) == "\x1a\x45\xdf\xa3" && ebmlDocType(data[:min(len(data), 256)]) == "webm" {
		return "video/webm"
	}
	return ""
}

// ebmlVINT parses a 1-to-4-byte EBML variable-length integer at the start of b.
// When stripMarker is true, the leading width bit is cleared (for sizes); when
// false, it is preserved (for element IDs such as DocType 0x4282).
func ebmlVINT(b []byte, stripMarker bool) (val, n int, ok bool) {
	if len(b) == 0 || b[0] == 0 {
		return 0, 0, false
	}
	mask := byte(0x80)
	for n = 1; n <= 4; n++ {
		if b[0]&mask != 0 {
			break
		}
		mask >>= 1
	}
	if n > 4 || n > len(b) {
		return 0, 0, false
	}
	first := b[0]
	if stripMarker {
		first &^= mask
	}
	val = int(first)
	for i := 1; i < n; i++ {
		val = val<<8 | int(b[i])
	}
	return val, n, true
}

// ebmlDocType walks the top-level TLV elements inside the EBML header (after
// the 4-byte magic 0x1A45DFA3) and returns the DocType (ID 0x4282) string with
// any trailing NUL bytes trimmed; "" when missing or malformed.
func ebmlDocType(head []byte) string {
	if len(head) < 5 {
		return ""
	}
	hdrSize, n, ok := ebmlVINT(head[4:], true)
	if !ok || hdrSize <= 0 {
		return ""
	}
	pos := 4 + n
	end := min(len(head), pos+hdrSize)
	for pos < end {
		id, data, next, ok := ebmlElement(head[:end], pos)
		if !ok {
			return ""
		}
		if id == 0x4282 {
			return strings.TrimRight(string(data), "\x00")
		}
		pos = next
	}
	return ""
}

// ebmlElement is the EBML element of b at pos: its ID, its data and where
// the next one starts; not ok when malformed or cut.
func ebmlElement(b []byte, pos int) (id int, data []byte, next int, ok bool) {
	id, idLen, ok := ebmlVINT(b[pos:], false)
	if !ok {
		return 0, nil, 0, false
	}
	sz, szLen, ok := ebmlVINT(b[pos+idLen:], true)
	start := pos + idLen + szLen
	if !ok || sz < 0 || start+sz > len(b) {
		return 0, nil, 0, false
	}
	return id, b[start : start+sz], start + sz, true
}

// CheckVideo accepts a video the models that see video take: at most
// MaxVideoBytes, MP4, QuickTime or WebM, of the format its bytes are,
// whatever its label says.
func CheckVideo(mime string, data []byte) error {
	switch {
	case len(data) == 0 || len(data) > MaxVideoBytes:
		return errors.New(ErrImage, "a video must be 1 byte to 13 MiB")
	case videoType(data) == "" || videoType(data) != mime:
		return errors.New(ErrImage, "videos must be MP4, QuickTime or WebM, of the format they say")
	}
	return nil
}

// Video returns a video part, checked by CheckVideo; its MIME type is
// taken from its bytes.
func Video(data []byte) (Part, error) {
	mime := videoType(data)
	if err := CheckVideo(mime, data); err != nil {
		return Part{}, err
	}
	return Part{Type: PartVideo, MIME: mime, Data: data}, nil
}

// ModelVideoMIME is a video's MIME as the model APIs name it: QuickTime
// is video/mov to OpenRouter and Gemini.
func ModelVideoMIME(mime string) string {
	if mime == "video/quicktime" {
		return "video/mov"
	}
	return mime
}

// Document returns a document part, checked by CheckDocument.
func Document(data []byte) (Part, error) {
	if err := CheckDocument("application/pdf", data); err != nil {
		return Part{}, err
	}
	return Part{Type: PartDocument, MIME: "application/pdf", Data: data}, nil
}

// imageTypes are the image formats the model APIs take.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// CheckImage accepts an image the model APIs take: at most MaxImageBytes,
// of a format they read, and of the format its bytes are, whatever its
// label says.
func CheckImage(mime string, data []byte) error {
	switch {
	case len(data) == 0 || len(data) > MaxImageBytes:
		return errors.New(ErrImage, "an image must be 1 byte to 5 MiB")
	case !imageTypes[mime]:
		return errors.New(ErrImage, "images must be JPEG, PNG, GIF or WebP")
	case http.DetectContentType(data) != mime:
		return errors.New(ErrImage, "the image is not the format it says")
	}
	return nil
}

// Image returns an image part, checked by CheckImage; its MIME type is
// taken from its bytes.
func Image(data []byte) (Part, error) {
	mime := http.DetectContentType(data)
	if err := CheckImage(mime, data); err != nil {
		return Part{}, err
	}
	return Part{Type: PartImage, MIME: mime, Data: data}, nil
}

// UserMessage returns a user message holding text and attachments (parts
// whose [Part.Attached] holds); text may be empty when there are some.
func UserMessage(text string, images ...Part) Message {
	var parts []Part
	if text != "" {
		parts = append(parts, Part{Type: PartText, Text: text})
	}
	return Message{Role: RoleUser, Parts: append(parts, images...)}
}

// Images counts m's attachments: its images, documents, videos and sounds.
func (m Message) Images() int {
	n := 0
	for _, part := range m.Parts {
		if part.Attached() {
			n++
		}
	}
	if m.Result != nil {
		n += len(m.Result.Images)
	}
	return n
}

// ToolCall is a request from the model to run a tool.
//
// Input is always valid JSON. When the model produced arguments that are not
// valid JSON, the provider adapter sets Input to an empty object and BadInput
// to true, so the agent loop can ask the model to try again while the stored
// conversation stays serializable.
type ToolCall struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	BadInput bool            `json:"bad_input,omitempty"`
}

// ToolResult answers one [ToolCall].
type ToolResult struct {
	CallID  string `json:"call_id"`
	Content string `json:"content"`
	IsError bool   `json:"is_error,omitempty"`
	// Images are the result's attachments (parts whose [Part.Attached]
	// holds).
	Images []Part `json:"images,omitempty"`
	// Shows is what Images are a look at (ToolOutput.Shows).
	Shows string `json:"shows,omitempty"`
}

// Message is one turn of a conversation. Assistant messages may carry tool
// calls; tool messages carry exactly one result.
type Message struct {
	Role   Role        `json:"role"`
	Parts  []Part      `json:"parts,omitempty"`
	Calls  []ToolCall  `json:"calls,omitempty"`
	Result *ToolResult `json:"result,omitempty"`
	// Model is the model that wrote an assistant message, Provider where
	// it runs when a router chose it, and Switched the models left on the
	// way to it, and why: the host's record of who answered. No provider
	// reads them.
	Model    string        `json:"model,omitempty"`
	Provider string        `json:"provider,omitempty"`
	Switched []ModelSwitch `json:"switched,omitempty"`
	// Cost is what the call that wrote an assistant message cost, in US
	// dollars (its Usage.Cost), or what a tool paid for itself (ToolSpent)
	// on its result's message, kept with it: what an answer cost stays
	// known when the prices or the providers change.
	Cost float64 `json:"cost,omitempty"`
	// At is when the message was recorded in its conversation (the agent
	// stamps it, in UTC): an app says "3 hours ago" under an answer. Zero
	// for a message of before. No provider reads it.
	At time.Time `json:"at,omitzero"`
	// Summarized says the conversation's older turns were summarized just
	// before the call that wrote this assistant message: an app shows it
	// where it happened, as the assistants do (10/12). No provider reads it.
	Summarized bool `json:"summarized,omitempty"`
}

// ModelSwitch is a model left for another during one call: From did not
// answer (Reason, an error's text: never a provider's body), To was tried
// next; each as "provider:model".
type ModelSwitch struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason,omitempty"`
	// Said is why the model left was refused, in its provider's words
	// (ProviderSaid): for the app's log, never stored nor sent.
	Said string `json:"-"`
}

// Bounds of who answered, as a session file may hold it.
const (
	maxModelName = 256
	maxSwitches  = 16
	maxReason    = 512
	maxCost      = 1e6 // a message's cost, in US dollars
)

// Added says whether p is context the agent added to an input: a memory
// recalled, a host's block. A run adds them afresh to what it is sent.
func (p Part) Added() bool {
	return p.Type == PartContext && (p.Source == ContextMemory || strings.HasPrefix(p.Source, contextHost))
}

// NoticeText returns a user message that is not the person's words but
// the host's, for the model to act on: a background task's report, a check
// set for later. kind says which ("task", "check"); the model reads text
// as any user text.
func NoticeText(kind, text string) Message {
	return Message{Role: RoleUser, Parts: []Part{{Type: PartText, Text: text, Source: noticeSource + kind}}}
}

// Notice says whether m is a notice (NoticeText), not the person's words.
func (m Message) Notice() bool {
	return m.Role == RoleUser && slices.ContainsFunc(m.Parts, func(p Part) bool {
		return p.Type == PartText && strings.HasPrefix(p.Source, noticeSource)
	})
}

// UserText returns a user message holding text.
func UserText(text string) Message {
	return Message{Role: RoleUser, Parts: []Part{{Type: PartText, Text: text}}}
}

// AssistantText returns an assistant message holding text.
func AssistantText(text string) Message {
	return Message{Role: RoleAssistant, Parts: []Part{{Type: PartText, Text: text}}}
}

// ToolMessage returns a tool message holding result.
func ToolMessage(result ToolResult) Message {
	return Message{Role: RoleTool, Result: &result}
}

// AnswerText is the text of an answer as the model wrote it: without the
// source links an adapter adds (CiteSources, CiteAt), which go back to
// no model: one that reads them learns to write them, links made up
// (audit 03/12).
func (m Message) AnswerText() string {
	return addedCite.ReplaceAllString(m.Text(), "")
}

// addedCite is a source link as CiteSources writes it, " [site](<url>)";
// a model's own links have no angle brackets.
var addedCite = regexp.MustCompile(` \[[^\]\n]{1,253}\]\(<(?i:https?)://[^<>\s]+>\)`)

// ModelText is what the model reads of m's text: its context parts, then
// its text parts.
func (m Message) ModelText() string {
	var ctx, text strings.Builder
	for _, part := range m.Parts {
		switch part.Type {
		case PartContext:
			ctx.WriteString(part.Text)
			ctx.WriteString("\n\n")
		case PartText:
			text.WriteString(part.Text)
		}
	}
	return ctx.String() + text.String()
}

// Searches are the web searches the model ran by itself in m
// (PartSearch), nil when none.
func (m Message) Searches() []Part {
	var out []Part
	for _, p := range m.Parts {
		if p.Type == PartSearch {
			out = append(out, p)
		}
	}
	return out
}

// Text concatenates the text parts of m.
func (m Message) Text() string {
	var b strings.Builder
	for _, part := range m.Parts {
		if part.Type == PartText {
			b.WriteString(part.Text)
		}
	}
	return b.String()
}

// Clone returns a deep copy of m, so a caller that keeps a message cannot be
// affected by later changes made by whoever produced it.
func (m Message) Clone() Message {
	m.Parts = append([]Part(nil), m.Parts...)
	for i := range m.Parts {
		if m.Parts[i].Data != nil {
			m.Parts[i].Data = append([]byte(nil), m.Parts[i].Data...)
		}
		if m.Parts[i].Found != nil {
			m.Parts[i].Found = append([]Page(nil), m.Parts[i].Found...)
		}
	}
	if m.Calls != nil {
		calls := make([]ToolCall, len(m.Calls))
		for i, call := range m.Calls {
			call.Input = append(json.RawMessage(nil), call.Input...)
			calls[i] = call
		}
		m.Calls = calls
	}
	m.Switched = append([]ModelSwitch(nil), m.Switched...)
	if m.Result != nil {
		result := *m.Result
		result.Images = append([]Part(nil), result.Images...)
		for i := range result.Images {
			result.Images[i].Data = append([]byte(nil), result.Images[i].Data...)
		}
		m.Result = &result
	}
	return m
}

// Usage reports the tokens a model call consumed, as the provider stated
// them. Zero means not reported. Input is the whole prompt, the part read
// from the provider's cache (CacheRead) and the part written to it
// (CacheWrite) included: adapters whose API counts them apart add them.
type Usage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read,omitempty"`
	CacheWrite int `json:"cache_write,omitempty"`
	// Searches are the web searches the model ran by itself
	// (Request.WebSearch), paid apart from the tokens.
	Searches int `json:"searches,omitempty"`
	// Cost is what the call cost in US dollars: a provider whose API
	// states it fills it, otherwise the price package computes it from
	// the model's price. Zero means not known.
	Cost float64 `json:"cost,omitempty"`
	// ImageOutput is the part of Output that is images: an image model
	// charges it at its own price, many times a word's.
	ImageOutput int `json:"image_output,omitempty"`
}

// Add returns the sum of u and other.
func (u Usage) Add(other Usage) Usage {
	return Usage{
		Input:       u.Input + other.Input,
		Output:      u.Output + other.Output,
		CacheRead:   u.CacheRead + other.CacheRead,
		CacheWrite:  u.CacheWrite + other.CacheWrite,
		ImageOutput: u.ImageOutput + other.ImageOutput,
		Searches:    u.Searches + other.Searches,
		Cost:        validCost(u.Cost) + validCost(other.Cost),
	}
}

func validCost(v float64) float64 {
	if v > 0 && !math.IsInf(v, 0) {
		return v
	}
	return 0
}

// StopReason says why a model call or a run ended.
type StopReason string

// Stop reasons.
const (
	StopEnd       StopReason = "end"        // the model finished its answer
	StopToolUse   StopReason = "tool_use"   // the model asked for tools
	StopMaxTokens StopReason = "max_tokens" // the output token limit was reached
	StopPaused    StopReason = "paused"     // the provider paused the answer more often than it is let go on: cut short
	StopFiltered  StopReason = "filtered"   // the provider withheld content
	StopMaxTurns  StopReason = "max_turns"  // the host's turn limit was reached
	StopMaxCost   StopReason = "max_cost"   // the host's cost limit was reached
	StopCancelled StopReason = "cancelled"  // the context was cancelled
	StopLoop      StopReason = "loop"       // the model went round, and called tools when asked to answer (Loop)
	StopDenied    StopReason = "denied"     // the host's approval stopped the run (Decision.Stop)
	StopTool      StopReason = "tool"       // a tool ended the run (EndRun): its host goes on from there
)

// latestImages is msgs with the images of the keep latest messages that
// have some, and a note in place of the earlier ones (Config.KeepImages);
// keep 0 keeps them all. msgs is not changed.
func latestImages(msgs []Message, keep int) []Message {
	if keep <= 0 {
		return msgs
	}
	last, seen := -1, 0
	for i := len(msgs) - 1; i >= 0 && seen < keep; i-- {
		if msgs[i].Images() > 0 {
			last, seen = i, seen+1
		}
	}
	if seen < keep {
		return msgs
	}
	out := append([]Message(nil), msgs...)
	for i := range last {
		if n := out[i].Images(); n > 0 {
			out[i] = imagesAsNote(out[i], n)
		}
	}
	return out
}

// lastLooks is msgs with a note in place of the images of a tool's result
// that a later one shows anew (ToolResult.Shows). msgs is not changed.
func lastLooks(msgs []Message) []Message {
	out, seen := msgs, map[string]bool{}
	for i := len(msgs) - 1; i >= 0; i-- {
		res := msgs[i].Result
		if res == nil || res.Shows == "" || len(res.Images) == 0 {
			continue
		}
		if !seen[res.Shows] {
			seen[res.Shows] = true
			continue
		}
		if &out[0] == &msgs[0] {
			out = append([]Message(nil), msgs...)
		}
		out[i] = imagesAsNote(msgs[i], len(res.Images))
	}
	return out
}

// imagesAsNote is m with its n images replaced by a note at the end.
func imagesAsNote(m Message, n int) Message {
	if m.Result != nil && len(m.Result.Images) > 0 { // a tool's images
		res := *m.Result
		res.Images = nil
		res.Content += "\n[" + attachmentsWord(len(m.Result.Images)) + " the tool returned here no longer shown]"
		m.Result = &res
		return m
	}
	parts := make([]Part, 0, len(m.Parts)+1)
	for _, p := range m.Parts {
		if !p.Attached() {
			parts = append(parts, p)
		}
	}
	verb := " is"
	if n > 1 {
		verb = " are"
	}
	m.Parts = append(parts, Part{Type: PartText, Text: "\n[" + attachmentsWord(n) + " sent here earlier" + verb + " no longer shown]"})
	return m
}
