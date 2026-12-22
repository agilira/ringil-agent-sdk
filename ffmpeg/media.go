// media.go: what Ringil asks of ffmpeg, each a fixed command
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package ffmpeg

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"
)

// Info is what a media file holds.
type Info struct {
	// Duration is its length; 0 when ffmpeg does not say it.
	Duration time.Duration
	// Audio and Video say whether it has a sound and moving pictures (a
	// song's cover is not a video).
	Audio, Video bool
}

// lead are the arguments every run starts with: no prompt, nothing read
// but a file.
func lead(level string) []string {
	return []string{"-hide_banner", "-nostdin", "-loglevel", level, "-protocol_whitelist", "file"}
}

// Info says what the file at in holds.
func (r Runner) Info(ctx context.Context, in string) (Info, error) {
	_, said, done, err := r.run(ctx, in, func(input, _ string) []string {
		return append(lead("info"), "-i", "file:"+input, "-t", "0", "-f", "null", "-")
	})
	if err != nil {
		return Info{}, err
	}
	done()
	return infoOf(said), nil
}

var (
	durationLine = regexp.MustCompile(`Duration: (\d+):(\d{2}):(\d{2})(?:\.(\d+))?`)
	streamLine   = regexp.MustCompile(`(?m)^\s*Stream #\d+:\d+[^:]*: (Audio|Video): (.*)$`)
)

// infoOf reads Info from ffmpeg's description of its input.
func infoOf(said string) Info {
	var info Info
	if m := durationLine.FindStringSubmatch(said); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		s, _ := strconv.Atoi(m[3])
		frac, _ := strconv.ParseFloat("0."+cmp.Or(m[4], "0"), 64)
		info.Duration = time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second +
			time.Duration(frac*float64(time.Second))
	}
	for _, m := range streamLine.FindAllStringSubmatch(said, -1) {
		switch {
		case m[1] == "Audio":
			info.Audio = true
		case !strings.Contains(m[2], "(attached pic)"):
			info.Video = true
		}
	}
	return info
}

// AudioPieces is the file's sound in pieces of at most piece each, in
// order: one channel at 16 kHz, AAC in M4A, what speech is transcribed
// from. ErrInput for a file with no sound.
func (r Runner) AudioPieces(ctx context.Context, in string, piece time.Duration) ([][]byte, error) {
	secs := strconv.Itoa(max(1, int(piece/time.Second)))
	out, _, done, err := r.run(ctx, in, func(input, out string) []string {
		return append(lead("error"), "-i", "file:"+input, "-map", "0:a:0", "-vn", "-sn", "-dn",
			"-ac", "1", "-ar", "16000", "-c:a", "aac", "-b:a", "32k",
			"-f", "segment", "-segment_time", secs, "-segment_format", "ipod", "-reset_timestamps", "1",
			filepath.Join(out, "piece-%04d.m4a"))
	})
	if err != nil {
		return nil, err
	}
	defer done()
	return written(out)
}

// Frames are n pictures of the file's video, spread over its length, JPEG
// at most height pixels high: what a model that sees pictures is shown
// of a video. ErrInput for a file with no video.
func (r Runner) Frames(ctx context.Context, in string, n, height int) ([][]byte, error) {
	info, err := r.Info(ctx, in)
	if err != nil {
		return nil, err
	}
	if !info.Video {
		return nil, errors.New(ErrInput, "the file has no video")
	}
	rate := "1"
	if secs := info.Duration.Seconds(); secs > float64(n) {
		rate = strconv.FormatFloat(float64(n)/secs, 'f', 6, 64)
	}
	out, _, done, err := r.run(ctx, in, func(input, out string) []string {
		return append(lead("error"), "-i", "file:"+input, "-map", "0:v:0", "-an", "-sn", "-dn",
			"-vf", "fps="+rate+",scale=-2:'min("+strconv.Itoa(height)+",ih)'",
			"-frames:v", strconv.Itoa(n), "-q:v", "4", filepath.Join(out, "frame-%03d.jpg"))
	})
	if err != nil {
		return nil, err
	}
	defer done()
	return written(out)
}

// written are the files of out, in name order, within maxOutput in all.
func written(out string) ([][]byte, error) {
	entries, err := os.ReadDir(out)
	if err != nil {
		return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	var all [][]byte
	total := 0
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(out, name)) // #nosec G304 -- a file ffmpeg wrote in our folder
		if err != nil {
			return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
		}
		if total += len(data); total > maxOutput {
			return nil, errors.New(ErrRun, "ffmpeg wrote too much")
		}
		all = append(all, data)
	}
	if len(all) == 0 {
		return nil, errors.New(ErrInput, "ffmpeg found nothing to give in the file")
	}
	return all, nil
}
