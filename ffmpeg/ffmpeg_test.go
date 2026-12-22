package ffmpeg

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/agilira/go-errors"

	"github.com/agilira/ringil-agent-sdk/sandbox"
)

// systemFFmpeg is the test's ffmpeg: the system's, which makes the files
// the tests read; the package itself runs only the component's.
const systemFFmpeg = "/usr/bin/ffmpeg"

// runner is a Runner on the system's ffmpeg in this system's sandbox, or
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
	return Runner{Bin: systemFFmpeg, Box: box, Work: t.TempDir()}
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

func TestAudioPiecesCutsTheSoundInOrder(t *testing.T) {
	r := runner(t)
	in := video(t, "talk.mp4", 25, true)
	pieces, err := r.AudioPieces(context.Background(), in, 10*time.Second)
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
	if _, err := r.AudioPieces(context.Background(), video(t, "mute.mp4", 2, false), time.Minute); !errors.HasCode(err, ErrInput) {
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

// The file ffmpeg reads is a link the sandbox shows read-only: the
// person's file is never changed, and nothing is left behind.
func TestTheInputIsNeverChangedAndNothingLeft(t *testing.T) {
	r := runner(t)
	in := tone(t, "keep.mp3", 2)
	before, _ := os.ReadFile(in)
	if _, err := r.AudioPieces(context.Background(), in, time.Minute); err != nil {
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
	pieces, err := r.AudioPieces(context.Background(), list, time.Minute)
	if err == nil {
		t.Fatalf("the sandboxed ffmpeg read a file outside: %d pieces", len(pieces))
	}
}
