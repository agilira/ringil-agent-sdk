import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { AudioCover, AudioRow } from "../src/AudioCover";
import { VideoPlayer } from "../src/VideoPlayer";
import { inTurn, MadeMedia, played } from "../src/Artifacts";
import type { Artifact } from "../src/types";

// 12/12: the app's own players, a sound's and a video's.
describe("a sound's cover in the gallery", () => {
  it("has no seek while its length is unknown", () => {
    const html = renderToStaticMarkup(
      <AudioCover id="a1" title="x" src="/x.mp3" />,
    );
    expect(html).not.toContain('type="range"');
  });
  it("says its title, its length and how to play it", () => {
    const html = renderToStaticMarkup(
      <AudioCover id="a1" title="Voiceover spot" src="/x.mp3" duration={192} />,
    );
    expect(html).toContain("Voiceover spot");
    expect(html).toContain("3:12");
    expect(html).toContain('aria-label="Play: Voiceover spot"');
    // its wave a seek, when its length is known
    expect(html).toContain('type="range"');
    expect(html).toContain('preload="none"');
    expect(html).toMatch(/class="audio-cover dark-tones kind-\w+/);
  });
});

describe("a sound in the chat", () => {
  const html = renderToStaticMarkup(
    <AudioRow
      id="a1"
      title="Voiceover spot"
      src="/x.mp3"
      duration={192}
      tools={<i className="tools-here" />}
    />,
  );
  it("is low and wide: its small cover with a note, one play", () => {
    expect(html).toMatch(/class="audio-row kind-\w+"/);
    expect(html).toContain("audio-row-art dark-tones");
    expect(html.match(/<circle/g)?.length).toBeGreaterThanOrEqual(3); // the note's
    expect(html.match(/aria-label="Play: Voiceover spot"/g)).toHaveLength(1);
  });
  it("says its kind, its length and its title, its tools beside", () => {
    expect(html).toContain("Audio · 3:12");
    expect(html).toContain("Voiceover spot");
    expect(html).toContain("tools-here");
  });
  it("has a wave with its reflection, a seek", () => {
    expect(html).toContain("wave wave-mirror");
    expect(html).toContain("wave-echo");
    expect(html).toContain('type="range"');
    expect(html).toContain('preload="none"');
  });
});

describe("a video in the app's own player", () => {
  const html = renderToStaticMarkup(
    <VideoPlayer
      title="Spot"
      src="/v.mp4"
      width={1920}
      height={1080}
      duration={65}
    />,
  );
  it("has the players' middle: a ring with the play, ten seconds each side", () => {
    expect(html).toContain("video-player-ring");
    // one play for the keys and the reader: the picture's own is hidden
    expect(html.match(/aria-label="Play"/g)).toHaveLength(1);
    expect(html).toMatch(
      /video-player-toggle" tabindex="-1" aria-hidden="true"/,
    );
    expect(html).toContain('aria-label="Back 10 seconds"');
    expect(html).toContain('aria-label="Forward 10 seconds"');
    expect(html).not.toContain("disc"); // the sound's, not the video's
    expect(html).not.toContain("controls");
  });
  it("has its bar: the time, the seek, the length, sound, full screen", () => {
    expect(html).toContain("0:00");
    expect(html).toContain('aria-label="Position: Spot"');
    expect(html).toContain("1:05");
    // the jump's time only under the pointer
    expect(html).not.toContain("video-player-bubble");
    expect(html).toContain('aria-label="Sound off"');
    expect(html).toContain('aria-label="Full screen"');
  });
  it("loads nothing until near (a chat's), all at once on the whole screen", () => {
    expect(html).toContain('preload="none"');
    const eager = renderToStaticMarkup(
      <VideoPlayer title="Spot" src="/v.mp4" eager />,
    );
    expect(eager).toContain('preload="auto"');
  });
});

describe("a turn's videos and sounds", () => {
  const art = (id: string, kind: string) =>
    ({ id, title: id, kind, path: id }) as Artifact;
  it("play in the chat, never as a card to the panel", () => {
    expect([...played].sort()).toEqual(["audio", "video"]);
    // nor opened in the panel as they are made
    expect(["image", "video", "audio"].every(inTurn)).toBe(true);
    expect(inTurn("html")).toBe(false);
    const html = renderToStaticMarkup(
      <MadeMedia
        items={[art("v.mp4", "video"), art("s.mp3", "audio")]}
        open={false}
        onReference={() => {}}
        onSaved={() => {}}
      />,
    );
    expect(html).toContain("made-video");
    expect(html).toContain("video-player");
    expect(html).toContain("audio-row");
    expect(html).not.toContain("artifact-card");
  });
  it("hold a video's place by its wrapper, so the player is never 0 wide", () => {
    const tall = {
      ...art("t.mp4", "video"),
      width: 720,
      height: 1280,
    } as Artifact;
    const html = renderToStaticMarkup(
      <MadeMedia
        items={[tall]}
        open={false}
        onReference={() => {}}
        onSaved={() => {}}
      />,
    );
    // audit 12/12: a fit-content wrapper around a size container was 0x0
    expect(html).toMatch(/class="made-video" style="width:min\(100%, 720px/);
    expect(html).toMatch(/<div class="video-player"(?! style)/);
  });
});
