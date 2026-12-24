// Media.tsx: a picture or a video as the app shows it, everywhere
//
// Its place is sized before it loads (the width and height its file
// says, read by the server), breathing until it has loaded, then the
// media shown with a short fade (11/12). A picture loads as it nears
// the screen (the browser's own lazy loading); a video likewise, by an
// observer: many videos open at once are many players (WebKitGTK).

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import type { CSSProperties, SyntheticEvent } from "react";
import { ImageIcon } from "./icons";

// near: how far from the screen a video starts to load.
const near = "400px";
// frameWait: how long a video of a grid waits for its first frame, past
// its metadata, before it is shown without (its length, its place).
const frameWait = 1500;

export type MediaProps = {
  kind: "image" | "video";
  src: string;
  alt?: string;
  // width, height: the file's, when known: the place's shape before it
  // loads (the browser's aspect ratio from them).
  width?: number;
  height?: number;
  // className: the picture's or the video's own; boxClassName the
  // place's around it, style its too.
  className?: string;
  boxClassName?: string;
  style?: CSSProperties;
  // eager: loaded at once (one on the whole screen).
  eager?: boolean;
  // a video's: its controls, muted.
  controls?: boolean;
  muted?: boolean;
  // poster: a video's picture, shown at once (its place no longer
  // breathing) while the video loads behind it
  poster?: string;
  // onVideo: the video element mounted (another for another src), for a
  // player of the app's own
  onVideo?: (el: HTMLVideoElement | null) => void;
  onLoad?: (e: SyntheticEvent<HTMLImageElement>) => void;
};

export function Media(p: MediaProps) {
  // shownSrc: the src loaded: another src is another media, breathing
  // again until it has loaded (audit 11/12)
  const [shownSrc, setShownSrc] = useState("");
  const shown = shownSrc === p.src;
  const show = useCallback(() => {
    setShownSrc(p.src);
    setBrokenSrc("");
  }, [p.src]);
  // one that does not load: a picture's sign in its place, never the
  // browser's own broken one, and its words where they are nowhere else
  // (boxClassName media-told; audit 24/12)
  const [brokenSrc, setBrokenSrc] = useState("");
  const broken = brokenSrc === p.src;
  const fail = useCallback(() => {
    setShownSrc(p.src);
    setBrokenSrc(p.src);
  }, [p.src]);
  const box =
    "media" +
    (shown ? " media-shown" : " media-loading") +
    (broken ? " media-broken" : "") +
    (p.boxClassName ? " " + p.boxClassName : "");
  const sized = p.width && p.height ? { width: p.width, height: p.height } : {};
  return (
    <span className={box} style={p.style}>
      {p.kind === "video" ? (
        <Video
          key={p.src}
          {...p}
          sized={sized}
          onShown={show}
          onBroken={p.poster ? show : fail}
        />
      ) : (
        <Picture
          key={p.src}
          {...p}
          sized={sized}
          onShown={show}
          onBroken={fail}
        />
      )}
      {broken && <ImageIcon size={24} />}
      {broken && p.alt && (
        <span className="media-alt" aria-hidden>
          {p.alt}
        </span>
      )}
    </span>
  );
}

type Inner = MediaProps & {
  sized: { width?: number; height?: number };
  onShown: () => void;
  onBroken: () => void;
};

function Picture({
  src,
  alt,
  className,
  eager,
  sized,
  onShown,
  onBroken,
  onLoad,
}: Inner) {
  const ref = useRef<HTMLImageElement>(null);
  // one already loaded (from the cache) before its handler was there
  useLayoutEffect(() => {
    if (ref.current?.complete && ref.current.naturalWidth > 0) onShown();
  }, [src, onShown]);
  return (
    <img
      ref={ref}
      className={className}
      src={src}
      alt={alt ?? ""}
      loading={eager ? "eager" : "lazy"}
      decoding="async"
      {...sized}
      onLoad={(e) => {
        onShown();
        onLoad?.(e);
      }}
      // a picture that does not load stops breathing all the same
      onError={onBroken}
    />
  );
}

function Video({
  src,
  alt,
  className,
  eager,
  sized,
  controls,
  muted,
  poster,
  onVideo,
  onShown,
  onBroken,
}: Inner) {
  const ref = useRef<HTMLVideoElement>(null);
  useLayoutEffect(() => {
    onVideo?.(ref.current);
    return () => onVideo?.(null);
  }, [onVideo]);
  const [inSight, setInSight] = useState(!!eager);
  const wait = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => {
    const el = ref.current;
    if (inSight || !el) return;
    const seen = new IntersectionObserver(
      (entries) => {
        if (!entries.some((e) => e.isIntersecting)) return;
        setInSight(true);
        seen.disconnect();
      },
      { rootMargin: near },
    );
    seen.observe(el);
    return () => seen.disconnect();
  }, [inSight]);
  // a wait still running when it goes (another page) shows nothing of
  // its own: audit 11/12
  useEffect(() => () => clearTimeout(wait.current), []);
  // a poster loaded (kept by the browser, the grid's): shown at once
  useEffect(() => {
    if (!poster) return;
    const p = new Image();
    p.onload = () => shown();
    p.src = poster;
    return () => {
      p.onload = null;
    };
  }, [poster]);
  function shown() {
    clearTimeout(wait.current);
    onShown();
  }
  return (
    <video
      ref={ref}
      className={className}
      // not loaded until near: its place only, breathing. In a grid only
      // its head then (its first frame): a whole file each took one of
      // the six connections a page has, the pictures queued behind
      // (11/12); one on its own (eager: a panel, the whole screen) is
      // loaded to play
      src={inSight ? src : undefined}
      preload={!inSight ? "none" : eager ? "auto" : "metadata"}
      aria-label={alt}
      controls={controls}
      muted={muted}
      poster={poster}
      playsInline
      {...sized}
      // shown with a frame to show (WebKit has none yet at its metadata:
      // black, audit 11/12); in a grid, where it may load no more than
      // its head, at most a moment after its metadata all the same
      onLoadedData={shown}
      onLoadedMetadata={() => {
        if (eager) return;
        clearTimeout(wait.current); // another src's, on the same video
        wait.current = setTimeout(shown, frameWait);
      }}
      onError={() => {
        clearTimeout(wait.current);
        onBroken();
      }}
    />
  );
}
