// Glimpse.tsx: an artifact's card drawn small (14/12, Antonio): a page as
// its picture, which the server has drawn once for each version (28/12:
// each page opened whole was slow); a document's sheet with its heading
// and first lines; code's first lines; any other file its kind's icon on
// its sheet. Never the file run: nothing of a page executes here.
import { useEffect, useState } from "react";
import { api, artifactPreview } from "./api";
import { KindTile, categoryOf } from "./category";
import type { Artifact, Look } from "./types";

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
  // a picture that cannot be had: its card is drawn from its look, until
  // the list says another
  const [without, setWithout] = useState("");
  const version = [a.id, a.version, a.preview].join(":");
  if ((a.preview || a.preview_due) && without !== version)
    return <Picture a={a} onNone={() => setWithout(version)} />;
  const words = look?.heading || look?.lines?.length;
  const c = category === "web" ? pageColours(look) : null;
  return (
    <span
      className={"glimpse glimpse-" + category + " kind-" + category}
      aria-hidden="true"
    >
      <span
        className="glimpse-sheet"
        style={c ? { background: c.paper, color: c.ink } : undefined}
      >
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

// line has the pictures asked one at a time: the browser opens few
// connections, and each would hold one until its page is drawn.
let line: Promise<unknown> = Promise.resolve();

// drawAnew has the server draw a's picture, and gives its name once kept.
function drawAnew(a: Artifact, signal: AbortSignal): Promise<string> {
  const mine = line.then(async () => {
    signal.throwIfAborted(); // its card gone meanwhile
    const path = artifactPreview(a.id);
    return (await api<{ preview: string }>(path, "POST", undefined, signal))
      .preview;
  });
  line = mine.catch(() => undefined);
  return mine;
}

// Picture is a file's picture on its sheet: the one kept at once, the one
// before while a new one is drawn; with none yet, a skeleton on its paper.
function Picture({ a, onNone }: { a: Artifact; onNone: () => void }) {
  const c = pageColours(a.look);
  const category = categoryOf(a);
  // the one the list says too: a document's style changed, its file is the
  // same, and another is due (audit 28/12)
  const version = [a.id, a.version, a.preview].join(":");
  // made: the one drawn since the list was read, for that version
  const [made, setMade] = useState({ version: "", name: "" });
  // lost: one kept that is there no more, drawn again
  const [lost, setLost] = useState<string | null>(null);
  const [loaded, setLoaded] = useState(false);
  const name = made.version === version ? made.name : (a.preview ?? "");
  const isGone = made.version !== version && lost === name;
  const showImg = Boolean(name && !isGone);
  const due = made.version !== version && (a.preview_due || isGone);
  useEffect(() => {
    if (!due) return;
    const gone = new AbortController();
    drawAnew(a, gone.signal)
      .then((name) => {
        if (!gone.signal.aborted) setMade({ version, name });
      })
      .catch(() => {
        // not drawn: the one before stays, if there is one
        if (!gone.signal.aborted && (!a.preview || lost === a.preview))
          onNone();
      });
    return () => gone.abort();
  }, [version, due]);
  return (
    <span
      className={"glimpse glimpse-page kind-" + category}
      aria-hidden="true"
    >
      <span
        className="glimpse-sheet"
        style={{ background: c.paper, color: c.ink }}
      >
        {(!loaded || !showImg) && (
          <span className="glimpse-loading">
            <span className="glimpse-skeleton wide" />
            <span className="glimpse-skeleton" />
            <span className="glimpse-skeleton short" />
          </span>
        )}
        {showImg && (
          <img
            className={"glimpse-picture" + (loaded ? " loaded" : "")}
            src={`${artifactPreview(a.id)}?v=${name}`}
            alt=""
            draggable={false}
            onLoad={() => setLoaded(true)}
            onError={() => {
              setLoaded(false);
              if (made.version === version) onNone();
              else setLost(name);
            }}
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
