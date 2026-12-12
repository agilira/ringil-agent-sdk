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
    <AudioRow id="a1" title="Voiceover spot" src="/x.mp3" duration={192} />,
  );
  it("is low and wide: its small cover with a note, one play", () => {
    expect(html).toMatch(/class="audio-row kind-\w+"/);
    expect(html).toContain("audio-row-art dark-tones");
    expect(html.match(/<circle/g)?.length).toBeGreaterThanOrEqual(3); // the note's
    expect(html.match(/aria-label="Play: Voiceover spot"/g)).toHaveLength(1);
  });
  it("says its kind, its length and its title", () => {
    expect(html).toContain("Audio · 3:12");
    expect(html).toContain("Voiceover spot");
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
  it("shows a solid play and its length before it was ever played", () => {
    // 12/12: the ring read poorly on a light picture; Vimeo's way first
    expect(html).toContain("video-player fresh");
    expect(html).toContain('class="video-player-start"');
    expect(html).toContain('class="video-player-length"');
    // one play for the keys and the reader: the picture's own is hidden
    expect(html.match(/aria-label="Play: Spot"/g)).toHaveLength(1);
    expect(html).toMatch(
      /video-player-toggle" tabindex="-1" aria-hidden="true"/,
    );
    // the ring and its steps only once played
    expect(html).not.toContain("video-player-ring");
    expect(html).not.toContain("Back 10 seconds");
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
  it("has its play first in its bar, and no sign of a click yet", () => {
    // 12/12: with a mouse the bar is the player
    expect(html).toMatch(
      /<div class="video-player-bar"><button type="button" class="video-player-button video-player-bar-play" aria-label="Play"/,
    );
    expect(html).not.toContain("video-player-flash");
  });
  it("shows its kept frame while it loads, when it has one", () => {
    // 12/12: no grey breathing on the whole screen, the frame at once
    const kept = renderToStaticMarkup(
      <VideoPlayer title="Spot" src="/v.mp4" poster="/v.jpg" eager />,
    );
    expect(kept).toContain('poster="/v.jpg"');
    expect(kept).toContain(
      '<img class="video-player-poster" src="/v.jpg" alt=""/>',
    );
    expect(html).not.toContain("poster=");
  });
  it("has its volume over the sound's button, full at first", () => {
    // 12/12: a level, not only the mute
    expect(html).toMatch(
      /video-player-volume[^]*role="slider"[^]*aria-label="Volume"[^]*aria-valuenow="100"[^]*aria-label="Sound off"/,
    );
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
        onChanged={() => {}}
      />,
    );
    expect(html).toContain("made-video");
    expect(html).toContain("video-player");
    expect(html).toContain("audio-row");
    expect(html).not.toContain("artifact-card");
    // each alone with its ⋯ beside it, outside the media (12/12)
    expect(html).toMatch(
      /class="made-video"[^]*?<span class="made-image-tools">/,
    );
    expect(html).toMatch(
      /class="made-audio" data-seen="[^"]*"><div class="audio-row[^]*?<span class="made-image-tools">/,
    );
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
        onChanged={() => {}}
      />,
    );
    // audit 12/12: a fit-content wrapper around a size container was 0x0
    expect(html).toMatch(/class="made-video" style="width:min\(100%, 720px/);
    expect(html).toMatch(/<div class="video-player fresh"(?! style)/);
  });
});
