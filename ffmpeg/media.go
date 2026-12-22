// media.go: what Ringil asks of ffmpeg, each a fixed command
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package ffmpeg

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

const (
	maxFrames      = 100
	minFrameHeight = 16
	maxFrameHeight = 4320
	maxHours       = 100_000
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

func infoArgs(input string) []string {
	return append(lead("info"), "-i", "file:"+input, "-map", "0:a?", "-map", "0:V?", "-c", "copy", "-t", "0", "-f", "null", "-")
}

// Info says what the file at in holds. Nothing is decoded and a cover is
// left out (V is video without one): a stream this ffmpeg cannot read
// does not hide the others.
func (r Runner) Info(ctx context.Context, in string) (Info, error) {
	_, said, done, err := r.run(ctx, in, infoArgs)
	if err != nil {
		return Info{}, err
	}
	done()
	return infoOf(said), nil
}

var (
	durationLine = regexp.MustCompile(`(?m)^  Duration: (\d+):(\d{2}):(\d{2})(?:\.(\d+))?`)
	streamLine   = regexp.MustCompile(`(?m)^\s*Stream #\d+:\d+[^:]*: (Audio|Video): (.*)$`)
)

// infoOf reads Info from ffmpeg's description of its input.
func infoOf(said string) Info {
	info := Info{Duration: durationOf(said)}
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

// durationOf reads the input's length from ffmpeg's description of it: 0
// when it is not said, or is past what any file lasts.
func durationOf(said string) time.Duration {
	m := durationLine.FindStringSubmatch(said)
	if m == nil {
		return 0
	}
	h, err := strconv.Atoi(m[1])
	if err != nil || h > maxHours {
		return 0
	}
	mi, _ := strconv.Atoi(m[2])
	s, _ := strconv.Atoi(m[3])
	frac, _ := strconv.ParseFloat("0."+cmp.Or(m[4], "0"), 64)
	return time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second +
		time.Duration(frac*float64(time.Second))
}

// AudioPieces is the file's sound in pieces of about piece each (cut at
// the next AAC frame, some hundredths of a second over), in order: one
// channel at 16 kHz, AAC in M4A, what speech is transcribed from. ErrInput for a file with no sound.
func (r Runner) AudioPieces(ctx context.Context, in string, piece time.Duration) ([][]byte, error) {
	secs := strconv.Itoa(max(1, int(piece/time.Second)))
	out, _, done, err := r.run(ctx, in, func(input string) []string {
		return append(lead("error"), "-i", "file:"+input, "-map", "0:a:0", "-vn", "-sn", "-dn",
			"-ac", "1", "-ar", "16000", "-c:a", "aac", "-b:a", "32k",
			"-f", "segment", "-segment_time", secs, "-segment_format", "ipod", "-reset_timestamps", "1",
			"piece-%04d.m4a")
	})
	if err != nil {
		return nil, err
	}
	defer done()
	return written(out)
}

// Frames are n pictures of the file's video, spread over its length, JPEG
// at most height pixels high: what a model that sees pictures is shown
// of a video. ErrInput for a file with no video or invalid bounds.
func (r Runner) Frames(ctx context.Context, in string, n, height int) ([][]byte, error) {
	if n < 1 || n > maxFrames {
		return nil, errors.New(ErrInput, "frame count must be between 1 and "+strconv.Itoa(maxFrames))
	}
	if height < minFrameHeight || height > maxFrameHeight {
		return nil, errors.New(ErrInput, "frame height must be between "+strconv.Itoa(minFrameHeight)+" and "+strconv.Itoa(maxFrameHeight))
	}
	var all [][]byte
	err := r.withInput(ctx, in, func(ctx context.Context, box sandbox.Sandbox, inDir, outDir, input string) error {
		said, err := r.start(ctx, box, inDir, outDir, infoArgs(input))
		if err != nil {
			return err
		}
		info := infoOf(said)
		if !info.Video {
			return errors.New(ErrInput, "the file has no video")
		}
		if _, err := r.startAll(ctx, box, inDir, outDir, input, frameRuns(info.Duration, n, height)); err != nil {
			return err
		}
		all, err = written(outDir)
		return err
	})
	if err != nil {
		return nil, err
	}
	return all, nil
}

// frameRuns are the runs that take n pictures of a video of that length:
// one each, going straight to its moment, so that a long video costs no
// more than a short one. A video of n seconds or less, or of a length not
// said (a browser's recording), is read once from its start, a picture a
// second.
func frameRuns(length time.Duration, n, height int) []func(string) []string {
	take := func(seek []string, filter string, frames int, name string) func(string) []string {
		return func(input string) []string {
			args := append(append(lead("error"), seek...), "-threads", "4", "-i", "file:"+input, "-map", "0:V:0", "-an", "-sn", "-dn",
				"-vf", filter+"scale=-2:'min("+strconv.Itoa(height)+",ih)'",
				"-filter_threads", "2", "-threads", "1", "-frames:v", strconv.Itoa(frames), "-q:v", "4")
			return append(args, name)
		}
	}
	if length <= time.Duration(n)*time.Second {
		return []func(string) []string{take(nil, "fps=1,", n, "frame-%03d.jpg")}
	}
	runs := make([]func(string) []string, n)
	for i := range runs {
		at := (float64(i) + 0.5) * length.Seconds() / float64(n)
		runs[i] = take([]string{"-ss", strconv.FormatFloat(at, 'f', 3, 64)}, "", 1, fmt.Sprintf("frame-%03d-%%d.jpg", i))
	}
	return runs
}

// written are the regular files of out, in name order, within maxOutput in all.
func written(out string) ([][]byte, error) {
	return writtenLimit(out, maxOutput)
}

// writtenLimit is written, within limit bytes in all.
func writtenLimit(out string, limit int) ([][]byte, error) {
	root, err := os.OpenRoot(out)
	if err != nil {
		return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(out) // in name order
	if err != nil {
		return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
	}
	var all [][]byte
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := readWithin(root, e.Name(), limit)
		if err != nil {
			return nil, err
		}
		limit -= len(data)
		all = append(all, data)
	}
	if len(all) == 0 {
		return nil, errors.New(ErrInput, "ffmpeg found nothing to give in the file")
	}
	return all, nil
}

// readWithin is the regular file name of root, refused past limit bytes
// and never read further.
func readWithin(root *os.Root, name string, limit int) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New(ErrRun, "what ffmpeg wrote is not a file")
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, errors.Wrap(err, ErrRun, "cannot read what ffmpeg wrote")
	}
	if len(data) > limit {
		return nil, errors.New(ErrRun, "ffmpeg wrote too much")
	}
	return data, nil
}
