package ffmpeg

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// systemFFmpeg is the test's ffmpeg: the system's, which makes the files
// the tests read; the package itself runs only the component's.
const systemFFmpeg = "/usr/bin/ffmpeg"

// testedFFmpeg is the ffmpeg the package runs in the tests: the one
// RINGIL_FFMPEG names (the component as built, before it is published),
// else the system's.
func testedFFmpeg() string { return cmp.Or(os.Getenv("RINGIL_FFMPEG"), systemFFmpeg) }

// runner is a Runner on the tested ffmpeg in this system's sandbox, or
// the test is skipped where either is missing.
func runner(t *testing.T) Runner {
	t.Helper()
	if _, err := os.Stat(systemFFmpeg); err != nil {
		t.Skip("no ffmpeg on this system")
	}
	box, err := sandbox.New()
	if err != nil {
		t.Skipf("no sandbox: %v", err)
	}
	return Runner{Bin: testedFFmpeg(), Box: box, Work: t.TempDir()}
}

// made is a media file made by the system's ffmpeg from lavfi sources.
func made(t *testing.T, name string, args ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	cmd := exec.Command(systemFFmpeg, append(append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...), out)...) // #nosec G204 -- test fixtures
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("making %s: %v %s", name, err, b)
	}
	return out
}

func tone(t *testing.T, name string, secs int) string {
	return made(t, name, "-f", "lavfi", "-i", "sine=frequency=440:duration="+itoa(secs))
}

func video(t *testing.T, name string, secs int, sound bool) string {
	args := []string{"-f", "lavfi", "-i", "testsrc=size=640x480:rate=10:duration=" + itoa(secs)}
	if sound {
		args = append(args, "-f", "lavfi", "-i", "sine=duration="+itoa(secs), "-shortest")
	}
	return made(t, name, append(args, "-pix_fmt", "yuv420p")...)
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestInfoSaysWhatAFileHolds(t *testing.T) {
	r := runner(t)
	cases := []struct {
		file         string
		audio, video bool
		secs         int
	}{
		{tone(t, "a.mp3", 7), true, false, 7},
		{tone(t, "a.flac", 3), true, false, 3},
		{video(t, "v.mp4", 4, true), true, true, 4},
		{video(t, "mute.webm", 2, false), false, true, 2},
	}
	for _, c := range cases {
		info, err := r.Info(context.Background(), c.file)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if info.Audio != c.audio || info.Video != c.video || info.Duration.Round(time.Second) != time.Duration(c.secs)*time.Second {
			t.Errorf("%s: %+v", filepath.Base(c.file), info)
		}
	}
}

// The files people have, not only the ones a test makes easily: what the
// component's short list of decoders and filters must still read.
func TestRealWorldFiles(t *testing.T) {
	r := runner(t)
	ctx := context.Background()
	cover := made(t, "cover.png", "-f", "lavfi", "-i", "color=red:size=64x64", "-frames:v", "1")
	song := made(t, "song.mp3", "-i", tone(t, "t.wav", 3), "-i", cover, "-map", "0", "-map", "1", "-c:v", "copy", "-disposition:v", "attached_pic")
	upright := made(t, "phone.mp4", "-display_rotation", "90", "-i", video(t, "flat.mp4", 3, true), "-c", "copy")
	deep := made(t, "deep.mp4", "-f", "lavfi", "-i", "testsrc=size=640x480:rate=10:duration=3", "-c:v", "libx265", "-pix_fmt", "yuv420p10le")
	files := map[string]Info{
		song: {Audio: true},
		made(t, "voice.opus", "-i", tone(t, "o.wav", 3)):                    {Audio: true},
		made(t, "voice.webm", "-i", tone(t, "w.wav", 3), "-c:a", "libopus"): {Audio: true},
		upright: {Audio: true, Video: true},
		deep:    {Video: true},
		made(t, "old.mpg", "-i", video(t, "m.mp4", 3, true), "-r", "25"):           {Audio: true, Video: true},
		made(t, "old.flv", "-i", video(t, "f.mp4", 3, true), "-ar", "44100"):       {Audio: true, Video: true},
		made(t, "new.mp4", "-i", video(t, "n.mp4", 3, false), "-c:v", "libsvtav1"): {Video: true},
	}
	for file, want := range files {
		name := filepath.Base(file)
		info, err := r.Info(ctx, file)
		if err != nil || info.Audio != want.Audio || info.Video != want.Video {
			t.Errorf("%s: %+v, %v", name, info, err)
		}
		if want.Audio {
			if _, _, err := r.AudioPieces(ctx, file, time.Minute, 0); err != nil {
				t.Errorf("%s: pieces: %v", name, err)
			}
		}
		if want.Video {
			if _, err := r.Frames(ctx, file, 3, 240); err != nil {
				t.Errorf("%s: frames: %v", name, err)
			}
		}
	}
}

func TestAudioPiecesCutsTheSoundInOrder(t *testing.T) {
	r := runner(t)
	in := video(t, "talk.mp4", 25, true)
	pieces, _, err := r.AudioPieces(context.Background(), in, 10*time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pieces) != 3 {
		t.Fatalf("%d pieces, want 3 (10+10+5 s)", len(pieces))
	}
	for i, p := range pieces {
		if len(p) < 12 || !bytes.Equal(p[4:8], []byte("ftyp")) {
			t.Errorf("piece %d is not an M4A", i)
		}
	}
	// the last piece read back is the 5 s left, sound alone
	if info := infoOfBytes(t, r, pieces[2]); info.Duration.Round(time.Second) != 5*time.Second || info.Video {
		t.Fatalf("last piece: %+v", info)
	}
}

// A sound that starts late keeps its times, silent before (audit 23/12: a
// piece's place says when it is).
func TestAudioPiecesKeepTheTimes(t *testing.T) {
	r := runner(t)
	late := made(t, "late.mkv", "-f", "lavfi", "-i", "color=c=red:s=64x64:r=5:d=20", "-itsoffset", "12", "-f", "lavfi", "-i", "sine=duration=7", "-c:a", "aac")
	pieces, length, err := r.AudioPieces(t.Context(), late, 5*time.Second, 0)
	if err != nil || len(pieces) != 4 || length.Round(time.Second) != 19*time.Second {
		t.Fatalf("%d pieces, %v, %v", len(pieces), length, err)
	}
	if len(pieces[0]) >= len(pieces[3])/2 {
		t.Fatalf("the first piece is not silence: %d of %d bytes", len(pieces[0]), len(pieces[3]))
	}
}

// How much was read of a file cut is said, less than the file says.
func TestAudioPiecesOfACutFile(t *testing.T) {
	r := runner(t)
	whole := made(t, "whole.webm", "-i", tone(t, "w.wav", 30), "-c:a", "libopus")
	data, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	half := filepath.Join(t.TempDir(), "half.webm")
	if err := os.WriteFile(half, data[:len(data)/3], 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := r.Info(t.Context(), half)
	if err != nil {
		t.Fatal(err)
	}
	if _, length, err := r.AudioPieces(t.Context(), half, 10*time.Second, 0); err != nil || length <= 0 || length > info.Duration/2 {
		t.Fatalf("read %v of %v, %v", length, info.Duration, err)
	}
}

// infoOfBytes is what Info says of data, written to a file.
func infoOfBytes(t *testing.T, r Runner, data []byte) Info {
	t.Helper()
	f := filepath.Join(t.TempDir(), "p.m4a")
	if err := os.WriteFile(f, data, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := r.Info(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestNoSoundNoPicturesSaid(t *testing.T) {
	r := runner(t)
	if _, _, err := r.AudioPieces(context.Background(), video(t, "mute.mp4", 2, false), time.Minute, 0); !errors.HasCode(err, ErrInput) {
		t.Fatalf("pieces of a mute video: %v", err)
	}
	if _, err := r.Frames(context.Background(), tone(t, "a.wav", 2), 4, 360); !errors.HasCode(err, ErrInput) {
		t.Fatalf("frames of a sound: %v", err)
	}
}

func TestFramesAreSpreadAndSmall(t *testing.T) {
	r := runner(t)
	frames, err := r.Frames(context.Background(), video(t, "v.mp4", 20, true), 5, 240)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 5 {
		t.Fatalf("%d frames, want 5", len(frames))
	}
	for i, f := range frames {
		if !bytes.HasPrefix(f, []byte{0xff, 0xd8}) {
			t.Fatalf("frame %d is not a JPEG", i)
		}
	}
	short, err := r.Frames(context.Background(), video(t, "s.mp4", 2, false), 8, 240)
	if err != nil || len(short) == 0 || len(short) > 3 {
		t.Fatalf("a 2 s video: %d frames, %v", len(short), err)
	}
}

// Clips are small films a model watches, in order, up to a bound.
func TestClipsAreSmallFilms(t *testing.T) {
	r := runner(t)
	clips, _, err := r.Clips(t.Context(), video(t, "v.mp4", 9, true), 3*time.Second, 6*time.Second, 240)
	if err != nil || len(clips) != 2 {
		t.Fatalf("%d clips, want 2: %v", len(clips), err)
	}
	for i, c := range clips {
		if info := infoOfBytes(t, r, c); !info.Video || info.Audio || info.Duration > 4*time.Second || info.Duration < 2*time.Second {
			t.Fatalf("clip %d: %+v", i, info)
		}
	}
}

// A tall video with odd sides is cut; a sound, or a clip of no length, is
// refused.
func TestClipsOfOddInputs(t *testing.T) {
	r := runner(t)
	tall := made(t, "tall.mp4", "-f", "lavfi", "-i", "testsrc=size=361x641:rate=10:duration=2", "-pix_fmt", "yuv444p")
	if clips, _, err := r.Clips(t.Context(), tall, time.Minute, time.Minute, 240); err != nil || len(clips) != 1 {
		t.Fatalf("%d %v", len(clips), err)
	}
	if _, _, err := r.Clips(t.Context(), tone(t, "t.mp3", 1), time.Minute, time.Minute, 240); !errors.HasCode(err, ErrInput) {
		t.Fatalf("clips of a sound: %v", err)
	}
	if _, _, err := r.Clips(t.Context(), tall, 0, time.Minute, 240); !errors.HasCode(err, ErrInput) {
		t.Fatal(err)
	}
}

func TestDamagedFilesAreSaidNotMedia(t *testing.T) {
	r := runner(t)
	junk := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(junk, bytes.Repeat([]byte("not a video "), 500), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Info(context.Background(), junk); !errors.HasCode(err, ErrInput) {
		t.Fatalf("junk: %v", err)
	}
	if _, err := r.Info(context.Background(), filepath.Join(t.TempDir(), "gone.mp3")); !errors.HasCode(err, ErrInput) {
		t.Fatalf("missing: %v", err)
	}
}

// A book of a thousand chapters names each before its sound; a title is
// not a length; the folder's name is no pattern.
func TestInfoReadsPastWhatTheFileSays(t *testing.T) {
	r := runner(t)
	r.Work = filepath.Join(t.TempDir(), "100%d x")
	if err := os.Mkdir(r.Work, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := ";FFMETADATA1\ntitle=Duration: 10:00:00.00\n"
	for i := range 1000 {
		meta += "[CHAPTER]\nTIMEBASE=1/1000\nSTART=" + itoa(i*10) + "\nEND=" + itoa(i*10+10) + "\ntitle=A chapter with a long enough name " + itoa(i) + "\n"
	}
	list := filepath.Join(t.TempDir(), "meta.txt")
	if err := os.WriteFile(list, []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	book := made(t, "book.m4a", "-i", tone(t, "b.wav", 10), "-i", list, "-map_metadata", "1", "-map_chapters", "1")
	info, err := r.Info(context.Background(), book)
	if err != nil || !info.Audio || info.Duration.Round(time.Second) != 10*time.Second {
		t.Fatalf("%+v, %v", info, err)
	}
	if pieces, _, err := r.AudioPieces(context.Background(), book, 5*time.Second, 0); err != nil || len(pieces) < 2 {
		t.Fatalf("%d pieces, %v", len(pieces), err)
	}
}

// Each picture is from its own moment, and one that cannot be taken does
// not lose the others.
func TestFrameRuns(t *testing.T) {
	runs := frameRuns(100*time.Second, 4, 360)
	if len(runs) != 4 {
		t.Fatalf("%d runs, want 4", len(runs))
	}
	for i, want := range []string{"12.500", "37.500", "62.500", "87.500"} {
		if args := runs[i]("x"); !slices.Contains(args, want) {
			t.Errorf("run %d is not at %s: %v", i, want, args)
		}
	}
	if len(frameRuns(0, 4, 360)) != 1 || len(frameRuns(4*time.Second, 4, 360)) != 1 {
		t.Error("a short video, or one of a length not said, is read once")
	}
}

// The file ffmpeg reads is a link the sandbox shows read-only: the
// person's file is never changed, and nothing is left behind.
func TestTheInputIsNeverChangedAndNothingLeft(t *testing.T) {
	r := runner(t)
	in := tone(t, "keep.mp3", 2)
	before, _ := os.ReadFile(in)
	if _, _, err := r.AudioPieces(context.Background(), in, time.Minute, 0); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(in)
	if !bytes.Equal(before, after) {
		t.Fatal("the input changed")
	}
	if left, _ := os.ReadDir(r.Work); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestNoSandboxNoRun(t *testing.T) {
	in := filepath.Join(t.TempDir(), "a.mp3")
	if err := os.WriteFile(in, []byte("not run"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Runner{Bin: os.Args[0], Box: failingBox{}}
	if _, err := r.Info(context.Background(), in); !errors.HasCode(err, ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
	if _, err := (Runner{}).Info(context.Background(), "x"); !errors.HasCode(err, ErrUnavailable) {
		t.Fatalf("no ffmpeg: got %v", err)
	}
}

// failingBox is a sandbox that cannot start anything.
type failingBox struct{}

func (failingBox) Start(context.Context, sandbox.Spec) (sandbox.Process, error) {
	return nil, errors.New(sandbox.ErrUnavailable, "no sandbox")
}

func TestPlainExt(t *testing.T) {
	for in, want := range map[string]string{
		"a.MP4": ".mp4", "b.m4a": ".m4a", "c": "", "d.tar.gz": ".gz",
		"e.$(rm)": "", "f.verylongext": "", "g.": "", "h.mp3;x": "",
	} {
		if got := plainExt(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestInfoOf(t *testing.T) {
	said := `Input #0, mp3, from 'file:input.mp3':
  Duration: 01:02:03.50, start: 0.025057, bitrate: 128 kb/s
  Stream #0:0: Audio: mp3 (mp3float), 44100 Hz, stereo, fltp, 128 kb/s
  Stream #0:1: Video: mjpeg (Baseline), yuvj420p, 600x600, 90k tbr (attached pic)`
	got := infoOf(said)
	want := time.Hour + 2*time.Minute + 3*time.Second + 500*time.Millisecond
	if got.Duration != want || !got.Audio || got.Video {
		t.Fatalf("%+v", got)
	}
	if got := infoOf("nothing"); got != (Info{}) {
		t.Fatalf("%+v", got)
	}
}

// A playlist made to read another file of the computer: ffmpeg alone
// reads it (it does, outside the sandbox); in the sandbox that file is
// not there, and nothing of it comes out.
func TestAPlaylistCannotReachOtherFiles(t *testing.T) {
	r := runner(t)
	secret := made(t, "secret.aac", "-f", "lavfi", "-i", "sine=duration=3", "-c:a", "aac")
	list := filepath.Join(t.TempDir(), "list.m3u8")
	playlist := "#EXTM3U\n#EXT-X-TARGETDURATION:3\n#EXTINF:3,\n" + secret + "\n#EXT-X-ENDLIST\n"
	if err := os.WriteFile(list, []byte(playlist), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := exec.Command(systemFFmpeg, "-hide_banner", "-loglevel", "error", "-protocol_whitelist", "file", "-i", "file:"+list, "-f", "null", "-") // #nosec G204 -- the case under test
	if b, err := outside.CombinedOutput(); err != nil {
		t.Skipf("this ffmpeg does not follow the playlist even unconfined: %v %s", err, b)
	}
	pieces, _, err := r.AudioPieces(context.Background(), list, time.Minute, 0)
	if err == nil {
		t.Fatalf("the sandboxed ffmpeg read a file outside: %d pieces", len(pieces))
	}
}

// Regression: invalid frame count or height returns ErrInput without panicking.
func TestFramesRejectsInvalidBounds(t *testing.T) {
	r := Runner{Bin: os.Args[0], Box: failingBox{}}
	for _, c := range []struct{ n, height int }{
		{-1, 240},
		{0, 240},
		{maxFrames + 1, 240},
		{1, minFrameHeight - 1},
		{1, maxFrameHeight + 1},
	} {
		if _, err := r.Frames(context.Background(), "unused.mp4", c.n, c.height); !errors.HasCode(err, ErrInput) {
			t.Errorf("n=%d height=%d: got %v, want ErrInput", c.n, c.height, err)
		}
	}
}

// Regression: extreme duration headers do not overflow time.Duration.
func TestInfoOfOverflowDuration(t *testing.T) {
	got := infoOf("  Duration: 9999999:00:00.00, bitrate: 128 kb/s\n")
	if got.Duration != 0 {
		t.Fatalf("expected 0 for overflowing duration, got %v", got.Duration)
	}
}

// Regression: clipArgs and audioPieceArgs apply -t on both input and output
// so long or malformed-PTS files cannot write unbounded output.
func TestMediaArgsBoundInputAndOutputDuration(t *testing.T) {
	countT := func(args []string) int {
		n := 0
		for i, a := range args {
			if a == "-t" && i+1 < len(args) {
				n++
			}
		}
		return n
	}
	if got := countT(clipArgs("in.mp4", time.Minute, 10*time.Minute, 360)); got != 2 {
		t.Fatalf("clipArgs has %d -t flags, want 2", got)
	}
	if got := countT(audioPieceArgs("in.mp3", 3*time.Minute, 4*time.Hour)); got != 2 {
		t.Fatalf("audioPieceArgs (bounded) has %d -t flags, want 2", got)
	}
	if got := countT(audioPieceArgs("in.mp3", 3*time.Minute, 0)); got != 0 {
		t.Fatalf("audioPieceArgs (unbounded) has %d -t flags, want 0", got)
	}
}

// Regression: writtenLimit skips symlinks and rejects output exceeding the cap
// without reading unbounded bytes into memory.
func TestWrittenEnforcesMaxOutputAndSkipsSymlinks(t *testing.T) {
	out := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.bin")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(out, "00-link.jpg")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(out, "01-ok.jpg"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := writtenLimit(out, 10)
	if err != nil || len(files) != 1 || string(files[0]) != "12345" {
		t.Fatalf("expected only regular file, got %q %v", files, err)
	}
	if err := os.WriteFile(filepath.Join(out, "02-too-big.jpg"), []byte("678901"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := writtenLimit(out, 10); !errors.HasCode(err, ErrRun) {
		t.Fatalf("expected ErrRun for oversized output, got %v", err)
	}
}

// Regression: placeInput copies a symlink's target as a regular file instead
// of hard-linking the symlink itself (which would dangle inside the sandbox).
func TestPlaceInputSymlink(t *testing.T) {
	src := filepath.Join(t.TempDir(), "real.mp3")
	if err := os.WriteFile(src, []byte("audio-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias.mp3")
	if err := os.Symlink(src, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	placed, err := placeInput(link, filepath.Join(t.TempDir(), "in"))
	if err != nil {
		t.Fatalf("placeInput: %v", err)
	}
	info, err := os.Lstat(placed)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected regular file, got info=%v err=%v", info, err)
	}
	got, err := os.ReadFile(placed)
	if err != nil || string(got) != "audio-bytes" {
		t.Fatalf("got %q %v", got, err)
	}
}
