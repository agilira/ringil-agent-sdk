// GalleryRows.tsx: the gallery as a list, a page at a time
//
// As WordPress' media list (12/12, Antonio): a small picture, not a
// button, its title and tags, its kind, its size or length, how long
// ago, its ⋯. A row opens its media on the whole screen; a sound plays in
// its row (it has no whole screen). Choosing, a row is a box to tick.

import { useState, type ReactNode } from "react";
import { useI18n, type Key } from "./i18n";
import { Ago } from "./Turns";
import { FilmIcon, MusicIcon } from "./icons";
import { Glyph, usePlayback } from "./player";
import { length } from "./cover";
import type { GalleryItem } from "./types";

export function GalleryRows({
  items,
  thumb,
  content,
  dated,
  choosing,
  chosen,
  onChoose,
  onView,
  menu,
}: {
  items: GalleryItem[];
  // thumb, content: an item's small copy, its file
  thumb: (it: GalleryItem) => string;
  content: (it: GalleryItem) => string;
  // dated: the date a row says (the one the list is sorted by)
  dated: (it: GalleryItem) => string;
  choosing: boolean;
  chosen: (id: string) => boolean;
  onChoose: (id: string) => void;
  onView: (id: string) => void;
  menu: (it: GalleryItem) => ReactNode;
}) {
  const { t } = useI18n();
  return (
    <ul className={"gallery-rows" + (choosing ? " choosing" : "")}>
      {items.map((it) => (
        <li
          key={it.id}
          data-seen={`/v1/gallery/${encodeURIComponent(it.id)}`}
          className={
            "gallery-row" + (choosing && chosen(it.id) ? " chosen" : "")
          }
        >
          {choosing && (
            <input
              type="checkbox"
              className="row-check"
              aria-label={it.title}
              checked={chosen(it.id)}
              onChange={() => onChoose(it.id)}
            />
          )}
          <RowPicture it={it} thumb={thumb} />
          {it.kind === "audio" && !choosing ? (
            <RowSound it={it} src={content(it)} />
          ) : (
            <button
              type="button"
              className="gallery-row-main"
              title={it.title}
              tabIndex={choosing ? -1 : undefined}
              onClick={() => (choosing ? onChoose(it.id) : onView(it.id))}
            >
              <RowWords it={it} />
            </button>
          )}
          <span className="gallery-row-kind">
            {t(("galleryKind_" + kindOf(it)) as Key)}
          </span>
          <span className="gallery-row-size">{sizeOf(it)}</span>
          <span className="gallery-row-date">
            <Ago at={dated(it)} />
          </span>
          <span className="gallery-row-tools">{!choosing && menu(it)}</span>
        </li>
      ))}
    </ul>
  );
}

// kindOf is an item's kind as the list says it: an SVG is a picture.
const kindOf = (it: GalleryItem) => (it.kind === "svg" ? "image" : it.kind);

// sizeOf is what a row says of an item's size: a picture's pixels, a
// video's or a sound's length; nothing where it is not known.
export function sizeOf(it: GalleryItem): string {
  if (it.kind === "video" || it.kind === "audio") return length(it.duration);
  return it.width && it.height ? `${it.width} × ${it.height}` : "";
}

// RowWords are a row's title and, under it, its tags.
function RowWords({ it }: { it: GalleryItem }) {
  return (
    <span className="gallery-row-words">
      <span className="row-title">{it.title}</span>
      {it.tags?.length > 0 && (
        <span className="gallery-row-tags">{it.tags.join(", ")}</span>
      )}
    </span>
  );
}

// RowPicture is a row's small picture, never a button: a picture's copy;
// a video's and a sound's kind, a film and a note (12/12, Antonio: a
// frame or a disc did not say what the file is); with a colour given, on
// its pastel as a project's icon, else on a project's grey (12/12).
function RowPicture({
  it,
  thumb,
}: {
  it: GalleryItem;
  thumb: (it: GalleryItem) => string;
}) {
  if (it.kind === "video" || it.kind === "audio")
    return (
      <span
        className={
          "gallery-row-picture gallery-row-icon project-kind pc-" +
          (it.color || "default")
        }
        aria-hidden="true"
      >
        {it.kind === "video" ? <FilmIcon size={20} /> : <MusicIcon size={20} />}
      </span>
    );
  return (
    <span className="gallery-row-picture" aria-hidden="true">
      <img src={thumb(it)} alt="" loading="lazy" decoding="async" />
    </span>
  );
}

// RowSound is a sound's row: its play before its words, played where it
// is (12/12: a sound has no whole screen).
function RowSound({ it, src }: { it: GalleryItem; src: string }) {
  const { t } = useI18n();
  const [audio, setAudio] = useState<HTMLAudioElement | null>(null);
  const play = usePlayback(audio, it.duration);
  const label = t(play.on ? "pauseSound" : "playSound");
  return (
    <button
      type="button"
      className="gallery-row-main"
      aria-label={`${label}: ${it.title}`}
      title={label}
      onClick={play.toggle}
    >
      <span className="gallery-row-play" aria-hidden="true">
        <Glyph kind={play.on ? "pause" : "play"} />
      </span>
      <RowWords it={it} />
      <audio ref={setAudio} src={src} preload="none" />
    </button>
  );
}
