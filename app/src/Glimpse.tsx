// Glimpse.tsx: an artifact's card drawn small (14/12, Antonio): a page in
// its own colours, its heading and first words; a document's sheet with
// its heading and first lines; code's first lines; any other file its
// kind's icon on its sheet. Drawn from what the server read of the file
// (its look), never the file run: nothing of a page executes here.
import { useEffect, useRef, useState } from "react";
import { artifactContent, enc } from "./api";
import { KindTile, categoryOf } from "./category";
import type { Artifact, Look } from "./types";

// pageWidth is the width a page's thumbnail is laid out at, as on a
// computer's screen, then drawn at its sheet's.
const pageWidth = 1280;

// dark: a colour (#rrggbb) on which text is light.
export function dark(hex: string): boolean {
  const n = parseInt(hex.slice(1), 16);
  const [r, g, b] = [(n >> 16) & 255, (n >> 8) & 255, n & 255];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b < 128;
}

// pageColours are what a page loading is drawn in: its own, else white
// paper; its ink, else one that reads on its paper.
export function pageColours(look: Look | undefined) {
  const paper = look?.paper ?? "#ffffff";
  const ink = look?.ink ?? (dark(paper) ? "#f5f5f5" : "#1f1f1f");
  return { paper, ink };
}

export function Glimpse({ a }: { a: Artifact }) {
  const category = categoryOf(a);
  const look = a.look;
  if (category === "web") return <PageGlimpse a={a} />;
  const words = look?.heading || look?.lines?.length;
  return (
    <span
      className={"glimpse glimpse-" + category + " kind-" + category}
      aria-hidden="true"
    >
      <span className="glimpse-sheet">
        {words ? (
          <>
            {look?.heading && (
              <span className="glimpse-heading">{look.heading}</span>
            )}
            <Lines lines={look?.lines} />
          </>
        ) : (
          <KindTile category={category} />
        )}
      </span>
    </span>
  );
}

// PageGlimpse is a page as it is, small (14/12, Antonio: drawn from its
// colours alone it was not recognised): its view laid out at a screen's
// width, run with no script (a sandbox of nothing: no animation, nothing
// executed), loaded once its card is near the screen; a skeleton on its
// paper while it loads.
// settle is how long a page loaded is given to draw; fade its coming in
// (the CSS's .glimpse-frame).
const settle = 120;
const fade = 400;
const seenPages = new Set<string>();
const maxSeenPages = 500;

function pageKey(a: Artifact): string {
  return a.version ? `${a.id}:${a.version}` : "";
}

function rememberPage(key: string) {
  if (!key) return;
  seenPages.delete(key);
  seenPages.add(key);
  if (seenPages.size > maxSeenPages) {
    const first = seenPages.values().next().value;
    if (first !== undefined) seenPages.delete(first);
  }
}

export function resetSeenPages() {
  seenPages.clear();
}

function PageGlimpse({ a }: { a: Artifact }) {
  const look = a.look;
  const c = pageColours(look);
  const key = pageKey(a);
  const sheet = useRef<HTMLSpanElement>(null);
  const [scale, setScale] = useState(0);
  const [near, setNear] = useState(false);
  const [warm, setWarm] = useState(() => key !== "" && seenPages.has(key));
  const [loaded, setLoaded] = useState(false);
  const [gone, setGone] = useState(false);
  const live = useRef(true);
  const prevKey = useRef(key);
  const settleTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const fadeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clearTimers = () => {
    if (settleTimer.current !== null) {
      clearTimeout(settleTimer.current);
      settleTimer.current = null;
    }
    if (fadeTimer.current !== null) {
      clearTimeout(fadeTimer.current);
      fadeTimer.current = null;
    }
  };
  useEffect(() => {
    // on again when mounted again (StrictMode mounts twice: audit 14/12)
    live.current = true;
    return () => {
      live.current = false;
      clearTimers();
    };
  }, []);
  useEffect(() => {
    if (prevKey.current === key) return;
    prevKey.current = key;
    clearTimers();
    const already = key !== "" && seenPages.has(key);
    setWarm(already);
    setLoaded(false);
    setGone(false);
  }, [key]);
  // shown a moment after it loads, once drawn (it did not come in pieces
  // then: 14/12, Antonio), its skeleton away when it is in; a version
  // already seen keeps its skeleton only until it is in: no settle, no fade
  function shown() {
    rememberPage(key);
    if (warm) {
      setLoaded(true);
      setGone(true);
      return;
    }
    clearTimers();
    settleTimer.current = setTimeout(() => {
      settleTimer.current = null;
      if (!live.current) return;
      setLoaded(true);
      fadeTimer.current = setTimeout(() => {
        fadeTimer.current = null;
        if (live.current) setGone(true);
      }, fade);
    }, settle);
  }
  useEffect(() => {
    const el = sheet.current;
    if (!el) return;
    const fit = () => {
      if (el.clientWidth > 0) setScale(el.clientWidth / pageWidth);
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(el);
    // loaded once near the screen, by us (WebKit's lazy frames load all)
    const seen = new IntersectionObserver(
      (es) => {
        if (es.some((e) => e.isIntersecting)) {
          setNear(true);
          seen.disconnect();
        }
      },
      { rootMargin: "200px" },
    );
    seen.observe(el);
    return () => {
      watch.disconnect();
      seen.disconnect();
    };
  }, []);
  return (
    <span className="glimpse glimpse-page kind-web" aria-hidden="true">
      <span
        ref={sheet}
        className="glimpse-sheet"
        style={{ background: c.paper, color: c.ink }}
      >
        {/* while it loads: bars on its paper, in its ink, pulsing; they
            fade as the page comes */}
        {!gone && (
          <span className={"glimpse-loading" + (loaded ? " gone" : "")}>
            <span className="glimpse-skeleton wide" />
            <span className="glimpse-skeleton" />
            <span className="glimpse-skeleton short" />
          </span>
        )}
        {near && scale > 0 && (
          <iframe
            className={
              "glimpse-frame" +
              (warm ? " instant" : "") +
              (loaded ? " loaded" : "")
            }
            src={`${artifactContent(a.id)}?view&v=${enc(a.version ?? "")}`}
            sandbox=""
            // its videos, sounds, mic, camera and location never run here
            allow="autoplay 'none'; microphone 'none'; camera 'none'; geolocation 'none'"
            scrolling="no"
            tabIndex={-1}
            title=""
            style={{ width: pageWidth, transform: `scale(${scale})` }}
            onLoad={shown}
          />
        )}
      </span>
    </span>
  );
}

// Lines are a look's first lines; none, a few drawn as bars.
function Lines({ lines }: { lines?: string[] }) {
  if (!lines?.length)
    return (
      <>
        <span className="glimpse-skeleton" />
        <span className="glimpse-skeleton short" />
      </>
    );
  return (
    <>
      {lines.map((l, i) => (
        <span key={i} className="glimpse-line">
          {l || " "}
        </span>
      ))}
    </>
  );
}
