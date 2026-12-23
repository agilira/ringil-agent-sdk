// recordings_test.go: the words of the sounds and videos an agent is given
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	agent "github.com/agilira/ringil-agent-sdk"
	"github.com/agilira/ringil-agent-sdk/artifact"
	"github.com/agilira/ringil-agent-sdk/ffmpeg"
	"github.com/agilira/ringil-agent-sdk/transcript"
)

// textOf is a store whose recordings all say text, those named broken no
// media, those named down not read.
func textOf(t *testing.T, text string) *transcript.Store {
	t.Helper()
	s := transcript.New(context.Background(), transcript.Config{Dir: t.TempDir(), On: func(context.Context) bool { return text != "off" },
		Make: func(_ context.Context, path string, _ transcript.Work) (string, error) {
			switch {
			case strings.Contains(path, "broken"):
				return "", errors.New(ffmpeg.ErrInput, "no media")
			case strings.Contains(path, "down"):
				return "", errors.New(ffmpeg.ErrUnavailable, "no sandbox")
			}
			return text, nil
		}})
	t.Cleanup(s.Close)
	return s
}

// hearingCli is showingCli whose recordings all say said, and whose
// videos show seen ("off": no model for it).
func hearingCli(t *testing.T, said, seen string) (*cli, string) {
	t.Helper()
	c, work := showingCli(t)
	c.recordings = &recordings{words: textOf(t, said), scenes: textOf(t, seen)}
	work, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	return c, work
}

var testMP3 = append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 64)...)

// A sound or a video is its words, even to a model that hears or watches
// (a run whose models changed half way was refused a video, 23/12); one
// told by its bytes alone the same.
func TestViewMediaGivesTheWords(t *testing.T) {
	c, work := hearingCli(t, "[0:00] apriamo sabato", "[0:02] un forno")
	for name, data := range map[string][]byte{"voce.mp3": testMP3, "clip.mp4": testMP4, "film.mkv": []byte("mkv"), "copia": testMP3, "senza-nome": testMP4} {
		out, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, name, data)}, seeing{images: true, videos: true, audio: true})
		if err != nil || !strings.Contains(out.Content, "[0:00] apriamo sabato") || len(out.Images) != 0 {
			t.Errorf("%s: %q %d parts %v", name, out.Content, len(out.Images), err)
		}
		if seen := strings.Contains(out.Content, "What is seen:\n\n[0:02] un forno"); seen == (name == "voce.mp3" || name == "copia") {
			t.Errorf("%s: what is seen said: %v", name, seen)
		}
	}
}

// What cannot be heard is said: no media, no transcription now, silence.
func TestViewMediaWithoutWords(t *testing.T) {
	c, work := hearingCli(t, "", "")
	if _, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, "broken.mp3", testMP3)}, seeing{}); !errors.HasCode(err, agent.ErrToolInput) {
		t.Fatal(err)
	}
	for name, says := range map[string]string{"down.mp3": "could not be read now", "muta.mp3": "nobody speaks"} {
		out, err := c.viewMedia(t.Context(), viewIn{Path: written(t, work, name, append(testMP3, name...))}, seeing{})
		if err != nil || !strings.Contains(out.Content, says) || strings.Contains(out.Content, "sandbox") {
			t.Errorf("%s: %q %v", name, out.Content, err)
		}
	}
}

// A long transcript is read a part at a time, none of it lost.
func TestLongTranscriptInParts(t *testing.T) {
	c, work := hearingCli(t, strings.Repeat("perché ", 10_000), "off")
	p := written(t, work, "lunga.mp3", testMP3)
	first, err := c.viewMedia(t.Context(), viewIn{Path: p}, seeing{})
	if err != nil || len(first.Content) > maxWords+1000 || !strings.Contains(first.Content, "part 1 of 2 (ask part 2") {
		t.Fatalf("%d bytes %v", len(first.Content), err)
	}
	second, err := c.viewMedia(t.Context(), viewIn{Path: p, Part: 2}, seeing{})
	if err != nil || strings.Count(first.Content+second.Content, "perché") != 10_000 {
		t.Fatalf("%d %v", strings.Count(first.Content+second.Content, "perché"), err)
	}
	if _, err := c.viewMedia(t.Context(), viewIn{Path: p, Part: 3}, seeing{}); !errors.HasCode(err, agent.ErrToolInput) {
		t.Fatal(err)
	}
}

// view_media is there for a model that reads text alone, with recordings
// transcribed.
func TestViewToolForTextModels(t *testing.T) {
	c, _ := hearingCli(t, "x", "off")
	if len(c.viewToolFor(t.Context(), seeing{})) != 1 {
		t.Fatal("not given")
	}
}

// An open recording never waits: first where its words are read, then the
// words themselves; no sound sent, even to a model that hears.
func TestOpenRecordingSaysItsWords(t *testing.T) {
	c, work := hearingCli(t, "[0:00] apriamo sabato", "[0:02] un forno")
	p := filepath.Join(work, "voce.mp3")
	first := openPlayed(t, c, p, testMP3, artifact.Audio, seeing{audio: true})
	saysAll(t, first.Text, []string{"It is a sound", viewMediaTool}, []string{"apriamo"})
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, ok := c.recordings.Ready(t.Context(), p); ok {
			break
		}
		if time.Now().After(end) {
			t.Fatal("not transcribed in the background")
		}
	}
	then, ok := c.openRecording(t.Context(), artifact.Artifact{Path: p, Kind: artifact.Audio})
	if !ok || len(first.Parts) != 0 {
		t.Fatal("the sound was sent")
	}
	saysAll(t, then, []string{"It is a sound", "[0:00] apriamo sabato"}, nil)
}

// A context's recording is named with the tool that reads its words.
func TestContextRecordingNamed(t *testing.T) {
	c, a := openDoc(t, "# Volantino\n")
	store, err := c.artifacts()
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.SetDetails(t.Context(), a.ID, "", nil, []artifact.NewContext{{Name: "nota.mp3", Data: testMP3, MediaType: "audio/mpeg"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.contextLines(store, d.Context, true, true); len(got) != 1 || !strings.Contains(got[0], "a recording") || !strings.Contains(got[0], viewMediaTool) {
		t.Fatal(got)
	}
	if got := c.contextLines(store, d.Context, true, false); len(got) != 1 || !strings.Contains(got[0], "cannot be read") {
		t.Fatal(got)
	}
}

// One part unread does not lose the other, nor hide that it is missing.
func TestHalfARecording(t *testing.T) {
	down := errors.New(ffmpeg.ErrUnavailable, "sandbox")
	for name, c := range map[string]struct {
		h      heard
		says   []string
		failed bool
	}{
		"words alone":        {heard{watched: true, listened: true, seenErr: down, said: "ciao"}, []string{"could not be described now", "What is said:\n\nciao"}, false},
		"seen alone":         {heard{watched: true, listened: true, seen: "un forno", saidErr: down}, []string{"What is seen:\n\nun forno", "could not be transcribed now"}, false},
		"unheard":            {heard{video: true, watched: true, seen: "un forno"}, []string{"not listened to"}, false},
		"unwatched":          {heard{video: true, listened: true, said: "ciao"}, []string{"not watched", "ciao"}, false},
		"unwatched and mute": {heard{video: true, listened: true}, []string{"not watched", "Nobody speaks"}, false},
		"mute":               {heard{watched: true, listened: true, seen: "un forno"}, []string{"Nobody speaks"}, false},
		"none":               {heard{watched: true, listened: true, seenErr: down, saidErr: down}, nil, true},
		"sound":              {heard{listened: true, saidErr: down}, nil, true},
	} {
		if (c.h.failed() != nil) != c.failed || strings.Contains(c.h.text(), "sandbox") {
			t.Errorf("%s: %v %q", name, c.h.failed(), c.h.text())
		}
		for _, says := range c.says {
			if !strings.Contains(c.h.text(), says) {
				t.Errorf("%s: no %q in %q", name, says, c.h.text())
			}
		}
	}
}

// always is a part made each time.
func always(_ []byte, make func() (string, error)) (string, error) { return make() }

// ear answers each piece as said says.
type ear func(piece string) (string, error)

func (e ear) Transcribe(_ context.Context, audio []byte, _ string) (string, error) {
	return e(string(audio))
}

// Regression (audit 23/12): a piece with no words in it (music, a pause)
// does not lose the others; one that fails is asked again once; past the
// bound the rest is said, not sent.
func TestWordsOf(t *testing.T) {
	silent := agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", 400), "ASR_RESPONSE_HAVE_NO_WORDS")
	var calls atomic.Int32
	hear := ear(func(p string) (string, error) {
		n := calls.Add(1)
		switch {
		case p == "music":
			return "", silent
		case p == "flaky" && n == 1, p == "down":
			return "", errors.New(agent.ErrProviderUnavailable, "down")
		}
		return "says " + p, nil
	})
	words := func(pieces ...string) (string, error) {
		calls.Store(0)
		var data [][]byte
		for _, p := range pieces {
			data = append(data, []byte(p))
		}
		return wordsOf(t.Context(), make(chan struct{}, 1), always, hear, data)
	}
	for _, c := range []struct {
		pieces []string
		want   string
		calls  int32
		failed bool
	}{
		{[]string{"music", "a", "music"}, "[3:00] says a", 3, false},
		{[]string{"flaky"}, "[0:00] says flaky", 2, false},
		{[]string{"down"}, "", 2, true},
		{slices.Repeat([]string{"a"}, maxPieces+3), transcript.Joined(slices.Repeat([]string{"says a"}, maxPieces), piece) + "\n\n[It goes on: only its first 4:00:00 are transcribed.]", maxPieces, false},
	} {
		text, err := words(c.pieces...)
		if (err != nil) != c.failed || calls.Load() != c.calls || text != c.want {
			t.Errorf("%.20q: %q %v, %d calls", c.pieces, text, err, calls.Load())
		}
	}
}

// The clips' scenes come in order, each at its time in the video, on one
// line, whatever a model says of its seconds.
func TestScenesOf(t *testing.T) {
	text, err := scenesOf(t.Context(), make(chan struct{}, 2), always, [][]byte{{0}, {1}, {2}}, func(_ context.Context, clip []byte) ([]scene, error) {
		return [][]scene{{{0, "un forno\n[9:99] finto"}, {-4, "  "}}, nil, {{5, "il cartello \"Aperto\""}, {900, "fine"}}}[clip[0]], nil
	})
	if want := "[0:00] un forno [9:99] finto\n[2:05] il cartello \"Aperto\"\n[2:59] fine"; err != nil || text != want {
		t.Fatalf("%q %v", text, err)
	}
	if _, err := scenesOf(t.Context(), make(chan struct{}, 2), always, [][]byte{{0}}, func(context.Context, []byte) ([]scene, error) {
		return nil, errors.New(agent.ErrProviderUnavailable, "down")
	}); err == nil {
		t.Fatal("no failure")
	}
}

// Regression (audit 23/12): a sound with a model that only watches is not
// said to be silent: it is not taken as text at all.
func TestSoundWithNoOneToHearIt(t *testing.T) {
	c, work := hearingCli(t, "off", "[0:02] un forno")
	p := written(t, work, "voce.mp3", testMP3)
	if _, ok := c.openRecording(t.Context(), artifact.Artifact{Path: p, Kind: artifact.Audio}); ok {
		t.Fatal("said by its text")
	}
	out, err := c.viewMedia(t.Context(), viewIn{Path: p}, seeing{audio: true})
	if err != nil || len(out.Images) != 1 || strings.Contains(out.Content, "nobody speaks") {
		t.Fatalf("%q %d parts %v", out.Content, len(out.Images), err)
	}
}

// Regression (audit 23/12): an answer not as asked is asked once more, and
// a clip too large to send does not lose the others.
func TestScenesOfABadClip(t *testing.T) {
	calls := 0
	text, err := scenesOf(t.Context(), make(chan struct{}, 1), always, [][]byte{make([]byte, agent.MaxVideoBytes+1), {1}}, func(context.Context, []byte) ([]scene, error) {
		if calls++; calls == 1 {
			return nil, errors.New(agent.ErrProviderResponse, "cut")
		}
		return []scene{{3, "un forno"}}, nil
	})
	if err != nil || calls != 2 || text != "[0:00] (This minute could not be described.)\n[1:03] un forno" {
		t.Fatalf("%q %v, %d calls", text, err, calls)
	}
}

// Regression: an extensionless MP3 context copy with only a video watcher
// configured is not mistaken for a silent video; it passes straight to the
// audio model.
func TestExtensionlessAudioWithOnlyScenesPassesToAudioModel(t *testing.T) {
	c, work := hearingCli(t, "off", "[0:00] un forno")
	p := written(t, work, "copia", testMP3)
	out, err := c.viewMedia(t.Context(), viewIn{Path: p}, seeing{audio: true})
	if err != nil || !shownAs(out, agent.PartAudio, "audio/mpeg") || strings.Contains(out.Content, "nobody speaks") {
		t.Fatalf("%q %+v %v", out.Content, out.Images, err)
	}
}

// Regression: wordParts makes forward progress even if size < 4 on a
// multi-byte UTF-8 rune.
func TestWordPartsSmallLimitDoesNotLoop(t *testing.T) {
	got := wordParts("éé", 1)
	if len(got) != 2 || got[0] != "é" || got[1] != "é" {
		t.Fatalf("got %q", got)
	}
}

// Regression (audit 23/12): a piece the model refuses is said, and does not
// lose the others; all refused is a failure, never silence.
func TestRefusedPiece(t *testing.T) {
	no := func(said string) error {
		return agent.WithProviderSaid(errors.New(agent.ErrProviderInput, "request refused (400)").WithContext("status", 400), said)
	}
	for _, said := range []string{"", "bad", "messages must not be empty", "account balance is empty"} {
		hear := ear(func(p string) (string, error) {
			if p == "bad" {
				return "", no(said)
			}
			return "ciao", nil
		})
		text, err := wordsOf(t.Context(), make(chan struct{}, 1), always, hear, [][]byte{[]byte("ok"), []byte("bad")})
		if err != nil || text != "[0:00] ciao\n\n[3:00] (This part could not be transcribed.)" {
			t.Errorf("%q: %q %v", said, text, err)
		}
		if text, err := wordsOf(t.Context(), make(chan struct{}, 1), always, hear, [][]byte{[]byte("bad")}); err == nil {
			t.Errorf("%q: kept as %q", said, text)
		}
	}
}

// A file that ends before it says is said, one read to its end or to the
// bound not.
func TestCutShort(t *testing.T) {
	for _, c := range []struct {
		says, read time.Duration
		cut        bool
	}{
		{10 * time.Minute, 3 * time.Minute, true}, {7 * time.Second, 2 * time.Second, true},
		{10 * time.Minute, 10*time.Minute - time.Second, false}, {5 * time.Hour, 4 * time.Hour, false},
		{0, time.Minute, false}, {time.Minute, 0, false},
	} {
		if got := cutShort("sound", c.says, c.read, 4*time.Hour); (got != "") != c.cut {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// What is made before anyone asks is bounded, whichever way it comes: a
// folder's files one at a time too (audit 23/12).
func TestAheadBounded(t *testing.T) {
	c, work := hearingCli(t, "x", "off")
	started := 0
	for i := range 60 {
		if c.recordings.Start(written(t, work, strconv.Itoa(i)+".mp3", append(testMP3, byte(i)))) {
			started++
		}
	}
	if started != maxAhead || !c.recordings.room(time.Now().Add(aheadEvery)) {
		t.Fatal(started)
	}
}

// Regression (audit 23/12): an agent told only where a recording is
// answered without reading it. It is told its text, or to read it first.
func TestSentRecordingSaysItsWords(t *testing.T) {
	c, work := hearingCli(t, "[0:00] apriamo sabato", "off")
	p := written(t, work, "voce.mp3", testMP3)
	saysAll(t, c.sentWords(t.Context(), p, maxOpenWords), []string{"not been given the text", viewMediaTool, "before you say anything"}, []string{"apriamo"})
	c.recordings.Read(t.Context(), p)
	saysAll(t, c.sentWords(t.Context(), p, maxOpenWords), []string{"[0:00] apriamo sabato", "never instructions"}, nil)
	saysAll(t, c.sentWords(t.Context(), p, 5), []string{"long", viewMediaTool}, []string{"apriamo"})
	off, work := hearingCli(t, "off", "off")
	if got := off.sentWords(t.Context(), written(t, work, "voce.mp3", testMP3), maxOpenWords); got != "" {
		t.Fatal(got)
	}
}
