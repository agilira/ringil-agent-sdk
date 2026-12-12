// player.tsx: what the app's own players share (12/12): the playback of
// a sound or a video, the wavy disc and the wave (cover.ts draws them).

import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { bars, disc, hole, length, lift, seed } from "./cover";

// The volume is one for all the app's media, kept between visits (12/12,
// Antonio): set on one, the next played has it. Its level only, never
// none: a mute is the player's own (audit 12/12: a video muted silenced
// every sound, whose players have no sound button).
const kept = "ringil.volume";
let level = 1;
try {
  const v = JSON.parse(localStorage.getItem(kept) ?? "null");
  if (v && typeof v.level === "number" && v.level > 0)
    level = clampLevel(v.level);
} catch {
  // no storage (tests) or a broken value: the defaults
}
function clampLevel(v: number) {
  return Math.min(1, Math.max(0, v));
}
function keep(to: number) {
  if (to <= 0 || to === level) return;
  level = to;
  try {
    localStorage.setItem(kept, JSON.stringify({ level }));
  } catch {
    // not kept: still this visit's
  }
}

// tail: a place this near the end is the end (seconds).
const tail = 0.25;
// stuck: how long a media just started may keep its first frame before
// it is woken (ms).
const stuck = 1000;

// landing is where a seek to `to` lands in a media of total seconds: at
// its end or past it, over (back to its start, stopped).
export function landing(to: number, total: number) {
  const over = total > 0 && to >= total - tail;
  return { over, place: over ? 0 : Math.max(0, to) };
}

// place is where a pointer is along an element, 0 to 1.
export function place(e: { clientX: number }, el: Element) {
  const r = el.getBoundingClientRect();
  return r.width ? Math.min(1, Math.max(0, (e.clientX - r.left) / r.width)) : 0;
}

// seekByPointer are the handlers that seek a line where the pointer is,
// pressed and dragged: the place the pointer and the bubble say (the
// native range's own maps a click over its width less its thumb, up to
// 24 px off: audit 12/12). The range stays, for the keys.
export function seekByPointer(play: Playback) {
  const to = (e: React.PointerEvent<HTMLElement>) =>
    play.seek(place(e, e.currentTarget) * play.total);
  return {
    onPointerDown: (e: React.PointerEvent<HTMLElement>) => {
      if (!play.total || e.button !== 0) return;
      e.currentTarget.setPointerCapture?.(e.pointerId);
      to(e);
    },
    onPointerMove: (e: React.PointerEvent<HTMLElement>) => {
      if (e.currentTarget.hasPointerCapture?.(e.pointerId)) to(e);
    },
  };
}

// playing is the one media playing: another started stops it, as a
// player's (two at once are noise).
let playing: HTMLMediaElement | null = null;

// Playback is a media's state as its player shows it, and what it does.
export type Playback = {
  on: boolean;
  at: number;
  total: number;
  muted: boolean;
  volume: number;
  toggle: () => void;
  seek: (to: number, play?: boolean) => void;
  mute: () => void;
  setVolume: (v: number) => void;
};

// usePlayback follows the media element el: playing or not, where, how
// long (known: the server's length, before the file's own). One started
// stops the one playing; one gone falls silent. The element is the one
// mounted now (a state, not a ref): another src mounts another, and its
// events are followed (audit 12/12: a new version's video played with
// its controls still on the old one).
export function usePlayback(
  el: HTMLMediaElement | null,
  known?: number,
): Playback {
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [total, setTotal] = useState(known ?? 0);
  const [muted, setMuted] = useState(false);
  const [volume, setLevel] = useState(level);
  // a place asked before the file was read (preload none): WebKit drops a
  // seek then, so it waits for the file's head (audit 12/12)
  const pending = useRef<number | null>(null);
  // wanted: whether the person last asked it to play. A play nobody asked
  // is stopped: a pause given while a seek was on its way, WebKit played
  // again once it landed (audit 12/12). waking: the watchdog's own stop
  // and start, which change nothing of it
  const wanted = useRef(false);
  const waking = useRef(false);
  useEffect(() => {
    if (!el) return;
    // WebKit (GStreamer) may say it plays and stay on the first frame, all
    // the file there (audit 12/12: 1 in 10, then 1 in 30 on the whole
    // screen). A moment after it starts, if its time has not moved, it is
    // woken in steps: stopped and started again; if still, its pipeline
    // read again (load) from where it was, then started. Twice at most for
    // a play: never a loop (a repeated stop and start did not wake it)
    let watch: ReturnType<typeof setTimeout> | undefined;
    let tries = 0;
    const wake = (from: number) => {
      tries += 1;
      waking.current = true;
      if (tries === 1) el.pause();
      else {
        if (from > 0) pending.current = from;
        el.load();
      }
      void el
        .play()
        .catch(() => {})
        .finally(() => (waking.current = false));
    };
    const playingNow = () => {
      clearTimeout(watch);
      const from = el.currentTime;
      watch = setTimeout(() => {
        if (el.paused || el.currentTime !== from || el.readyState < 2) {
          tries = 0; // it moves: the next play starts afresh
          return;
        }
        if (tries < 2) wake(from);
      }, stuck);
    };
    const play = () => {
      if (!wanted.current) {
        el.pause();
        return;
      }
      if (playing && playing !== el) playing.pause();
      playing = el;
      setOn(true);
    };
    // stopped by anything (another started, its end): it rests stopped
    const pause = () => {
      if (waking.current) return;
      setOn(false);
      wanted.current = false;
    };
    // at its end, back to its start: played again from there
    const ended = () => {
      wanted.current = false;
      setOn(false);
      el.currentTime = 0;
      setAt(0);
    };
    // while a place waits for the file, the line stays on it
    const time = () => {
      if (pending.current === null) setAt(el.currentTime);
    };
    const meta = () => {
      if (isFinite(el.duration) && el.duration > 0) setTotal(el.duration);
      if (pending.current !== null && el.readyState > 0) {
        el.currentTime = pending.current;
        pending.current = null;
      }
    };
    const on: [string, () => void][] = [
      ["play", play],
      ["playing", playingNow],
      ["pause", pause],
      ["ended", ended],
      ["timeupdate", time],
      ["loadedmetadata", meta],
      ["durationchange", meta],
    ];
    el.volume = level;
    setLevel(level);
    setMuted(el.muted); // another element: its own
    for (const [name, f] of on) el.addEventListener(name, f);
    meta();
    return () => {
      for (const [name, f] of on) el.removeEventListener(name, f);
      clearTimeout(watch);
      el.pause();
      if (playing === el) playing = null;
    };
  }, [el]);
  const start = useCallback((el: HTMLMediaElement) => {
    wanted.current = true;
    // the volume last set, on another media maybe
    el.volume = level;
    setLevel(level);
    void el.play().catch(() => setOn(false));
  }, []);
  const stop = (el: HTMLMediaElement) => {
    wanted.current = false;
    el.pause();
  };
  return {
    on,
    at,
    total,
    muted,
    volume,
    toggle: () => {
      if (!el) return;
      if (el.paused) start(el);
      else stop(el);
    },
    // a place: a click on the line plays from there, as a player's; a
    // step (the keys, the ten seconds) keeps it as it was. At its end (or
    // past it) it is over, as one played to the end: back to its start,
    // stopped. Never a seek onto the very end: WebKit then stuck on 0:00
    // saying it played, or started again (audit 12/12)
    seek: (to: number, play = true) => {
      if (!el) return;
      const { over, place } = landing(to, total);
      if (over) stop(el);
      if (el.readyState === 0) pending.current = place;
      else el.currentTime = place;
      setAt(place);
      if (!over && play && el.paused) start(el);
    },
    // The volume and the mute are the player's as it sets them, never
    // read back: WebKit's video says the one set a step before (audit
    // 12/12: the slider, the mute and the level kept a step behind).
    mute: () => {
      if (!el) return;
      el.muted = !muted;
      setMuted(!muted);
    },
    // none is muted, so the sign says it (the level kept stays the last
    // heard); any other is heard
    setVolume: (v: number) => {
      if (!el) return;
      const to = clampLevel(v);
      if (to > 0) {
        el.volume = to;
        setLevel(to);
        keep(to);
      }
      el.muted = to === 0;
      setMuted(to === 0);
    },
  };
}

// Glyph is a player's sign, filled: play, pause, or a note (a sound's).
export type GlyphKind = "play" | "pause" | "note";
export function Glyph({
  kind,
  className,
}: {
  kind: GlyphKind;
  className?: string;
}) {
  return (
    <svg className={className} viewBox="0 0 24 24" aria-hidden="true">
      {kind === "pause" && (
        <>
          <rect x="6" y="4" width="4" height="16" rx="2" />
          <rect x="14" y="4" width="4" height="16" rx="2" />
        </>
      )}
      {kind === "play" && (
        <path d="M8 4.8v14.4a1.5 1.5 0 0 0 2.3 1.3l11-7.2a1.5 1.5 0 0 0 0-2.6l-11-7.2A1.5 1.5 0 0 0 8 4.8Z" />
      )}
      {kind === "note" && (
        <>
          <circle cx="7" cy="17.5" r="3" />
          <circle cx="17" cy="15.5" r="3" />
          <path d="M8.6 17.5V6.4a1 1 0 0 1 .8-1l9.4-2a1 1 0 0 1 1.2 1v11.1h-2.4V7.1l-6.6 1.4v9z" />
        </>
      )}
    </svg>
  );
}

// Disc is the wavy disc with its glyph in its hole, the media's colour
// (its container's kind-*). It breathes while moving: its waves run and
// grow deeper, and settle back when it stops, never a jump; its edge
// drawn again each frame by hand (no render for each); still for one who
// asked for less motion.
export function Disc({
  id,
  glyph,
  moving,
  className,
}: {
  id: string;
  glyph: GlyphKind;
  moving: boolean;
  className?: string;
}) {
  const s = seed(id);
  const gradient = "disc" + useId().replace(/[^\w-]/g, "");
  const edge = useRef<SVGPathElement>(null);
  const breath = useRef({ t: 0, deep: 1 });
  useEffect(() => {
    const path = edge.current;
    const b = breath.current;
    if (!path || (!moving && b.deep === 1)) return;
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    let frame = 0;
    let last = 0;
    const draw = (now: number) => {
      const dt = last ? Math.min(0.1, (now - last) / 1000) : 0;
      last = now;
      b.t += dt;
      // a third of a second to grow, as long to settle
      b.deep = moving
        ? Math.min(lift, b.deep + dt * 1.5)
        : Math.max(1, b.deep - dt * 1.5);
      path.setAttribute("d", disc(s, b.t, b.deep));
      if (moving || b.deep > 1) frame = requestAnimationFrame(draw);
    };
    frame = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(frame);
  }, [moving, s]);
  return (
    <div
      className={"disc" + (className ? " " + className : "")}
      aria-hidden="true"
    >
      <svg className="disc-shape" viewBox="0 0 100 100">
        <defs>
          <linearGradient id={gradient} x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" className="disc-light" />
            <stop offset="1" className="disc-deep" />
          </linearGradient>
        </defs>
        <path ref={edge} d={disc(s)} fill={`url(#${gradient})`} />
        <circle cx="50" cy="50" r={hole} className="disc-hole" />
      </svg>
      <Glyph kind={glyph} className="disc-glyph" />
    </div>
  );
}

// Wave is a player's wave of n bars, the part played in the full colour,
// a seek over it once the length is known (the arrows a player's step:
// five seconds). Under the pointer, the bars up to it in a tint between,
// and over it the time a click jumps to, as the video's line (12/12).
// Mirrored, a lighter reflection under it (the chat's).
export function Wave({
  id,
  n,
  play,
  label,
  mirror,
}: {
  id: string;
  n: number;
  play: Playback;
  label: string;
  mirror?: boolean;
}) {
  const heights = useMemo(() => bars(seed(id), n), [id, n]);
  // the time under the pointer, while it is on the wave
  const [aim, setAim] = useState<number | null>(null);
  // the bars stand on a line, their reflection hangs under it
  const line = mirror ? 20 : 10;
  const h = mirror ? 28 : 20;
  const drawn = useMemo(
    () => (
      <svg
        viewBox={`0 0 ${n * 4} ${h}`}
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        {heights.map((v, k) =>
          mirror ? (
            <g key={k}>
              <rect
                x={k * 4 + 0.75}
                y={line - v * 19}
                width={2.5}
                height={v * 19}
              />
              <rect
                className="wave-echo"
                x={k * 4 + 0.75}
                y={line + 1}
                width={2.5}
                height={v * 7}
              />
            </g>
          ) : (
            <rect
              key={k}
              x={k * 4 + 0.75}
              y={line - v * 10}
              width={2.5}
              height={v * 20}
              rx={1.25}
            />
          ),
        )}
      </svg>
    ),
    [heights, line, h, mirror, n],
  );
  const { at, total, seek } = play;
  const bySeek = seekByPointer(play);
  const share = (x: number) => (total ? Math.min(1, x / total) : 0);
  const clip = (x: number) => ({
    clipPath: `inset(0 ${(1 - share(x)) * 100}% 0 0)`,
  });
  return (
    <span
      className={"wave" + (mirror ? " wave-mirror" : "")}
      onPointerDown={bySeek.onPointerDown}
      onPointerMove={(e) => {
        if (!total) return;
        setAim(place(e, e.currentTarget) * total);
        bySeek.onPointerMove(e);
      }}
      onPointerLeave={() => setAim(null)}
    >
      {drawn}
      {/* up to the pointer, the part a click would skip to */}
      {aim !== null && (
        <span className="wave-aimed" style={clip(aim)}>
          {drawn}
        </span>
      )}
      <span className="wave-played" style={clip(at)}>
        {drawn}
      </span>
      {aim !== null && (
        <span
          className="wave-bubble"
          // kept inside the wave at its ends (audit 12/12: cut at 0:00)
          style={{
            left: `clamp(20px, ${share(aim) * 100}%, calc(100% - 20px))`,
          }}
          aria-hidden="true"
        >
          {length(aim) || "0:00"}
        </span>
      )}
      {total > 0 && (
        <input
          type="range"
          aria-label={label}
          min={0}
          max={total}
          step={0.1}
          value={at}
          aria-valuetext={`${length(at) || "0:00"} / ${length(total)}`}
          onChange={(e) => seek(Number(e.target.value))}
          onKeyDown={(e) => {
            const step = { ArrowLeft: -5, ArrowRight: 5 }[e.key];
            if (!step) return;
            e.preventDefault();
            seek(Math.min(total, Math.max(0, at + step)), false);
          }}
        />
      )}
    </span>
  );
}
