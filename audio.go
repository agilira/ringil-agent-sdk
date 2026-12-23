// audio.go: sounds in messages, and what a model cannot take
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"encoding/binary"
	"strconv"
	"strings"

	"github.com/agilira/go-errors"
)

// MaxAudioBytes bounds a sound as a video is bounded: in base64, with its
// request, under the 20 MB Gemini takes inline.
const MaxAudioBytes = MaxVideoBytes

// audioFormats are the sounds a message takes, by MIME: the word OpenAI's
// and OpenRouter's input_audio name each, and the MIME Gemini does. WAV
// and MP3 are what every API that hears takes; Gemini adds AIFF, AAC, Ogg
// and FLAC, Vertex and OpenRouter M4A. A WebM is taken for a video
// (videoType): its tracks are not parsed.
var audioFormats = map[string]struct{ format, model string }{
	"audio/wav":  {"wav", "audio/wav"},
	"audio/mpeg": {"mp3", "audio/mp3"},
	"audio/aiff": {"aiff", "audio/aiff"},
	"audio/aac":  {"aac", "audio/aac"},
	"audio/ogg":  {"ogg", "audio/ogg"},
	"audio/flac": {"flac", "audio/flac"},
	"audio/mp4":  {"m4a", "audio/mp4"},
}

// audioAliases are the labels browsers, phones and servers give sounds,
// for the MIME a message names them by.
var audioAliases = map[string]string{
	"audio/x-wav": "audio/wav", "audio/wave": "audio/wav", "audio/vnd.wave": "audio/wav",
	"audio/mp3": "audio/mpeg", "audio/x-mp3": "audio/mpeg", "audio/mpeg3": "audio/mpeg",
	"audio/x-aiff": "audio/aiff", "audio/x-aac": "audio/aac", "audio/x-flac": "audio/flac",
	"audio/x-m4a": "audio/mp4", "audio/m4a": "audio/mp4", "audio/opus": "audio/ogg", "audio/vorbis": "audio/ogg",
}

// AudioMIME is a sound's label as a message names it: "audio/x-wav" is
// audio/wav, its parameters and case aside; another label as it is.
func AudioMIME(label string) string {
	mime := strings.ToLower(strings.TrimSpace(strings.Split(label, ";")[0]))
	if canon, ok := audioAliases[mime]; ok {
		return canon
	}
	if _, ok := audioFormats[mime]; ok {
		return mime
	}
	return label
}

// AudioFormat is a sound's format as input_audio names it ("mp3"), ""
// for one a message does not take.
func AudioFormat(mime string) string { return audioFormats[mime].format }

// ModelAudioMIME is a sound's MIME as Gemini names it: MP3 is audio/mp3.
func ModelAudioMIME(mime string) string {
	if f, ok := audioFormats[mime]; ok {
		return f.model
	}
	return mime
}

// containers are the sounds told by their first twelve bytes: a head at
// 0 and a kind at 8 (RIFF, IFF, ISO media's ftyp at 4).
var containers = []struct{ at0, at4, at8, mime string }{
	{"FORM", "", "AIFF", "audio/aiff"},
	{"FORM", "", "AIFC", "audio/aiff"},
	{"", "ftyp", "M4A ", "audio/mp4"},
	{"", "ftyp", "M4B ", "audio/mp4"},
}

// field says b is want, or want is "" (any).
func field(b []byte, want string) bool { return want == "" || string(b) == want }

// audioType is the sound format data is, by its bytes, or "".
func audioType(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	if mime, ok := containerType(data); ok {
		return mime
	}
	for _, h := range heads {
		if strings.HasPrefix(string(data[:4]), h.head) {
			return h.kind(data)
		}
	}
	return frameType(data)
}

// containerType is the sound of an AIFF or M4A container, by its first
// twelve bytes ("" for an ftyp box that cannot be one); false for none.
func containerType(data []byte) (string, bool) {
	for _, c := range containers {
		if !field(data[:4], c.at0) || !field(data[4:8], c.at4) || !field(data[8:12], c.at8) {
			continue
		}
		if box := uint64(binary.BigEndian.Uint32(data[:4])); c.at4 == "ftyp" && (box < 12 || box > uint64(len(data))) {
			return "", true
		}
		return c.mime, true
	}
	return "", false
}

// heads are the sounds told by their first bytes, then by what follows.
var heads = []struct {
	head string
	kind func([]byte) string
}{
	{"RIFF", waveType},
	{"fLaC", func([]byte) string { return "audio/flac" }},
	{"OggS", oggType},
	{"ID3", id3Type},
}

const (
	maxWaveChunks = 1024

	// KSDATAFORMAT_SUBTYPE_PCM and KSDATAFORMAT_SUBTYPE_IEEE_FLOAT.
	subformatPCM   = "\x01\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
	subformatFloat = "\x03\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
)

// waveType is a WAV's sound when its fmt chunk says samples (PCM, float,
// or the extensible format with a PCM/float SubFormat GUID): a WAV holding
// MP3 or µ-law is not one the APIs take as "wav".
func waveType(data []byte) string {
	if string(data[8:12]) != "WAVE" {
		return ""
	}
	for pos, chunks := 12, 0; pos+10 <= len(data) && chunks < maxWaveChunks; chunks++ {
		id, size := string(data[pos:pos+4]), uint64(binary.LittleEndian.Uint32(data[pos+4:pos+8]))
		if id == "fmt " {
			if size < 16 || 8+size > uint64(len(data)-pos) { // #nosec G115 -- pos+10 <= len(data), so len(data)-pos is positive
				return ""
			}
			return fmtType(data[pos+8 : pos+8+int(size)]) // #nosec G115 -- bounded by len(data)-pos just above
		}
		step := 8 + size + size&1         // chunks are padded to an even size
		if step > uint64(len(data)-pos) { // #nosec G115 -- pos+10 <= len(data), so len(data)-pos is positive
			return ""
		}
		pos += int(step) // #nosec G115 -- bounded by len(data)-pos, which fits in int
	}
	return ""
}

// fmtType is a WAV's sound by its fmt chunk: samples (PCM, float, or the
// extensible format with a PCM or float SubFormat GUID), else "".
func fmtType(chunk []byte) string {
	switch binary.LittleEndian.Uint16(chunk[:2]) {
	case 1, 3:
		return "audio/wav"
	case 0xfffe:
		if len(chunk) >= 40 && (string(chunk[24:40]) == subformatPCM || string(chunk[24:40]) == subformatFloat) {
			return "audio/wav"
		}
	}
	return ""
}

// oggType is an Ogg file's sound, by its first packet: Opus, Vorbis or
// FLAC, never Theora (a video). Requires Ogg version 0 and BOS flag.
func oggType(data []byte) string {
	const header = 27 // up to the count of segments
	if len(data) <= header || data[4] != 0 || data[5]&0x02 == 0 {
		return ""
	}
	start := header + int(data[header-1]) // past the table of segments
	if start >= len(data) {
		return ""
	}
	packet := string(data[start:min(len(data), start+8)])
	for _, codec := range []string{"OpusHead", "\x01vorbis", "\x7fFLAC"} {
		if strings.HasPrefix(packet, codec) {
			return "audio/ogg"
		}
	}
	return ""
}

// id3Type is the sound after an ID3 tag (its size in 7-bit bytes, a
// footer of 10 more when flagged): MP3, or AAC.
func id3Type(data []byte) string {
	if data[3] == 0xff || data[4] == 0xff {
		return ""
	}
	size := 0
	for _, b := range data[6:10] {
		if b >= 0x80 {
			return ""
		}
		size = size<<7 | int(b)
	}
	start := 10 + size
	if data[5]&0x10 != 0 {
		start += 10
	}
	if start >= len(data) {
		return ""
	}
	return frameType(data[start:])
}

// frameType is the sound a frame header at the start of data is: an MPEG
// layer III frame (MP3) or an ADTS one (AAC).
func frameType(data []byte) string {
	if len(data) < 4 || data[0] != 0xff {
		return ""
	}
	switch b1, b2 := data[1], data[2]; {
	case len(data) >= 7 && b1&0xf6 == 0xf0 && b2>>6 != 3 && (b2>>2)&0x0f <= 12: // ADTS: layer 0, non-reserved profile, known rate
		return "audio/aac"
	case mp3Header(b1, b2):
		return "audio/mpeg"
	}
	return ""
}

// mp3Header says an MPEG frame header's second and third bytes are an
// MP3's: the sync's end, a version, layer III, a bitrate and a rate.
func mp3Header(b1, b2 byte) bool {
	version, layer, br := (b1>>3)&3, (b1>>1)&3, b2>>4
	return b1&0xe0 == 0xe0 && version != 1 && layer == 1 && br != 0 && br != 15 && (b2>>2)&3 != 3
}

// CheckAudio accepts a sound a model that hears may take: at most
// MaxAudioBytes, of a format in audioFormats, the format its bytes are,
// whatever its label says. Which formats an API takes is its adapter's
// to say.
func CheckAudio(mime string, data []byte) error {
	if len(data) == 0 || len(data) > MaxAudioBytes {
		return errors.New(ErrImage, "a sound must be 1 byte to 13 MiB")
	}
	if got := audioType(data); got == "" || got != mime {
		return errors.New(ErrImage, "sounds must be WAV, MP3, AIFF, AAC, Ogg, FLAC or M4A, of the format they say")
	}
	return nil
}

// Audio returns a sound part, checked by CheckAudio; its MIME type is
// taken from its bytes.
func Audio(data []byte) (Part, error) {
	mime := audioType(data)
	if err := CheckAudio(mime, data); err != nil {
		return Part{}, err
	}
	return Part{Type: PartAudio, MIME: mime, Data: data}, nil
}

// A sound's tokens, by its size: Gemini counts 32 a second, the most of
// the APIs that hear. Uncompressed (WAV, AIFF), a second at 16 kHz mono
// is 32,000 bytes; compressed, 8,000 at 64 kb/s: estimated high, so
// compaction comes early, never late.
const (
	audioRawBytesPerToken  = 1000
	audioPackBytesPerToken = 250
	audioLeastTokens       = 100
)

// audioTokens estimates what a sound costs, by its size and format.
func audioTokens(p Part) int {
	per := audioPackBytesPerToken
	if p.MIME == "audio/wav" || p.MIME == "audio/aiff" {
		per = audioRawBytesPerToken
	}
	return max(audioLeastTokens, len(p.Data)/per)
}

// Unseen counts the attachments a model cannot take, by kind.
type Unseen struct{ Images, Documents, Videos, Audio int }

// Add counts p, when it is an attachment.
func (u *Unseen) Add(p Part) {
	switch p.Type {
	case PartImage:
		u.Images++
	case PartDocument:
		u.Documents++
	case PartVideo:
		u.Videos++
	case PartAudio:
		u.Audio++
	}
}

// Total is how many u counts.
func (u Unseen) Total() int { return u.Images + u.Documents + u.Videos + u.Audio }

// UnseenNote tells a model what is here that it cannot take, each kind
// counted; "" for nothing.
func UnseenNote(u Unseen) string {
	var what []string
	for _, k := range []struct {
		n    int
		what string
	}{{u.Images, " image"}, {u.Documents, " PDF document"}, {u.Videos, " video"}, {u.Audio, " audio file"}} {
		if k.n > 0 {
			what = append(what, strconv.Itoa(k.n)+k.what+strings.Repeat("s", min(k.n-1, 1)))
		}
	}
	if len(what) == 0 {
		return ""
	}
	sense := "see"
	switch {
	case u.Audio == u.Total():
		sense = "hear"
	case u.Audio > 0:
		sense = "see or hear"
	}
	return "[" + strings.Join(what, " and ") + " here, which this model cannot " + sense + ": say so.]"
}

// attachmentsWord is n attachments, as a note names them.
func attachmentsWord(n int) string {
	if n == 1 {
		return "an attachment"
	}
	return strconv.Itoa(n) + " attachments"
}
