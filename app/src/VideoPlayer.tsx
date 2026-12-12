import { useEffect, useRef, useState, type CSSProperties } from "react";
import { useI18n } from "./i18n";
import { Media } from "./Media";
import { length } from "./cover";
import {
  Glyph,
  place,
  seekByPointer,
  usePlayback,
  type Playback,
} from "./player";
import {
  ExpandIcon,
  ShrinkIcon,
  SpeakerIcon,
  SpeakerLoudIcon,
  SpeakerOffIcon,
} from "./icons";

// asleep: how long the controls stay, the pointer still, while it plays.
const asleep = 2000;
// skip: the step back and forward, in seconds, as the players people know.
const skip = 10;

// VideoPlayer is a video with the app's own player (12/12), as the
// players people know. Never played yet: a solid play in the middle
// (Vimeo's), its length in a corner, the bar only under the pointer.
// Once played (Netflix's, Antonio's reference): in the middle a thin
// white ring with the play, and while it plays a step back and forward
// of ten seconds beside it; at the bottom, over a shade, the time played, the
// line played (a seek, the time a click jumps to over the pointer), the
// length, the sound and the whole screen. White, which reads on any
// picture, a little soft (90%), whole under the pointer.
// The controls are there while it is paused; playing, they go as the
// pointer rests and come back as it moves. A click on the picture plays
// and stops it; the space and K too, J and L step. It plays where it is:
// in the chat at the chat's width, in the gallery on the whole screen.
// Never played at once (WebKitGTK stuck on a first frame, 11/12): by its
// own button.
export function VideoPlayer({
  src,
  title,
  width,
  height,
  duration,
  poster,
  eager,
  className,
  boxClassName,
  style,
}: {
  src: string;
  title: string;
  width?: number;
  height?: number;
  duration?: number;
  // poster: its frame, shown at once while the video loads
  poster?: string;
  eager?: boolean;
  className?: string;
  boxClassName?: string;
  style?: CSSProperties;
}) {
  const { t } = useI18n();
  const box = useRef<HTMLDivElement>(null);
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const play = usePlayback(video, duration);
  const [awake, setAwake] = useState(true);
  const [whole, setWhole] = useState(false);
  // started: played once. Before, a solid play (Vimeo's way) and its
  // length, legible on any picture; after, the ring (12/12, Antonio)
  const [started, setStarted] = useState(false);
  useEffect(() => {
    if (play.on) setStarted(true);
  }, [play.on]);
  // the time under the pointer on the line, while it is there
  const [aim, setAim] = useState<number | null>(null);
  const sleep = useRef<ReturnType<typeof setTimeout>>(undefined);
  // the controls: there while paused; playing, for a moment after the
  // pointer last moved
  const wake = () => {
    setAwake(true);
    clearTimeout(sleep.current);
    if (play.on) sleep.current = setTimeout(() => setAwake(false), asleep);
  };
  useEffect(wake, [play.on]);
  useEffect(() => () => clearTimeout(sleep.current), []);
  useEffect(() => {
    const changed = () => setWhole(document.fullscreenElement === box.current);
    document.addEventListener("fullscreenchange", changed);
    return () => document.removeEventListener("fullscreenchange", changed);
  }, []);
  const toggleWhole = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void box.current?.requestFullscreen?.().catch(() => {});
  };
  const step = (by: number) => {
    if (!play.total) return;
    // a step keeps it as it was, paused or playing, as the players do
    play.seek(Math.min(play.total, Math.max(0, play.at + by)), false);
    wake();
  };
  const bySeek = seekByPointer(play);
  const share = (x: number) => (play.total ? Math.min(1, x / play.total) : 0);
  const playLabel = t(play.on ? "pauseVideo" : "playVideo");
  // flash: the sign of what a click on the picture (or a key) did, shown
  // a moment in the middle, as YouTube's: with a mouse the middle has no
  // ring, and a click should be seen to land (12/12)
  const [flash, setFlash] = useState<{ kind: "play" | "pause"; n: number }>();
  const flip = () => {
    setFlash((f) => ({ kind: play.on ? "pause" : "play", n: (f?.n ?? 0) + 1 }));
    play.toggle();
  };
  return (
    <div
      ref={box}
      className={
        "video-player" +
        (started ? "" : " fresh") +
        (play.on && !awake ? " asleep" : "") +
        (whole ? " whole" : "") +
        (className ? " " + className : "")
      }
      style={style}
      onPointerMove={wake}
      onPointerLeave={() => {
        if (play.on) setAwake(false);
      }}
      onFocus={wake}
      onKeyDown={(e) => {
        // the keys people know: space and K play and stop it, J and L
        // step; a button's own space aside
        // the app's own shortcuts (Ctrl+K: search) are not the video's
        if (e.ctrlKey || e.metaKey || e.altKey) return;
        const el = e.target as HTMLElement;
        const key = e.key.toLowerCase();
        if ((key === " " && el.tagName !== "BUTTON") || key === "k") {
          e.preventDefault();
          flip();
        } else if (key === "j") step(-skip);
        else if (key === "l") step(skip);
        else if (key === "arrowup" || key === "arrowdown") {
          // the volume, a tenth at a time
          e.preventDefault();
          louder(play, key === "arrowup" ? 0.1 : -0.1);
        }
      }}
    >
      <Media
        kind="video"
        onVideo={setVideo}
        src={src}
        alt={title}
        width={width}
        height={height}
        eager={eager}
        poster={poster}
        boxClassName={boxClassName}
      />
      {/* its frame over it until it is played: WebKit paints a video
          not loaded yet black over its own poster (12/12) */}
      {poster && !started && (
        <img className="video-player-poster" src={poster} alt="" />
      )}
      {/* the picture's click, for the pointer: the keys have the bar's
          play, or the ring (one play to reach, one to hear read: audit
          12/12) */}
      <button
        type="button"
        className="video-player-toggle"
        tabIndex={-1}
        aria-hidden="true"
        onClick={flip}
      />
      {flash && started && (
        <span key={flash.n} className="video-player-flash" aria-hidden="true">
          <Glyph kind={flash.kind} />
        </span>
      )}
      {!started ? (
        <>
          <button
            type="button"
            className="video-player-start"
            aria-label={`${playLabel}: ${title}`}
            title={playLabel}
            onClick={play.toggle}
          >
            <Glyph kind="play" />
          </button>
          {play.total > 0 && (
            <span className="video-player-length" aria-hidden="true">
              {length(play.total)}
            </span>
          )}
        </>
      ) : (
        // paused, the ring alone; playing, the steps beside it, when
        // the pointer wakes the controls
        <div className="video-player-middle">
          {play.on && (
            <button
              type="button"
              className="video-player-skip"
              aria-label={t("backTen")}
              title={t("backTen")}
              onClick={() => step(-skip)}
            >
              <Skip back />
            </button>
          )}
          <button
            type="button"
            className="video-player-ring"
            aria-label={playLabel}
            title={playLabel}
            onClick={play.toggle}
          >
            <Glyph kind={play.on ? "pause" : "play"} />
          </button>
          {play.on && (
            <button
              type="button"
              className="video-player-skip"
              aria-label={t("forwardTen")}
              title={t("forwardTen")}
              onClick={() => step(skip)}
            >
              <Skip />
            </button>
          )}
        </div>
      )}
      <div className="video-player-bar">
        {/* the play of a mouse's player; a touch screen has the ring */}
        <button
          type="button"
          className="video-player-button video-player-bar-play"
          aria-label={playLabel}
          title={playLabel}
          onClick={play.toggle}
        >
          <Glyph kind={play.on ? "pause" : "play"} />
        </button>
        <span className="video-player-time">{length(play.at) || "0:00"}</span>
        <span
          className="video-player-line"
          onPointerDown={bySeek.onPointerDown}
          onPointerMove={(e) => {
            setAim(place(e, e.currentTarget) * play.total);
            bySeek.onPointerMove(e);
          }}
          onPointerLeave={() => setAim(null)}
        >
          <span className="video-player-track" />
          <span
            className="video-player-done"
            style={{ width: `${share(play.at) * 100}%` }}
          />
          <span
            className="video-player-dot"
            style={{ left: `${share(play.at) * 100}%` }}
          />
          {/* where a click jumps to, over the pointer on the line */}
          {aim !== null && play.total > 0 && (
            <span
              className="video-player-bubble"
              style={{ left: `${share(aim) * 100}%` }}
              aria-hidden="true"
            >
              {length(aim) || "0:00"}
            </span>
          )}
          {play.total > 0 && (
            <input
              type="range"
              aria-label={`${t("videoPosition")}: ${title}`}
              min={0}
              max={play.total}
              step={0.1}
              value={play.at}
              aria-valuetext={`${length(play.at) || "0:00"} / ${length(play.total)}`}
              onChange={(e) => play.seek(Number(e.target.value))}
              onKeyDown={(e) => {
                const by = { ArrowLeft: -5, ArrowRight: 5 }[e.key];
                if (!by) return;
                e.preventDefault();
                e.stopPropagation();
                step(by);
              }}
            />
          )}
        </span>
        <span className="video-player-time">
          {length(play.total) || "0:00"}
        </span>
        <Volume play={play} />
        <button
          type="button"
          className="video-player-button"
          aria-label={t(whole ? "wholeScreenOff" : "wholeScreen")}
          title={t(whole ? "wholeScreenOff" : "wholeScreen")}
          onClick={toggleWhole}
        >
          {whole ? <ShrinkIcon size={20} /> : <ExpandIcon size={20} />}
        </button>
      </div>
    </div>
  );
}

// louder steps the volume by by; muted, up is the level it had (audit
// 12/12: not a tenth), down stays none.
function louder(play: Playback, by: number) {
  if (play.muted) {
    if (by > 0) play.setVolume(play.volume);
    return;
  }
  play.setVolume(play.volume + by);
}

// Volume is the sound's button, its mute, with its level above it under
// the pointer or the focus (Netflix's way, 12/12): a short upright line,
// dragged or clicked, the arrows a tenth at a time.
function Volume({ play }: { play: Playback }) {
  const { t } = useI18n();
  const heard = play.muted ? 0 : play.volume;
  const by = (e: React.PointerEvent<HTMLElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    play.setVolume(r.height ? (r.bottom - e.clientY) / r.height : 0);
  };
  return (
    <span className="video-player-volume">
      <span className="video-player-level">
        <span
          className="video-player-level-line"
          role="slider"
          tabIndex={0}
          aria-label={t("volume")}
          aria-orientation="vertical"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(heard * 100)}
          aria-valuetext={`${Math.round(heard * 100)}%`}
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId);
            by(e);
          }}
          onPointerMove={(e) => {
            if (e.currentTarget.hasPointerCapture(e.pointerId)) by(e);
          }}
          onKeyDown={(e) => {
            const step = {
              ArrowUp: 0.1,
              ArrowRight: 0.1,
              ArrowDown: -0.1,
              ArrowLeft: -0.1,
            }[e.key];
            if (step === undefined) return;
            e.preventDefault();
            e.stopPropagation();
            louder(play, step);
          }}
        >
          <span className="video-player-level-track" />
          <span
            className="video-player-level-done"
            style={{ height: `${heard * 100}%` }}
          />
          <span
            className="video-player-level-dot"
            style={{ bottom: `${heard * 100}%` }}
          />
        </span>
      </span>
      <button
        type="button"
        className="video-player-button"
        aria-label={t(play.muted ? "soundOn" : "soundOff")}
        title={t(play.muted ? "soundOn" : "soundOff")}
        onClick={play.mute}
      >
        {heard === 0 ? (
          <SpeakerOffIcon size={20} />
        ) : heard <= 0.5 ? (
          <SpeakerIcon size={20} />
        ) : (
          <SpeakerLoudIcon size={20} />
        )}
      </button>
    </span>
  );
}

// Skip is the step's sign: a round arrow with its ten, back or forward.
function Skip({ back }: { back?: boolean }) {
  return (
    <svg
      viewBox="0 0 24 24"
      aria-hidden="true"
      style={back ? undefined : { transform: "scaleX(-1)" }}
    >
      <path
        d="M4.5 12a7.5 7.5 0 1 0 2.2-5.3L4.5 9"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <path
        d="M4.5 4.5V9H9"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <text
        x="12"
        y="15.2"
        textAnchor="middle"
        fontSize="7.5"
        fontWeight="700"
        fill="currentColor"
        style={
          back
            ? undefined
            : { transform: "scaleX(-1)", transformOrigin: "12px 12px" }
        }
      >
        {skip}
      </text>
    </svg>
  );
}
