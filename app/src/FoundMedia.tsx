// FoundMedia.tsx: the media the agent found in the gallery, in the chat
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

import { useEffect, useState, type CSSProperties } from "react";
import { api, enc } from "./api";
import { sizedPlace } from "./Artifacts";
import { AudioRow } from "./AudioCover";
import { content, ratio, thumb, viewable } from "./Gallery";
import { PlayIcon } from "./icons";
import { Media } from "./Media";
import { length } from "./cover";
import { MediaViewer } from "./MediaViewer";
import { seen } from "./opened";
import type { GalleryItem } from "./types";
import type { Step } from "./Turns";

// shownIn are the media a call of details shows, by their IDs in the
// order of their numbers: the server numbers those to be seen.
function shownIn(st: Step): string[] {
  if (st.kind !== "call" || st.worker || st.call.name !== "details") return [];
  const input = (st.call.input ?? {}) as { kind?: unknown };
  if (input.kind !== "media" || !st.result || st.result.is_error) return [];
  try {
    // what the agent is told of them goes before
    const at = st.result.content.split("\n").find((l) => l.startsWith("["));
    const list: unknown = JSON.parse(at ?? "");
    if (!Array.isArray(list)) return [];
    return list
      .filter((x) => typeof x?.id === "string" && typeof x?.number === "number")
      .map((x) => x.id as string);
  } catch {
    return [];
  }
}

// foundMedia are those a turn shows: its last search's, so that "the
// second" is one alone. None once the turn went on to change one: it knew
// which.
export function foundMedia(steps: Step[]): string[] {
  let ids: string[] = [];
  for (const st of steps) {
    const now = shownIn(st);
    if (now.length > 0) ids = now;
    else if (changesMedia(st)) ids = [];
  }
  return ids;
}

function changesMedia(st: Step) {
  if (st.kind !== "call" || st.call.name !== "details") return false;
  const input = (st.call.input ?? {}) as { kind?: unknown; set?: unknown };
  return input.kind === "media" && !!input.set;
}

// FoundMedia shows them in a grid, each with its number, to be chosen by
// it (24/12, Antonio: seen, not listed by the chat they were made in); a
// click shows one on the whole screen. One deleted since keeps no place,
// and the others their numbers.
export function FoundMedia({ ids }: { ids: string[] }) {
  const [items, setItems] = useState<(GalleryItem | null)[]>([]);
  const [at, setAt] = useState("");
  const key = ids.join(",");
  useEffect(() => {
    let on = true;
    void Promise.all(
      ids.map((id) =>
        api<GalleryItem>(`/v1/gallery/${enc(id)}`).catch(() => null),
      ),
    ).then((all) => on && setItems(all));
    return () => {
      on = false;
    };
  }, [key]);
  const here = items.filter((x) => x !== null);
  if (here.length === 0) return null;
  const n = here.length;
  // one alone, seen, is as an image made: never larger than it is, whole in
  // the window
  const alone = n === 1 && here[0].kind !== "audio";
  return (
    <>
      <div
        className={"made-images found-media" + (alone ? " made-one" : "")}
        style={{ "--columns": n === 4 ? 2 : Math.min(n, 3) } as CSSProperties}
      >
        {items.map(
          (it, i) =>
            it && (
              <div
                key={it.id}
                className={`made-image found-${it.kind}`}
                style={alone ? sizedPlace(it, true) : undefined}
              >
                {it.kind === "audio" ? (
                  <AudioRow
                    id={it.id}
                    title={it.title}
                    src={content(it)}
                    duration={it.duration}
                  />
                ) : (
                  <button
                    className="made-image-view"
                    onClick={() => setAt(it.id)}
                    aria-label={`${i + 1}. ${it.title}`}
                  >
                    <Media
                      kind={
                        it.kind === "video" && !it.poster ? "video" : "image"
                      }
                      src={
                        it.kind === "video" && !it.poster
                          ? content(it)
                          : thumb(it)
                      }
                      alt=""
                      width={it.width}
                      height={it.height}
                      boxClassName="made-sized"
                      style={
                        alone ? { aspectRatio: String(ratio(it)) } : undefined
                      }
                    />
                    {it.kind === "video" && (
                      <span className="masonry-badge">
                        <PlayIcon size={10} />
                        {length(it.duration)}
                      </span>
                    )}
                  </button>
                )}
                {/* a picture's is in its button's name too */}
                {ids.length > 1 && (
                  <span
                    className="found-number"
                    aria-hidden={it.kind !== "audio"}
                  >
                    {i + 1}
                  </span>
                )}
              </div>
            ),
        )}
      </div>
      {at && (
        <MediaViewer
          items={viewable(here).map((it) => ({
            id: it.id,
            title: it.title,
            name: it.name,
            kind: it.kind,
            src: content(it),
            width: it.width,
            height: it.height,
          }))}
          at={at}
          onAt={setAt}
          onShown={(id) => seen(`/v1/gallery/${enc(id)}`)}
          onClose={() => setAt("")}
          tools={() => null}
        />
      )}
    </>
  );
}
