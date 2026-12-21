// audio_test.go: sounds in messages (C1a, audio)
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package agent

import (
	"bytes"
	"strings"
	"testing"
)

// pad is b followed by enough zeros to look like a file.
func pad(b ...[]byte) []byte {
	return append(bytes.Join(b, nil), make([]byte, 64)...)
}

var (
	wavBytes  = pad(riffWave(1))
	aiffBytes = pad([]byte("FORM\x00\x00\x00\x24AIFFCOMM"))
	aifcBytes = pad([]byte("FORM\x00\x00\x00\x24AIFCFVER"))
	flacBytes = pad([]byte("fLaC\x00\x00\x00\x22"))
	mp3Frame  = pad([]byte{0xff, 0xfb, 0x90, 0x64}) // MPEG-1 layer III
	mp3ID3    = pad([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10), []byte{0xff, 0xfb, 0x90, 0x64})
	aacADTS   = pad([]byte{0xff, 0xf1, 0x50, 0x80}) // MPEG-4 AAC, no CRC
	aacID3    = pad([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), []byte{0xff, 0xf9, 0x50, 0x80})
	m4aBytes  = box("M4A ")
	opusBytes = pad(oggPage("OpusHead\x01\x02"))
	vorbBytes = pad(oggPage("\x01vorbis\x00\x00"))
)

// riffWave is a WAV's head: RIFF, a LIST chunk, then its fmt chunk of
// the format tag (1 PCM, 3 float, 0xfffe extensible, 0x55 MP3 inside).
func riffWave(tag uint16) []byte {
	b := []byte("RIFF\x40\x00\x00\x00WAVE")
	b = append(b, "LIST\x04\x00\x00\x00INFO"...)
	b = append(b, "fmt \x10\x00\x00\x00"...)
	return append(b, byte(tag), byte(tag>>8), 1, 0, 0x80, 0x3e, 0, 0, 0, 0x7d, 0, 0, 2, 0, 16, 0)
}

// riffOdd is a WAV whose first chunk is of an odd size, padded to an even
// one before its fmt chunk.
func riffOdd() []byte {
	b := []byte("RIFF\x40\x00\x00\x00WAVE")
	b = append(b, "junk\x03\x00\x00\x00abc\x00"...)
	b = append(b, "fmt \x10\x00\x00\x00"...)
	return append(b, 1, 0, 1, 0, 0x80, 0x3e, 0, 0, 0, 0x7d, 0, 0, 2, 0, 16, 0)
}

// riffWaveExt is a WAV with a 40-byte WAVE_FORMAT_EXTENSIBLE fmt chunk and
// the given 16-byte SubFormat GUID.
func riffWaveExt(subformat string) []byte {
	b := []byte("RIFF\x54\x00\x00\x00WAVE")
	b = append(b, "fmt \x28\x00\x00\x00"...)
	b = append(b, 0xfe, 0xff, 1, 0, 0x80, 0x3e, 0, 0, 0, 0x7d, 0, 0, 2, 0, 16, 0)
	b = append(b, 22, 0, 16, 0, 4, 0, 0, 0) // cbSize, validBits, channelMask
	return append(b, subformat...)
}

// oggPage is an Ogg page whose first packet starts with head.
func oggPage(head string) []byte {
	b := []byte("OggS\x00\x02")
	b = append(b, make([]byte, 20)...) // granule, serial, sequence, checksum
	b = append(b, 1, byte(len(head)))  // one segment of len(head)
	return append(b, head...)
}

// A sound is told by its bytes: the formats Gemini, OpenRouter and OpenAI
// name, and M4A (Vertex's, OpenRouter's); whatever its label says.
func TestCheckAudio(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		mime string
	}{
		"wav": {wavBytes, "audio/wav"}, "wav odd chunk": {pad(riffOdd()), "audio/wav"}, "wav float": {pad(riffWave(3)), "audio/wav"}, "wav ext pcm": {pad(riffWaveExt(subformatPCM)), "audio/wav"}, "wav ext float": {pad(riffWaveExt(subformatFloat)), "audio/wav"},
		"mp3 id3 footer": {pad([]byte("ID3\x04\x00\x10\x00\x00\x00\x00"), make([]byte, 10), []byte{0xff, 0xfb, 0x90, 0x64}), "audio/mpeg"},
		"aiff":           {aiffBytes, "audio/aiff"}, "aifc": {aifcBytes, "audio/aiff"},
		"flac": {flacBytes, "audio/flac"}, "mp3": {mp3Frame, "audio/mpeg"}, "mp3 id3": {mp3ID3, "audio/mpeg"},
		"aac": {aacADTS, "audio/aac"}, "aac id3": {aacID3, "audio/aac"}, "m4a": {m4aBytes, "audio/mp4"},
		"opus": {opusBytes, "audio/ogg"}, "vorbis": {vorbBytes, "audio/ogg"},
	} {
		if err := CheckAudio(c.mime, c.data); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
		a, err := Audio(c.data)
		if err != nil || a.Type != PartAudio || a.MIME != c.mime {
			t.Errorf("Audio(%s) = %+v, %v", name, a, err)
		}
	}
	for name, c := range map[string]struct {
		mime string
		data []byte
	}{
		"label lies":     {"audio/wav", mp3Frame},
		"a video":        {"audio/mp4", mp4Bytes},
		"webm":           {"audio/webm", webmBytes},
		"ogg theora":     {"audio/ogg", pad(oggPage("\x80theora"))},
		"riff not wave":  {"audio/wav", pad([]byte("RIFF\x24\x00\x00\x00AVI LIST"))},
		"wav of mp3":     {"audio/wav", pad(riffWave(0x55))},
		"wav no fmt":     {"audio/wav", pad([]byte("RIFF\x24\x00\x00\x00WAVEdata\x00\x00\x00\x00"))},
		"wav cut fmt":    {"audio/wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01")},
		"mpeg reserved":  {"audio/mpeg", pad([]byte{0xff, 0xeb, 0x90, 0x64})},
		"mp3 layer i":    {"audio/mpeg", pad([]byte{0xff, 0xff, 0x90, 0x64})},
		"bad sync":       {"audio/mpeg", pad([]byte{0xff, 0x0b, 0x90, 0x64})},
		"id3 then junk":  {"audio/mpeg", pad([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), []byte("junk"))},
		"id3 cut":        {"audio/mpeg", []byte("ID3\x04\x00\x00\x00\x00\x7f\x7f")},
		"an image":       {"audio/wav", pngBytes(t)},
		"empty":          {"audio/wav", nil},
		"too large":      {"audio/wav", append(wavBytes, make([]byte, MaxAudioBytes)...)},
		"other format":   {"audio/x-ms-wma", wavBytes},
		"too short":      {"audio/mpeg", []byte{0xff}},
		"ogg no packet":  {"audio/ogg", []byte("OggS\x00\x02")},
		"m4a as a video": {"video/mp4", m4aBytes},
	} {
		if CheckAudio(c.mime, c.data) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := Audio(mp4Bytes); err == nil {
		t.Error("a video taken for a sound")
	}
}

// The bound is exact, and leaves a sound, in base64 with its request,
// under the 20 MB Gemini takes inline.
func TestMaxAudio(t *testing.T) {
	full := append(wavBytes, make([]byte, MaxAudioBytes-len(wavBytes))...)
	if CheckAudio("audio/wav", full) != nil || CheckAudio("audio/wav", append(full, 0)) == nil {
		t.Error("the bound is not MaxAudioBytes exactly")
	}
	if base64Len := (MaxAudioBytes + 2) / 3 * 4; base64Len > 19<<20 {
		t.Fatalf("a sound of %d bytes is %d in base64", MaxAudioBytes, base64Len)
	}
}

// The APIs name a sound's format each their own way: OpenAI's and
// OpenRouter's input_audio a word, Gemini an audio/mp3.
func TestAudioNames(t *testing.T) {
	for mime, want := range map[string][2]string{
		"audio/wav": {"wav", "audio/wav"}, "audio/mpeg": {"mp3", "audio/mp3"}, "audio/aiff": {"aiff", "audio/aiff"},
		"audio/aac": {"aac", "audio/aac"}, "audio/ogg": {"ogg", "audio/ogg"}, "audio/flac": {"flac", "audio/flac"},
		"audio/mp4": {"m4a", "audio/mp4"}, "audio/x-ms-wma": {"", "audio/x-ms-wma"},
	} {
		if got := AudioFormat(mime); got != want[0] {
			t.Errorf("AudioFormat(%s) = %q", mime, got)
		}
		if got := ModelAudioMIME(mime); got != want[1] {
			t.Errorf("ModelAudioMIME(%s) = %q", mime, got)
		}
	}
}

// A sound counts with the other attachments, costs its tokens, and is
// noted when no longer shown.
func TestAudioCountsAndIsNoted(t *testing.T) {
	a, err := Audio(mp3Frame)
	if err != nil {
		t.Fatal(err)
	}
	msg := UserMessage("listen", a)
	if !a.Attached() || msg.Images() != 1 || attachmentTokens(msg) != audioTokens(a) {
		t.Fatalf("counted %d, %d tokens", msg.Images(), attachmentTokens(msg))
	}
	noted := latestImages([]Message{msg, UserMessage("again", a)}, 1)
	if noted[0].Images() != 0 || !strings.Contains(noted[0].Text(), "an attachment sent here earlier") {
		t.Fatalf("not noted: %q", noted[0].Text())
	}
}

// A sound costs by its size, more bytes a second uncompressed.
func TestAudioTokens(t *testing.T) {
	// A minute: 1.9 MB of MP3 at 256 kb/s, 10.6 MB of WAV at 44.1 kHz
	// stereo; Gemini counts 32 tokens a second, 1,920: estimated high, not
	// absurdly.
	mp3 := Part{Type: PartAudio, MIME: "audio/mpeg", Data: make([]byte, 1_920_000)}
	wav := Part{Type: PartAudio, MIME: "audio/wav", Data: make([]byte, 10_584_000)}
	for _, p := range []Part{mp3, wav} {
		if got := audioTokens(p); got < 1_920 || got > 12_000 {
			t.Errorf("%s: %d tokens for a minute", p.MIME, got)
		}
	}
	if got := audioTokens(Part{Type: PartAudio, MIME: "audio/mpeg", Data: make([]byte, 10)}); got < 100 {
		t.Errorf("%d tokens for a blip", got)
	}
}

// What a model cannot take is said once, each kind counted; a sound is
// heard, not seen.
func TestUnseenNote(t *testing.T) {
	var none Unseen
	if UnseenNote(none) != "" {
		t.Fatal("a note for nothing")
	}
	var u Unseen
	for _, p := range []Part{{Type: PartImage}, {Type: PartImage}, {Type: PartDocument}, {Type: PartVideo}, {Type: PartText}} {
		u.Add(p)
	}
	if got, want := UnseenNote(u), "[2 images and 1 PDF documents and 1 videos here, which this model cannot see: say so.]"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	u.Add(Part{Type: PartAudio})
	if got, want := UnseenNote(u), "[2 images and 1 PDF documents and 1 videos and 1 audio files here, which this model cannot see or hear: say so.]"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got, want := UnseenNote(Unseen{Audio: 2}), "[2 audio files here, which this model cannot hear: say so.]"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if u.Total() != 5 {
		t.Errorf("total %d", u.Total())
	}
}

// A sound's label as browsers and phones give it is taken for its
// canonical MIME; another stays as it is.
func TestAudioMIME(t *testing.T) {
	for label, want := range map[string]string{
		"audio/x-wav": "audio/wav", "audio/wave": "audio/wav", "audio/vnd.wave": "audio/wav", "audio/wav": "audio/wav",
		"audio/mp3": "audio/mpeg", "audio/x-mp3": "audio/mpeg", "audio/mpeg3": "audio/mpeg", "AUDIO/MPEG; codecs=mp3": "audio/mpeg",
		"audio/x-aiff": "audio/aiff", "audio/x-aac": "audio/aac", "audio/x-flac": "audio/flac",
		"audio/x-m4a": "audio/mp4", "audio/m4a": "audio/mp4", "audio/opus": "audio/ogg", "audio/vorbis": "audio/ogg",
		"audio/webm": "audio/webm", "text/plain": "text/plain",
	} {
		if got := AudioMIME(label); got != want {
			t.Errorf("AudioMIME(%q) = %q, want %q", label, got, want)
		}
	}
}

// Regression: malformed WAV chunk sizes (uint32 overflow candidates, fmt < 16,
// truncated fmt, invalid extensible fmt, chunk flood), invalid ID3v2 version
// bytes (0xFF), invalid Ogg headers, short/reserved ADTS, free-bitrate MP3,
// and bad M4A ftyp box sizes are rejected cleanly.
func TestCheckAudioMalformedHeaders(t *testing.T) {
	wavMaxF8 := pad([]byte("RIFF\x40\x00\x00\x00WAVELIST\xf8\xff\xff\xffINFOfmt \x10\x00\x00\x00\x01\x00"))
	wavMaxFF := pad([]byte("RIFF\x40\x00\x00\x00WAVELIST\xff\xff\xff\xffINFOfmt \x10\x00\x00\x00\x01\x00"))
	wavShortFmt := pad([]byte("RIFF\x40\x00\x00\x00WAVEfmt \x04\x00\x00\x00\x01\x00\x01\x00"))
	wavCutFmt22 := []byte("RIFF\x40\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00")
	wavExtShort := pad(riffWave(0xfffe))
	wavExtBadGUID := pad(riffWaveExt("\x55\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"))
	var wavFlood []byte
	wavFlood = append(wavFlood, "RIFF\x40\x00\x00\x00WAVE"...)
	for range maxWaveChunks + 1 {
		wavFlood = append(wavFlood, "JUNK\x00\x00\x00\x00"...)
	}
	wavFlood = append(wavFlood, "fmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00"...)
	id3BadVer := pad([]byte("ID3\xff\x00\x00\x00\x00\x00\x00"), []byte{0xff, 0xfb, 0x90, 0x64})
	oggBadVer := pad(oggPage("OpusHead\x01\x02"))
	oggBadVer[4] = 1
	oggNoBOS := pad(oggPage("OpusHead\x01\x02"))
	oggNoBOS[5] = 0x00
	aacShort := []byte{0xff, 0xf1, 0x50, 0x80, 0x00, 0x00}
	aacBadProfile := pad([]byte{0xff, 0xf1, 0xc0 | 0x10, 0x80})
	mp3FreeBitrate := pad([]byte{0xff, 0xfb, 0x00, 0x64})
	m4aSmallBox := []byte{0, 0, 0, 8, 'f', 't', 'y', 'p', 'M', '4', 'A', ' ', 0, 0, 2, 0}
	m4aHugeBox := []byte{0, 0, 0x10, 0, 'f', 't', 'y', 'p', 'M', '4', 'A', ' ', 0, 0, 2, 0}
	for name, c := range map[string]struct {
		mime string
		data []byte
	}{
		"wav list 0xfffffff8": {"audio/wav", wavMaxF8},
		"wav list 0xffffffff": {"audio/wav", wavMaxFF},
		"wav fmt < 16":        {"audio/wav", wavShortFmt},
		"wav cut fmt 22B":     {"audio/wav", wavCutFmt22},
		"wav ext size 16":     {"audio/wav", wavExtShort},
		"wav ext bad guid":    {"audio/wav", wavExtBadGUID},
		"wav chunk flood":     {"audio/wav", wavFlood},
		"id3 version 0xff":    {"audio/mpeg", id3BadVer},
		"ogg bad version":     {"audio/ogg", oggBadVer},
		"ogg missing bos":     {"audio/ogg", oggNoBOS},
		"aac short":           {"audio/aac", aacShort},
		"aac reserved prof":   {"audio/aac", aacBadProfile},
		"mp3 free bitrate":    {"audio/mpeg", mp3FreeBitrate},
		"m4a small box":       {"audio/mp4", m4aSmallBox},
		"m4a truncated box":   {"audio/mp4", m4aHugeBox},
	} {
		if CheckAudio(c.mime, c.data) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
