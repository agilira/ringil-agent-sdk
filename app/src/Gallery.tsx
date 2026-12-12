import { Media } from "./Media";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import { api, ApiError, enc, message, response } from "./api";
import { useI18n, type Key } from "./i18n";
import { ListTools, orders, useKept } from "./ListTools";
import { CardMenu } from "./ConversationMenu";
import { fileItems } from "./MediaMenu";
import { MediaViewer } from "./MediaViewer";
import { AudioCover } from "./AudioCover";
import { length } from "./cover";
import { keepPoster } from "./poster";
import { place } from "./masonry";
import { useConfirm } from "./ui";
import { useErrorNote } from "./notify";
import { FilmIcon, ImagePlusIcon, PenLineIcon, TrashIcon } from "./icons";
import { MediaEdit } from "./MediaEdit";
import type { GalleryItem, GalleryList } from "./types";
import type { PathSetter } from "./state";

// galleryTypes are the gallery's filter, in its menu's order.
const galleryTypes = ["image", "video", "audio"] as const;
type GalleryType = (typeof galleryTypes)[number];

// perPage is how many come with each step of the scroll.
const perPage = 60;

const content = (it: GalleryItem) => `/v1/gallery/${enc(it.id)}/content`;

// soundRatio is a sound's tile: square, as a record's cover (12/12).
const soundRatio = 1;

// ratio is a tile's shape: the media's own, as the server read it; a
// sound its cover's; a video not read 16:9, an image not read square
// (the app never waits for a media to lay the grid out).
export function ratio(it: GalleryItem) {
  if (it.kind === "audio") return soundRatio;
  if (it.width && it.height) return it.width / it.height;
  return it.kind === "video" ? 16 / 9 : 1;
}

// viewable are the media the whole screen shows, in their order: images
// and videos; a sound plays in its tile (12/12).
export const viewable = (items: GalleryItem[]) =>
  items.filter((i) => i.kind !== "audio");

// GalleryPage is the media a person kept (11/12): a masonry, each in its
// shape, the latest saved first, a step more as the scroll reaches the
// end; sorted, filtered by type and searched as the other lists. A click
// shows it on the whole screen, as the chat's; the address names the one
// shown: path [id].
export function GalleryPage({
  path,
  onPath,
  onSearch,
  onList,
  onReference,
}: {
  path: string[];
  onPath: PathSetter;
  // onReference starts a new chat from the media, its file attached
  onReference: (file: File) => void;
  onSearch: () => void;
  onList: (items: GalleryItem[]) => void;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const [list, setList] = useState<GalleryList>({ open: false, items: [] });
  const [total, setTotal] = useState(0);
  const [loaded, setLoaded] = useState(false);
  const [order, setOrder] = useKept(
    "ringil.gallerySort",
    orders.map((o) => o.value),
    "created",
  );
  const [type, setType] = useKept<"all" | GalleryType>(
    "ringil.galleryType",
    ["all", ...galleryTypes],
    "all",
  );
  const [confirmDialog, ask] = useConfirm();
  // asked: the last step asked; an older answer (another order or type)
  // never joins the list
  const asked = useRef(0);
  const loading = useRef(false);
  // read: how many of the server's list are read, shown or not (one
  // there already is read all the same): the next step's offset, so a
  // step of those alone never asks itself again (audit 11/12)
  const read = useRef(0);
  // steps: each step answered: the end's watch starts again after it,
  // the end still in sight asks the next; a step failed does not (the
  // scroll asks it again)
  const [steps, setSteps] = useState(0);
  function load(from: number) {
    const mine = from === 0 ? ++asked.current : asked.current;
    loading.current = true;
    const q =
      `/v1/gallery?sort=${order}&offset=${from}&limit=${perPage}` +
      (type !== "all" ? `&type=${type}` : "");
    response(q)
      .then(async (r) => {
        const got = (await r.json()) as GalleryList;
        if (asked.current !== mine) return;
        read.current = from + got.items.length;
        // an empty step is the end, whatever the count said (some
        // deleted meanwhile): never asked again
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        setTotal(got.items.length ? n : Math.min(n, from));
        // one saved meanwhile moves the rest a place: never twice
        setList((x) => {
          const before = from === 0 ? [] : x.items;
          const ids = new Set(before.map((i) => i.id));
          return {
            open: got.open,
            items: [...before, ...got.items.filter((i) => !ids.has(i.id))],
          };
        });
        setLoaded(true);
        setSteps((n) => n + 1);
      })
      .catch((e) => {
        if (asked.current === mine) setError(message(e));
      })
      .finally(() => {
        if (asked.current === mine) loading.current = false;
      });
  }
  // next: the step after those loaded, with the order and the type of
  // now (audit 11/12: the watch kept the first render's, and a type
  // changed asked its next step of the type before)
  const next = useRef(() => {});
  next.current = () => load(read.current);
  useEffect(() => load(0), [order, type]);
  // the end of the grid in sight: the next step, while there is one
  const end = useRef<HTMLDivElement>(null);
  const more = read.current < total;
  useEffect(() => {
    const el = end.current;
    if (!el || !more) return;
    const seen = new IntersectionObserver(
      (entries) => {
        if (entries[0]?.isIntersecting && !loading.current) next.current();
      },
      { rootMargin: "600px" },
    );
    seen.observe(el);
    return () => seen.disconnect();
  }, [more, steps]);
  // the one the address names: among those loaded, else read alone
  const id = path.length === 1 ? path[0] : "";
  const [alone, setAlone] = useState<GalleryItem | null>(null);
  useEffect(() => {
    if (path.length > 1) return onPath([], { replace: true });
    setAlone(null);
    if (!id || !loaded || list.items.some((i) => i.id === id)) return;
    let live = true;
    api<GalleryItem>(`/v1/gallery/${enc(id)}`)
      .then((it) => live && setAlone(it))
      .catch((e) => {
        if (!live) return;
        if (e instanceof ApiError && e.status === 404)
          onPath([], { replace: true });
        else setError(message(e));
      });
    return () => {
      live = false;
    };
  }, [id, loaded, list.items.length]);
  const viewed = viewable(alone ? [alone] : list.items);
  // an address naming a sound (an old link): the grid, where it plays
  const named = alone ?? list.items.find((i) => i.id === id);
  useEffect(() => {
    if (named?.kind === "audio") onPath([], { replace: true });
  }, [named]);
  // the titles the breadcrumb knows: those loaded, and one read alone
  useEffect(
    () => onList(alone ? [...list.items, alone] : list.items),
    [list, alone],
  );
  // editing: the item whose words are written (its ⋯, Edit)
  const [editing, setEditing] = useState<GalleryItem | null>(null);
  const replace = (kept: GalleryItem) =>
    setList((x) => ({
      ...x,
      items: x.items.map((i) => (i.id === kept.id ? kept : i)),
    }));
  async function remove(it: GalleryItem) {
    if (!(await ask(t("galleryDeleteConfirm"), t("delete")))) return;
    try {
      await api(`/v1/gallery/${enc(it.id)}`, "DELETE");
    } catch (e) {
      setError(message(e));
      return;
    }
    if (id === it.id) onPath([], { replace: true });
    setList((x) => ({ ...x, items: x.items.filter((i) => i.id !== it.id) }));
    setTotal((n) => n - 1);
    read.current = Math.max(0, read.current - 1); // the rest a place back
    // the focus to the page's heading, the tile gone, as the artifacts'
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(".page-header h1")?.focus(),
    );
  }
  const menu = (it: GalleryItem) => {
    const files = fileItems(
      `/v1/gallery/${enc(it.id)}`,
      content(it),
      t,
      setError,
    );
    return (
      <CardMenu
        label={t(((it.kind === "svg" ? "image" : it.kind) + "Menu") as Key)}
        className="media-menu"
        items={[
          {
            icon: <ImagePlusIcon size={16} />,
            label: t("useAsReference"),
            onClick: () =>
              void response(content(it))
                .then((r) => r.blob())
                .then((b) =>
                  onReference(
                    new File([b], it.name || it.title, {
                      type: b.type || it.media_type,
                    }),
                  ),
                )
                .catch((e) => setError(message(e))),
          },
          {
            icon: <PenLineIcon size={16} />,
            label: t("edit"),
            onClick: () => setEditing(it),
          },
          ...(list.open ? [files.open, files.folder] : [files.download]),
          {
            icon: <TrashIcon size={16} />,
            label: t("delete"),
            onClick: () => void remove(it),
            danger: true,
          },
        ]}
      />
    );
  };
  return (
    <>
      <div className="page-header">
        <h1 tabIndex={-1}>{t("gallery")}</h1>
        <ListTools
          searchLabel={t("searchGallery")}
          onSearch={onSearch}
          order={order}
          onOrder={setOrder}
          filters={{
            heading: t("showType"),
            items: (["all", ...galleryTypes] as const).map((v) => ({
              value: v,
              label: t(v === "all" ? "showAll" : (("gallery_" + v) as Key)),
            })),
            value: type,
            onChange: (v) => setType(v as "all" | GalleryType),
          }}
        />
      </div>
      {confirmDialog}
      {loaded && list.items.length === 0 && (
        <p className="muted">
          {t(type === "all" ? "noGallery" : "noGalleryOfType")}
        </p>
      )}
      <Masonry
        items={list.items}
        onView={(i) => onPath([i])}
        onKept={replace}
        menu={menu}
      />
      <div ref={end} aria-hidden="true" />
      {editing && (
        <MediaEdit
          label={t("edit")}
          words={{
            title: editing.title,
            tags: editing.tags ?? [],
            description: editing.description ?? "",
          }}
          onSave={(w) =>
            api<GalleryItem>(`/v1/gallery/${enc(editing.id)}`, "PATCH", w).then(
              (kept) => {
                replace(kept);
                if (alone?.id === kept.id) setAlone(kept);
              },
            )
          }
          onClose={() => setEditing(null)}
        />
      )}
      {id && viewed.some((i) => i.id === id) && (
        <MediaViewer
          items={viewed.map((it) => ({
            id: it.id,
            title: it.title,
            name: it.title,
            kind: it.kind,
            src: content(it),
            width: it.width,
            height: it.height,
            duration: it.duration,
            poster: it.poster ? thumb(it) : undefined,
          }))}
          at={id}
          onAt={(next) => onPath([next], { replace: true })}
          onClose={() => onPath([])}
          tools={(at) => {
            const it = viewed.find((i) => i.id === at);
            return it && menu(it);
          }}
        />
      )}
    </>
  );
}

// thumbVersion is the server's gallery.ThumbVersion: changed with it.
const thumbVersion = "1";
// thumb is an item's small copy: a picture's, a video's kept frame.
const thumb = (it: GalleryItem) => content(it) + "?thumb=" + thumbVersion;

// Masonry lays the items out, each in its shape, in the columns the width
// holds: placed by the app, so the page's order is the list's (the
// keyboard goes through them as they read, row by row).

function Masonry({
  items,
  onView,
  onKept,
  menu,
}: {
  items: GalleryItem[];
  onView: (id: string) => void;
  onKept: (it: GalleryItem) => void;
  menu: (it: GalleryItem) => React.ReactNode;
}) {
  const grid = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const el = grid.current;
    if (!el) return;
    const seen = new ResizeObserver(() => setWidth(el.clientWidth));
    seen.observe(el);
    setWidth(el.clientWidth);
    return () => seen.disconnect();
  }, []);
  const laid = width ? place(items.map(ratio), width) : null;
  return (
    <div ref={grid} className="masonry" style={{ height: laid?.height ?? 0 }}>
      {laid &&
        items.map((it, i) => (
          <div
            key={it.id}
            className="masonry-tile"
            style={laid.places[i] as CSSProperties}
          >
            {it.kind === "audio" ? (
              // a sound plays in its tile, never on the whole screen
              // (12/12: one place to hear it)
              <AudioCover
                id={it.id}
                title={it.title}
                src={content(it)}
                duration={it.duration}
              />
            ) : (
              <button
                type="button"
                className="masonry-view"
                aria-label={it.title}
                title={it.title}
                onClick={() => onView(it.id)}
              >
                <Tile it={it} onKept={onKept} />
              </button>
            )}
            <span className="made-image-tools">{menu(it)}</span>
          </div>
        ))}
    </div>
  );
}

// Tile is a media as the grid shows it: an image its small copy, a
// video its kept frame with its length (a sound is its cover,
// AudioCover). A video with no frame kept yet shows its head, once: its
// frame is drawn and kept then (poster.ts), never loaded again in the
// grid (12/12).
function Tile({
  it,
  onKept,
}: {
  it: GalleryItem;
  onKept: (it: GalleryItem) => void;
}) {
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  useEffect(() => {
    if (!video || it.poster) return;
    let live = true;
    void keepPoster(it, video).then((kept) => live && kept && onKept(kept));
    return () => {
      live = false;
    };
  }, [video, it.poster]);
  if (it.kind === "video")
    return (
      <>
        {it.poster ? (
          <Media
            kind="image"
            src={thumb(it)}
            width={it.width}
            height={it.height}
          />
        ) : (
          <Media
            kind="video"
            src={content(it) + "#t=0.1"}
            width={it.width}
            height={it.height}
            muted
            onVideo={setVideo}
          />
        )}
        {/* a sign, not a play: the tile opens it, the play is there
            (12/12, Antonio: the player's glass, a film in it) */}
        <span className="masonry-film" aria-hidden="true">
          <FilmIcon size={20} />
        </span>
        <span className="masonry-badge">{length(it.duration)}</span>
      </>
    );
  return (
    // its small copy (twice the tile): the whole file only on the whole
    // screen (11/12: megabytes decoded for each tile). Asked by the way
    // it is made (the server's gallery.ThumbVersion): the browser keeps
    // it for good
    <Media kind="image" src={thumb(it)} width={it.width} height={it.height} />
  );
}
