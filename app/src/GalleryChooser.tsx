// GalleryChooser.tsx: the gallery's media added to a message (16/12, the
// +'s "From the gallery"), as WordPress' media library: a header with
// its search and order, the kinds on the side, the
// grid in the middle (the gallery's own tiles: small copies, fading in,
// loaded as they near), the one looked at in detail on the right, and
// at the foot what is chosen. Several at once, kept across the kinds;
// each comes to the message as a file of its own.

import { useEffect, useRef, useState } from "react";
import type { KeyboardEvent, ReactNode } from "react";
import { createPortal } from "react-dom";
import { api, enc, message, response } from "./api";
import { size } from "./Attach";
import { AudioCover } from "./AudioCover";
import { CardMenu, TitleField } from "./ConversationMenu";
import { coverClass } from "./cover";
import { Tile, content, emptyOf, thumb } from "./Gallery";
import { sizeOf } from "./GalleryRows";
import { useI18n, type Key } from "./i18n";
import {
  BookmarkIcon,
  ImageIcon,
  LayersIcon,
  MusicIcon,
  SearchIcon,
  SortIcon,
  VideoIcon,
  XIcon,
} from "./icons";
import { openedOrders, type Order } from "./ListTools";
import { Media } from "./Media";
import { Disc } from "./player";
import type { GalleryItem, GalleryList } from "./types";
import {
  defaultShape,
  shapedName,
  shapedURL,
  sizesFor,
  webpOffered,
  type Shape,
} from "./gallerySizes";
import { SelectField } from "./AgentPicker";
import { Thinking } from "./Turns";

// perPage: the tiles one step brings, the next asked as the end nears.
const perPage = 60;
// kinds are the side's first group, in its order.
const kinds = ["all", "saved", "image", "video", "audio"] as const;
type Kind = (typeof kinds)[number];
const kindIcon: Record<Kind, ReactNode> = {
  all: <LayersIcon size={16} />,
  saved: <BookmarkIcon size={16} />,
  image: <ImageIcon size={16} />,
  video: <VideoIcon size={16} />,
  audio: <MusicIcon size={16} />,
};
const kindLabel = (k: Kind): Key =>
  k === "all"
    ? "showAll"
    : k === "saved"
      ? "savedOnly"
      : (("gallery_" + k) as Key);

// listURL is the server's list for what the chooser shows.
export function listURL(p: {
  order: Order;
  kind: Kind;
  q: string;
  offset: number;
  limit: number;
}) {
  return (
    `/v1/gallery?sort=${p.order}&offset=${p.offset}&limit=${p.limit}` +
    (p.kind === "saved"
      ? "&saved=1"
      : p.kind !== "all"
        ? `&type=${p.kind}`
        : "") +
    (p.q.trim() ? `&q=${enc(p.q.trim())}` : "")
  );
}

// toggled is chosen with it added, or taken away when it was there; it
// alone when not many: one at a time, the size beside it is its own
// (15/12, Antonio).
export function toggled(chosen: GalleryItem[], it: GalleryItem, many: boolean) {
  if (chosen.some((x) => x.id === it.id))
    return chosen.filter((x) => x.id !== it.id);
  return many ? [...chosen, it] : [it];
}

// picked is what a click on it makes of the chosen and the one looked
// at: chosen, or taken away; the side tells of the last one chosen,
// never of one not added (its size would be set for nothing). Among
// many, one chosen but not looked at is looked at first, the next click
// takes it away: several are made ready one after the other, renamed,
// sized (15/12, Antonio).
export function picked(
  chosen: GalleryItem[],
  looked: GalleryItem | null,
  it: GalleryItem,
  many: boolean,
): { chosen: GalleryItem[]; looked: GalleryItem | null } {
  const isChosen = chosen.some((x) => x.id === it.id);
  if (many && isChosen && looked?.id !== it.id) return { chosen, looked: it };
  const now = toggled(chosen, it, many);
  const kept = now.some((x) => x.id === it.id);
  return { chosen: now, looked: kept ? it : (now.at(-1) ?? null) };
}

export function GalleryChooser({
  room,
  onChosen,
  onClose,
}: {
  // room: the attachments the message still takes (20 at most): more
  // chosen are said, never fetched and lost (audit 16/12)
  room: number;
  onChosen: (files: File[]) => void;
  onClose: () => void;
}) {
  const { t, language } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const [q, setQ] = useState("");
  // words: q once the typing pauses, what the server is asked
  const [words, setWords] = useState("");
  const [kind, setKind] = useState<Kind>("all");
  const [order, setOrder] = useState<Order>("opened");
  const [items, setItems] = useState<GalleryItem[] | null>(null);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState<Partial<Record<Kind, number>>>({});
  const [chosen, setChosen] = useState<GalleryItem[]>([]);
  // many: several chosen at once, asked for (15/12, Antonio): one at a
  // time first, so the size beside it is never another's
  const [many, setMany] = useState(false);
  // shapes: each picture's size and format chosen, its default where none
  // (15/12, Antonio: a 4K in a site weighs a ton)
  const [shapes, setShapes] = useState<Record<string, Shape>>({});
  const shapeOf = (it: GalleryItem) => shapes[it.id] ?? defaultShape(it);
  // looked: the one the right side tells of (the last one clicked)
  const [looked, setLooked] = useState<GalleryItem | null>(null);
  const [hovered, setHovered] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const asked = useRef(0);
  const loading = useRef(false);

  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    d?.showModal();
    field.current?.focus();
    return () => {
      d?.close();
      back?.focus();
    };
  }, []);
  useEffect(() => {
    const wait = setTimeout(() => setWords(q), 250);
    return () => clearTimeout(wait);
  }, [q]);

  function load(offset: number) {
    const mine = offset === 0 ? ++asked.current : asked.current;
    loading.current = true;
    response(listURL({ order, kind, q: words, offset, limit: perPage }))
      .then(async (r) => {
        const got = (await r.json()) as GalleryList;
        if (asked.current !== mine) return;
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        setTotal(got.items.length ? n : offset);
        setItems((was) => {
          const before = offset === 0 || !was ? [] : was;
          const ids = new Set(before.map((i) => i.id));
          return [...before, ...got.items.filter((i) => !ids.has(i.id))];
        });
      })
      .catch((e) => {
        if (asked.current === mine) setError(message(e));
      })
      .finally(() => {
        if (asked.current === mine) loading.current = false;
      });
  }
  const next = useRef(() => {});
  next.current = () => {
    if (items) load(items.length);
  };
  useEffect(() => {
    setItems(null);
    grid.current?.scrollTo({ top: 0 });
    load(0);
  }, [order, kind, words]);
  // the side's numbers: each kind's, with the words
  useEffect(() => {
    const stop = new AbortController();
    for (const k of kinds)
      response(listURL({ order, kind: k, q: words, offset: 0, limit: 1 }), {
        signal: stop.signal,
      })
        .then((r) =>
          setCounts((c) => ({
            ...c,
            [k]: Number(r.headers.get("X-Total-Count") ?? 0),
          })),
        )
        .catch(() => {});
    return () => stop.abort();
  }, [words]);
  // the end of the grid near: the next step, while there is one
  const more = !!items && items.length < total;
  useEffect(() => {
    const el = end.current;
    if (!el || !more) return;
    const seen = new IntersectionObserver(
      (e) => {
        if (e[0]?.isIntersecting && !loading.current) next.current();
      },
      { root: grid.current, rootMargin: "600px" },
    );
    seen.observe(el);
    return () => seen.disconnect();
  }, [more, items?.length]);

  function pick(it: GalleryItem) {
    const now = picked(chosen, looked, it, many);
    setChosen(now.chosen);
    setLooked(now.looked);
  }
  // renamed: the item as the server keeps it now, wherever it shows
  function renamed(kept: GalleryItem) {
    const as = (x: GalleryItem) => (x.id === kept.id ? kept : x);
    setItems((l) => l && l.map(as));
    setChosen((c) => c.map(as));
    setLooked((l) => l && as(l));
  }
  // one at a time again: the one looked at stays, if chosen
  function manyOff() {
    setMany(false);
    setChosen((c) => c.filter((x) => x.id === looked?.id).slice(0, 1));
  }
  const over = chosen.length > room;
  async function add() {
    if (over) return;
    setBusy(true);
    setError("");
    try {
      const files: File[] = [];
      for (const it of chosen) {
        const shape = shapeOf(it);
        const blob = await (await response(shapedURL(it, shape))).blob();
        const type = blob.type || it.media_type;
        const name = shape ? shapedName(it, shape) : it.name;
        files.push(new File([blob], name, { type }));
      }
      onChosen(files);
    } catch (e) {
      setError(message(e));
      setBusy(false);
    }
  }
  // the arrows go through the grid as it reads, row by row
  function arrows(e: KeyboardEvent<HTMLDivElement>) {
    const box = grid.current?.querySelector<HTMLElement>(".gc-grid");
    if (!box) return;
    const tiles = [...box.querySelectorAll<HTMLButtonElement>(".gc-pick")];
    const at = tiles.indexOf(document.activeElement as HTMLButtonElement);
    const cols = getComputedStyle(box).gridTemplateColumns.split(" ").length;
    const step: Record<string, number> = {
      ArrowRight: 1,
      ArrowLeft: -1,
      ArrowDown: cols,
      ArrowUp: -cols,
    };
    if (at < 0 || !(e.key in step)) return;
    e.preventDefault();
    tiles[Math.max(0, Math.min(tiles.length - 1, at + step[e.key]))]?.focus();
  }
  const isChosen = (id: string) => chosen.some((x) => x.id === id);
  const orderItems = openedOrders.map((o) => ({
    label: t(o.label),
    checked: o.value === order,
    onClick: () => setOrder(o.value),
  }));

  return createPortal(
    <dialog
      ref={dialog}
      className="gallery-chooser"
      aria-label={t("addFromGallery")}
      onCancel={(e) => {
        e.preventDefault();
        if (busy) return;
        // Esc clears the words first, wherever the focus is, then closes
        if (q) {
          setQ("");
          field.current?.focus();
        } else onClose();
      }}
      onClick={(e) => {
        if (e.target === dialog.current && !busy) onClose();
      }}
    >
      <div className="gc-box">
        <header className="gc-head">
          <h2>{t("addFromGallery")}</h2>
          <label className="gc-many">
            {t("selectMany")}
            <input
              type="checkbox"
              checked={many}
              disabled={busy}
              onChange={(e) => (e.target.checked ? setMany(true) : manyOff())}
            />
          </label>
          <div className="gc-search">
            <SearchIcon size={16} />
            <input
              ref={field}
              value={q}
              placeholder={t("searchGallery")}
              aria-label={t("searchGallery")}
              onChange={(e) => setQ(e.target.value)}
            />
            {q && (
              <button
                type="button"
                className="quiet gc-clear"
                aria-label={t("clearSearch")}
                onClick={() => {
                  setQ("");
                  field.current?.focus();
                }}
              >
                <XIcon size={14} />
              </button>
            )}
          </div>
          <CardMenu
            label={t("sortBy")}
            icon={<SortIcon size={18} />}
            items={orderItems}
          />
          <button
            type="button"
            className="quiet search-close"
            aria-label={t("close")}
            disabled={busy}
            onClick={onClose}
          >
            <XIcon size={18} />
          </button>
        </header>
        <div className="gc-body">
          <nav className="gc-side" aria-label={t("showType")}>
            <ul>
              {kinds.map((k) => (
                <li key={k}>
                  <button
                    type="button"
                    className="gc-side-item"
                    aria-pressed={kind === k}
                    onClick={() => setKind(k)}
                  >
                    {kindIcon[k]}
                    <span className="gc-side-name">{t(kindLabel(k))}</span>
                    <span className="gc-count">{counts[k] ?? ""}</span>
                  </button>
                </li>
              ))}
            </ul>
          </nav>
          <div className="gc-main" ref={grid} onKeyDown={arrows}>
            {items && !items.length ? (
              <div className="gc-none">
                {kindIcon[kind]}
                <p>{t(words.trim() ? "searchNothing" : emptyOf(kind))}</p>
              </div>
            ) : (
              <div className="gc-grid">
                {items
                  ? items.map((it) => (
                      <button
                        key={it.id}
                        type="button"
                        className={
                          "masonry-view gc-pick" +
                          (looked?.id === it.id ? " gc-looked" : "")
                        }
                        aria-pressed={isChosen(it.id)}
                        aria-label={it.title}
                        disabled={busy}
                        onClick={() => pick(it)}
                        onMouseEnter={() => setHovered(it.id)}
                        onMouseLeave={() => setHovered("")}
                      >
                        {it.kind === "audio" ? (
                          <span
                            className={`audio-cover dark-tones ${coverClass(it.id, it.color)}`}
                          >
                            <Disc
                              id={it.id}
                              glyph="play"
                              moving={hovered === it.id}
                              className="audio-cover-disc"
                            />
                            <span className="audio-cover-title">
                              {it.title}
                            </span>
                          </span>
                        ) : (
                          <Tile
                            it={it}
                            hovered={hovered === it.id}
                            onKept={(kept) =>
                              setItems(
                                (l) =>
                                  l &&
                                  l.map((x) => (x.id === kept.id ? kept : x)),
                              )
                            }
                          />
                        )}
                      </button>
                    ))
                  : Array.from({ length: 18 }, (_, i) => (
                      <span key={i} className="gc-ghost media-loading" />
                    ))}
              </div>
            )}
            <div ref={end} aria-hidden="true" />
          </div>
          <aside className="gc-details">
            {looked ? (
              <Details
                // its own, each: a rename begun on one never shows on the next
                key={looked.id}
                it={looked}
                language={language}
                shape={shapeOf(looked)}
                onShape={(s) => setShapes((x) => ({ ...x, [looked.id]: s }))}
                onRenamed={renamed}
                onError={setError}
              />
            ) : (
              <div className="gc-details-none">
                <ImageIcon size={28} />
                <p>{t("galleryLookHint")}</p>
              </div>
            )}
          </aside>
        </div>
        <footer className="gc-foot">
          <div className="gc-chosen">
            {chosen.length > 0 && (
              <>
                <ul className="gc-strip">
                  {chosen.slice(0, 8).map((it) => (
                    <li key={it.id}>
                      <button
                        type="button"
                        className="gc-strip-item"
                        aria-label={it.title}
                        onClick={() => setLooked(it)}
                      >
                        {it.kind === "audio" ||
                        (it.kind === "video" && !it.poster) ? (
                          <span
                            className={`gc-strip-mark dark-tones ${coverClass(it.id, it.color)}`}
                          >
                            {it.kind === "audio" ? (
                              <MusicIcon size={14} />
                            ) : (
                              <VideoIcon size={14} />
                            )}
                          </span>
                        ) : (
                          <Media kind="image" src={thumb(it)} />
                        )}
                      </button>
                    </li>
                  ))}
                  {chosen.length > 8 && (
                    <li className="gc-strip-more">+{chosen.length - 8}</li>
                  )}
                </ul>
                <span className="gc-chosen-n">
                  {t("nSelected").replace("{n}", String(chosen.length))}
                </span>
                <button
                  type="button"
                  className="quiet gc-unselect"
                  disabled={busy}
                  onClick={() => {
                    setChosen([]);
                    setLooked(null);
                    // the button goes with them: the focus to the search,
                    // never lost to the page (audit 16/12)
                    field.current?.focus();
                  }}
                >
                  {t("clearChosen")}
                </button>
              </>
            )}
            {(error || over) && (
              <span className="error gc-error" role="alert">
                {error || t("attachmentLimit")}
              </span>
            )}
          </div>
          <div className="actions dialog-actions">
            <button
              type="button"
              className="primary"
              disabled={busy || !chosen.length || over}
              onClick={() => void add()}
            >
              {busy
                ? t("adding")
                : chosen.length > 1
                  ? t("addN").replace("{n}", String(chosen.length))
                  : t("add")}
            </button>
          </div>
        </footer>
      </div>
    </dialog>,
    document.body,
  );
}

// Details is the right side: the one looked at, large, and what it is;
// a picture's size and format, under what it is (15/12, Antonio).
function Details({
  it,
  language,
  shape,
  onShape,
  onRenamed,
  onError,
}: {
  it: GalleryItem;
  language: string;
  shape?: Shape;
  onShape: (s: Shape) => void;
  onRenamed: (kept: GalleryItem) => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  // renaming: its title a field where it shows (15/12, Antonio)
  const [renaming, setRenaming] = useState(false);
  // done by Enter or Esc, the focus back on the title (never taken from
  // where a click put it)
  const title = useRef<HTMLButtonElement>(null);
  const back = useRef(false);
  useEffect(() => {
    if (renaming || !back.current) return;
    back.current = false;
    const at = document.activeElement;
    if (!at || at === document.body) title.current?.focus();
  }, [renaming]);
  const kind = it.kind === "svg" ? "image" : it.kind;
  const rows: [Key, string][] = [
    ["galleryKind", t(("galleryOne_" + kind) as Key) || kind],
    [kind === "image" ? "galleryPixels" : "galleryLength", sizeOf(it)],
    ["galleryWeight", it.size ? size(it.size) : ""],
    [
      "galleryAdded",
      new Date(it.created).toLocaleDateString(language, {
        day: "numeric",
        month: "long",
        year: "numeric",
      }),
    ],
  ];
  return (
    <div className="gc-details-body" key={it.id}>
      <div className="gc-preview">
        {kind === "audio" ? (
          <AudioCover
            id={it.id}
            title={it.title}
            src={content(it)}
            duration={it.duration}
            color={it.color}
          />
        ) : kind === "video" ? (
          <Media
            kind="video"
            src={content(it)}
            poster={it.poster ? thumb(it) : undefined}
            width={it.width}
            height={it.height}
            controls
          />
        ) : (
          <Media
            kind="image"
            src={thumb(it)}
            width={it.width}
            height={it.height}
          />
        )}
      </div>
      <h3 className="gc-details-title">
        {renaming ? (
          <TitleField
            value={it.title}
            className="gc-title-edit"
            max={galleryTitleMax}
            wraps
            onSave={(title) =>
              api<GalleryItem>(`/v1/gallery/${enc(it.id)}`, "PATCH", {
                title,
              }).then(onRenamed)
            }
            onDone={() => {
              back.current = true;
              setRenaming(false);
            }}
            onError={onError}
          />
        ) : (
          <button
            ref={title}
            type="button"
            className="gc-title"
            aria-label={`${t("rename")}: ${it.title}`}
            data-tip={t("rename")}
            onClick={() => setRenaming(true)}
          >
            {it.title}
          </button>
        )}
      </h3>
      <p className="gc-details-name">{it.name}</p>
      <dl className="gc-facts">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k}>
              <dt>{t(k)}</dt>
              <dd>{v}</dd>
            </div>
          ))}
      </dl>
      {shape && (
        <div className="gc-shape select-label">
          {t("imageSize")}
          <div className="gc-shape-row">
            <SelectField
              name={t("imageSize")}
              value={shape.size}
              options={sizesFor(it).map((s) => ({
                value: s.size,
                title: `${t(("size_" + s.size) as Key)} · ${s.width} × ${s.height}`,
              }))}
              onChange={(v) => onShape({ ...shape, size: v as Shape["size"] })}
            />
            {webpOffered(it) && (
              <label>
                <input
                  type="checkbox"
                  checked={shape.webp}
                  onChange={(e) =>
                    onShape({ ...shape, webp: e.target.checked })
                  }
                />
                WebP
              </label>
            )}
          </div>
          <Weight it={it} shape={shape} />
        </div>
      )}
      {it.tags.length > 0 && (
        <ul className="gc-tags">
          {it.tags.map((tag) => (
            <li key={tag}>{tag}</li>
          ))}
        </ul>
      )}
      {it.description && <p className="gc-description">{it.description}</p>}
    </div>
  );
}

// galleryTitleMax is a gallery's title at most, in bytes (gallery.go
// maxTitle)
const galleryTitleMax = 200;

// weights are the sized copies' weights by address, as the server said
// (the copy made once, kept: asked again, the same)
const weights = new Map<string, number>();

// Weight is what the picture weighs at the shape chosen, beside what it
// weighs now (12.4 MB → 184 KB): the copy is made as it is asked (15/12,
// Antonio), converting said with the seconds going, as a chat thinking;
// added, it is ready. Nothing at its own size and format.
function Weight({ it, shape }: { it: GalleryItem; shape: Shape }) {
  const { t } = useI18n();
  const url = shapedURL(it, shape);
  // got: the weight for url; -1 where it could not be made (said, never
  // "converting" for ever: audit 15/12)
  const [got, setGot] = useState<{ url: string; n: number } | null>(null);
  const [secs, setSecs] = useState(0);
  const own = url.indexOf("?") < 0;
  useEffect(() => {
    if (own) return;
    const known = weights.get(url);
    if (known !== undefined) {
      setGot({ url, n: known });
      return;
    }
    setGot(null);
    setSecs(0);
    const stop = new AbortController();
    const tick = setInterval(() => setSecs((s) => s + 1), 1000);
    response(url, { method: "HEAD", signal: stop.signal })
      .then((r) => {
        const n = Number(r.headers.get("Content-Length") ?? -1);
        if (n >= 0) weights.set(url, n);
        setGot({ url, n });
      })
      .catch(() => {
        if (!stop.signal.aborted) setGot({ url, n: -1 });
      })
      .finally(() => clearInterval(tick));
    return () => {
      stop.abort();
      clearInterval(tick);
    };
  }, [url, own]);
  if (own) return null;
  return (
    <div className="gc-weight">
      {got?.url === url && got.n < 0 ? (
        <span className="gc-weight-failed">{t("convertFailed")}</span>
      ) : got?.url === url ? (
        <span>
          {size(it.size)} → {size(got.n)}
        </span>
      ) : (
        <Thinking
          label={t("converting")}
          wait={secs ? { who: t("converting"), secs } : undefined}
        />
      )}
    </div>
  );
}
