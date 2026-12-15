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
import {
  ListTools,
  SelectionBar,
  openedOrders,
  useKept,
  type SelectAction,
} from "./ListTools";
import { GalleryRows } from "./GalleryRows";
import { Pages, pageCount, perPage as rowsPerPage } from "./ui";
import { CardMenu, toggled } from "./ConversationMenu";
import { fileItems } from "./MediaMenu";
import { MediaViewer } from "./MediaViewer";
import { AudioCover } from "./AudioCover";
import { length } from "./cover";
import { keepPoster } from "./poster";
import { place } from "./masonry";
import { useConfirm } from "./ui";
import { useErrorNote } from "./notify";
import {
  BookmarkCheckIcon,
  BookmarkIcon,
  ImagePlusIcon,
  PlayIcon,
  PlusIcon,
  UploadIcon,
  LayoutListIcon,
  LayoutMasonryIcon,
  FolderMinusIcon,
  FolderPlusIcon,
  PenLineIcon,
  TrashIcon,
} from "./icons";
import { MediaEdit } from "./MediaEdit";
import type { GalleryItem, GalleryList, Project } from "./types";
import { dateOf, seen, seenSaid } from "./opened";
import type { PathSetter } from "./state";

// galleryTypes are the gallery's filter, in its menu's order: the saved
// first (15/12, Antonio: every media made is here, the saved are those
// chosen), then each type.
const galleryTypes = ["saved", "image", "video", "audio"] as const;
type GalleryType = (typeof galleryTypes)[number];

// emptyOf says a gallery shown as type has nothing yet, in its own words
// (15/12, Antonio: "Nothing of this type" read as a machine's).
export const emptyOf = (type: "all" | GalleryType): Key =>
  type === "all"
    ? "noGallery"
    : type === "saved"
      ? "noSaved"
      : `noGallery_${type}`;

// shownOf is a list's filter, in the server's words.
const shownOf = (type: "all" | GalleryType) =>
  type === "saved" ? "&saved=1" : type !== "all" ? `&type=${type}` : "";

// noItems is a list not read yet: one, never a new one each render.
const noItems: GalleryItem[] = [];

// perPage is how many come with each step of the scroll.
const perPage = 60;

export const content = (it: GalleryItem) => `/v1/gallery/${enc(it.id)}/content`;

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

// GalleryPage is the media a person made and sent (11/12; 15/12, every
// media made): a masonry, each in its shape, the saved first, then the
// latest kept, a step more as the scroll reaches the
// end; sorted, filtered by type and searched as the other lists. A click
// shows it on the whole screen, as the chat's; the address names the one
// shown: path [id].
export function GalleryPage({
  path,
  onPath,
  onSearch,
  onList,
  onReference,
  project = "",
  projects,
}: {
  path: string[];
  onPath: PathSetter;
  // project: the gallery of one project, in its page (12/12): its media
  // only, under a heading of its own; projects: those a media can go to
  project?: string;
  projects: Project[];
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
  // the last opened first, unless chosen otherwise (12/12)
  const [order, setOrder] = useKept(
    "ringil.galleryOrder",
    openedOrders.map((o) => o.value),
    "opened",
  );
  const [type, setType] = useKept<"all" | GalleryType>(
    "ringil.galleryType",
    ["all", ...galleryTypes],
    "all",
  );
  const [confirmDialog, ask] = useConfirm();
  const inProject = project ? `&project=${enc(project)}` : "";
  // view: the grid (a masonry, read as it scrolls) or a list (a page at a
  // time, as WordPress' media), kept; choosing is always in the list
  // (12/12, Antonio: boxes on a masonry are awkward)
  const [view, setView] = useKept<"grid" | "list">(
    "ringil.galleryView",
    ["grid", "list"],
    "grid",
  );
  const [choosing, setChoosing] = useState(false);
  const listed = view === "list" || choosing;
  // the list's page: its items, how many in all; again when changed
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState<GalleryItem[] | null>(null);
  const [rowsTotal, setRowsTotal] = useState(0);
  const [rowsAgain, setRowsAgain] = useState(0);
  // chosen: the ids chosen; all: every one of the list (beyond its page)
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [all, setAll] = useState(false);
  const [busy, setBusy] = useState(false);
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
      shownOf(type) +
      inProject;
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
  useEffect(() => load(0), [order, type, project]);
  // another order or type: the list's first page, nothing chosen
  useEffect(() => {
    setPage(1);
    setChosen(new Set());
    setAll(false);
  }, [order, type, project]);
  useEffect(() => {
    if (!listed) return;
    const stop = new AbortController();
    const q =
      `/v1/gallery?sort=${order}&offset=${(page - 1) * rowsPerPage}` +
      `&limit=${rowsPerPage}` +
      shownOf(type) +
      inProject;
    response(q, { signal: stop.signal })
      .then(async (r) => {
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        const got = (await r.json()) as GalleryList;
        // a page emptied (its last deleted): the last one there is
        // (the same page still: shown empty, never stale rows)
        if (!got.items.length && page > 1 && pageCount(n) !== page)
          return setPage(pageCount(n));
        setRowsTotal(n);
        setRows(got.items);
        // what is chosen is only what shows, unless all is
        const here = new Set(got.items.map((i) => i.id));
        setChosen((was) => new Set([...was].filter((i) => here.has(i))));
      })
      .catch((e) => {
        if (!stop.signal.aborted) setError(message(e));
      });
    return () => stop.abort();
  }, [listed, page, order, type, project, rowsAgain]);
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
  }, [more, steps, listed]);
  // heading: the page's own (a project's gallery its Media), where the
  // keyboard goes on from once a tile or the selection's bar is gone; its
  // own, never looked up (audit 14/12: a project's page found its
  // Artifacts' first)
  const headingRef = useRef<HTMLHeadingElement>(null);
  const heading = () => headingRef.current;
  // shown: what the page shows, the list's page or the grid's
  const shown = listed ? (rows ?? noItems) : list.items;
  // the one the address names: among those loaded, else read alone
  const id = path.length === 1 ? path[0] : "";
  // the whole screen closed: in "last opened" the ones just looked at
  // come first, read again (12/12, Antonio: the order stayed old)
  const wasShown = useRef("");
  useEffect(() => {
    // the list's rows, else the grid: one read, after the "looked at"
    if (wasShown.current && !id && order === "opened")
      void seenSaid().then(() =>
        listed ? setRowsAgain((n) => n + 1) : load(0),
      );
    wasShown.current = id;
  }, [id]);
  const [alone, setAlone] = useState<GalleryItem | null>(null);
  useEffect(() => {
    if (path.length > 1) return onPath([], { replace: true });
    setAlone(null);
    if (!id || !loaded || shown.some((i) => i.id === id)) return;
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
  }, [id, loaded, shown.length]);
  const viewed = viewable(alone ? [alone] : shown);
  // an address naming a sound (an old link): the grid, where it plays
  const named = alone ?? shown.find((i) => i.id === id);
  useEffect(() => {
    if (named?.kind === "audio") onPath([], { replace: true });
  }, [named]);
  // the titles the breadcrumb knows: those loaded, and one read alone
  useEffect(() => onList(alone ? [...shown, alone] : shown), [shown, alone]);
  // editing: the item whose words are written (its ⋯, Edit)
  const [editing, setEditing] = useState<GalleryItem | null>(null);
  const replace = (kept: GalleryItem) => {
    setList((x) => ({
      ...x,
      items: x.items.map((i) => (i.id === kept.id ? kept : i)),
    }));
    setRows((x) => x && x.map((i) => (i.id === kept.id ? kept : i)));
  };
  // link saves an item's projects; out of this project's gallery, it
  // leaves it (12/12: still in the gallery and its other projects)
  // linkedNow: each media's projects as last saved, read by the next
  // click (audit 14/12: a click right after a save's answer, before the
  // page drew it, toggled the old list and lost the link just made)
  // Once drawn, the page's own are the truth again (a change from
  // elsewhere, the selection's bar, never toggled from an old save).
  const linkedNow = useRef(new Map<string, string[]>());
  useEffect(() => linkedNow.current.clear(), [list.items, rows, alone]);
  async function link(it: GalleryItem, to: string[]) {
    const kept = await api<GalleryItem>(`/v1/gallery/${enc(it.id)}`, "PATCH", {
      projects: to,
    });
    linkedNow.current.set(it.id, kept.projects ?? []);
    if (project && !to.includes(project)) {
      if (id === it.id) onPath([], { replace: true });
      setList((x) => ({ ...x, items: x.items.filter((i) => i.id !== it.id) }));
      setTotal((n) => n - 1);
      read.current = Math.max(0, read.current - 1);
      setRowsAgain((n) => n + 1);
      // the focus to the heading, the tile gone with its menu, as a
      // delete's (audit 14/12: left on the page, the keys lost their place)
      requestAnimationFrame(() => heading()?.focus());
      return;
    }
    replace(kept);
    if (alone?.id === kept.id) setAlone(kept);
  }
  // bookmark saves it or unsaves it: its place changes (the saved come
  // first), so the list is read again from its start
  async function bookmark(it: GalleryItem) {
    try {
      const kept = await api<GalleryItem>(
        `/v1/gallery/${enc(it.id)}`,
        "PATCH",
        { saved: !it.saved },
      );
      replace(kept);
      if (alone?.id === kept.id) setAlone(kept);
      load(0);
      setRowsAgain((n) => n + 1);
      // out of the bookmarked list, its tile goes with its menu: the
      // focus to the heading, as a delete's (audit 15/12)
      if (type === "saved" && !kept.saved)
        requestAnimationFrame(() => heading()?.focus());
    } catch (e) {
      setError(message(e));
    }
  }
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
    setRowsAgain((n) => n + 1);
    // the focus to the page's heading, the tile gone, as the artifacts'
    requestAnimationFrame(() => heading()?.focus());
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
        tip={false} // a media's ⋯ says itself (15/12, Antonio)
        items={[
          // its words first, what is done most with one (12/12)
          {
            icon: <PenLineIcon size={16} />,
            label: t("edit"),
            onClick: () => setEditing(it),
          },
          // saved: brought up, among the saved (15/12, Antonio)
          {
            icon: it.saved ? (
              <BookmarkCheckIcon size={16} />
            ) : (
              <BookmarkIcon size={16} />
            ),
            label: t(it.saved ? "unbookmark" : "bookmark"),
            onClick: () => void bookmark(it),
          },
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
          // the projects it is in, ticked beside the menu: a click links
          // or unlinks one at once (14/12, Antonio: the chats' menu, no
          // window of its own)
          {
            icon: <FolderPlusIcon size={16} />,
            label: t("addToProject"),
            onClick: () => {},
            projects: {
              list: projects,
              linked: it.projects ?? [],
              onPick: (p) =>
                link(
                  it,
                  toggled(linkedNow.current.get(it.id) ?? it.projects ?? [], p),
                ).catch((e) => setError(message(e))),
            },
          },
          ...(project
            ? [
                {
                  icon: <FolderMinusIcon size={16} />,
                  label: t("removeFromProject"),
                  onClick: () =>
                    void link(
                      it,
                      (it.projects ?? []).filter((p) => p !== project),
                    ).catch((e) => setError(message(e))),
                },
              ]
            : []),
          ...(list.open ? [files.open, files.folder] : [files.download]),
          // a project's page never deletes: out of it, above (12/12,
          // Antonio: the gallery is the person's vault)
          ...(project
            ? []
            : [
                {
                  icon: <TrashIcon size={16} />,
                  label: t("delete"),
                  onClick: () => void remove(it),
                  danger: true,
                },
              ]),
        ]}
      />
    );
  };
  function endChoosing() {
    setChoosing(false);
    setChosen(new Set());
    setAll(false);
    requestAnimationFrame(() => heading()?.focus());
  }
  function choose(i: string) {
    setAll(false);
    setChosen((was) => {
      const next = new Set(was);
      if (!next.delete(i)) next.add(i);
      return next;
    });
  }
  const count = all ? rowsTotal : chosen.size;
  // actOnChosen deletes the chosen at once (the server's batch), asked
  // first, for good; what could not be is said
  // a project's page takes them out of it, never deletes them (12/12)
  async function actOnChosen() {
    if (busy) return;
    const n = String(count);
    if (
      !project &&
      !(await ask(
        t("galleryDeleteChosenConfirm").replace("{n}", n),
        t("delete"),
      ))
    )
      return;
    setBusy(true);
    const action = project
      ? { action: "unlink", project }
      : { action: "delete" };
    const body = all
      ? {
          ...action,
          all: {
            type: type === "all" || type === "saved" ? "" : type,
            saved: type === "saved",
            project,
          },
        }
      : { ...action, ids: [...chosen] };
    try {
      const done = await api<{ ids: string[]; failed: { id: string }[] }>(
        "/v1/gallery/batch",
        "POST",
        body,
      );
      if (done.failed.length)
        setError(t("someNotDone").replace("{n}", String(done.failed.length)));
      endChoosing();
      setRowsAgain((x) => x + 1);
      load(0); // the grid's too
    } catch (e) {
      setError(message(e)); // not made: what is chosen stays
    } finally {
      setBusy(false);
    }
  }
  const actions: SelectAction[] = [
    project
      ? {
          key: "unlink",
          label: t("removeFromProject"),
          icon: <FolderMinusIcon size={18} />,
          onClick: () => void actOnChosen(),
        }
      : {
          key: "delete",
          label: t("delete"),
          icon: <TrashIcon size={18} />,
          onClick: () => void actOnChosen(),
          danger: true,
        },
  ];
  // the +: files of the computer kept in the gallery, one at a time (a
  // project's gallery links them to it); those not kept said at the end
  const fileInput = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(0);
  async function uploadFiles(files: File[]) {
    if (!files.length) return;
    setUploading(files.length);
    let failed = 0;
    let last: unknown;
    for (const f of files) {
      try {
        await response(uploadURL(f.name, project), {
          method: "POST",
          headers: { "Content-Type": "application/octet-stream" },
          body: f,
        });
      } catch (e) {
        failed++;
        last = e;
      }
      setUploading((n) => n - 1); // those left
    }
    setUploading(0);
    if (failed === 1) setError(message(last));
    else if (failed) setError(t("someNotDone").replace("{n}", String(failed)));
    load(0);
    setRowsAgain((x) => x + 1);
  }
  const empty = listed
    ? rows !== null && rows.length === 0
    : loaded && list.items.length === 0;
  return (
    <>
      <div
        className={"page-header" + (project ? " project-media-heading" : "")}
      >
        {project ? (
          <h2 ref={headingRef} tabIndex={-1}>
            {t("projectMedia")}
          </h2>
        ) : (
          <h1 ref={headingRef} tabIndex={-1}>
            {t("gallery")}
          </h1>
        )}
        {!choosing && (
          <ListTools
            searchLabel={t("searchGallery")}
            onSearch={onSearch}
            order={order}
            onOrder={setOrder}
            choices={openedOrders}
            filters={{
              heading: t("showType"),
              items: (["all", ...galleryTypes] as const).map((v) => ({
                value: v,
                label: t(
                  v === "all"
                    ? "showAll"
                    : v === "saved"
                      ? "savedOnly"
                      : (("gallery_" + v) as Key),
                ),
              })),
              value: type,
              onChange: (v) => setType(v as "all" | GalleryType),
            }}
            onSelect={() => {
              // from the grid: the list's first page, read afresh (audit
              // 12/12: an old page shown, chosen before it came)
              if (view === "grid") {
                setPage(1);
                setRows(null);
              }
              setChoosing(true);
            }}
          >
            {/* the other view: a list, or the grid (kept) */}
            <button
              type="button"
              className="icon-button"
              aria-label={t(view === "grid" ? "showList" : "showGrid")}
              data-tip={t(view === "grid" ? "showList" : "showGrid")}
              onClick={() => setView(view === "grid" ? "list" : "grid")}
            >
              {view === "grid" ? (
                <LayoutListIcon size={18} />
              ) : (
                <LayoutMasonryIcon size={18} />
              )}
            </button>
            {/* the +: from the computer (12/12), Pexels to come */}
            <CardMenu
              label={t("addMedia")}
              icon={<PlusIcon size={18} />}
              className="page-menu gallery-add"
              items={[
                {
                  icon: <UploadIcon size={16} />,
                  label: t("uploadFromComputer"),
                  onClick: () => fileInput.current?.click(),
                },
              ]}
            />
          </ListTools>
        )}
      </div>
      {choosing && (
        <SelectionBar
          count={count}
          pageCount={shown.length}
          pageChosen={shown.filter((i) => chosen.has(i.id)).length}
          total={rowsTotal}
          all={all}
          actions={actions}
          onPage={(on) => {
            setAll(false);
            setChosen(on ? new Set(shown.map((i) => i.id)) : new Set());
          }}
          onAll={(on) => {
            setAll(on);
            if (!on) setChosen(new Set());
          }}
          onDone={endChoosing}
          busy={busy}
        />
      )}
      <input
        ref={fileInput}
        type="file"
        multiple
        hidden
        accept={uploadTypes}
        onChange={(e) => {
          void uploadFiles(Array.from(e.target.files ?? []));
          e.target.value = "";
        }}
      />
      {uploading > 0 && (
        <p className="muted" role="status">
          {t("uploadingMedia").replace("{n}", String(uploading))}
        </p>
      )}
      {confirmDialog}
      {empty && !uploading && (
        <p className="muted">
          {t(project && type === "all" ? "noProjectMedia" : emptyOf(type))}
        </p>
      )}
      {listed ? (
        <>
          <GalleryRows
            items={shown}
            thumb={thumb}
            content={content}
            dated={(it) => dateOf(it, order)}
            choosing={choosing}
            chosen={(i) => all || chosen.has(i)}
            onChoose={choose}
            onView={(i) => onPath([i])}
            menu={menu}
          />
          <Pages
            page={page}
            last={pageCount(rowsTotal)}
            onPage={(n) => {
              setPage(n);
              setChosen(new Set());
              setAll(false);
            }}
          />
        </>
      ) : (
        <>
          <Masonry
            items={list.items}
            onView={(i) => onPath([i])}
            onKept={replace}
            menu={menu}
          />
          <div ref={end} aria-hidden="true" />
        </>
      )}
      {editing && (
        <MediaEdit
          label={t("edit")}
          words={{
            title: editing.title,
            tags: editing.tags ?? [],
            description: editing.description ?? "",
            // a colour for a video or a sound: a picture shows itself
            ...(editing.kind === "video" || editing.kind === "audio"
              ? { color: editing.color ?? "" }
              : {}),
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
          onShown={(i) => seen(`/v1/gallery/${enc(i)}`)}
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

// uploadTypes are the files the + offers: those the server keeps
// (gallery.mediaTypes), the same on every system.
const uploadTypes =
  ".png,.jpg,.jpeg,.gif,.webp,.avif,.bmp,.svg," +
  ".mp4,.m4v,.webm,.ogv," +
  ".mp3,.wav,.ogg,.oga,.m4a,.aac,.flac";

// uploadURL is where the + sends a file of name: a project's gallery
// links it to the project.
export const uploadURL = (name: string, project = "") =>
  `/v1/gallery/upload?name=${enc(name)}` +
  (project ? `&project=${enc(project)}` : "");

// reducedMotion says the person asked for less motion: no preview plays.
const reducedMotion = () =>
  window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;

// thumbVersion is the server's gallery.ThumbVersion: changed with it.
const thumbVersion = "1";
// thumb is an item's small copy: a picture's, a video's kept frame.
export const thumb = (it: GalleryItem) =>
  content(it) + "?thumb=" + thumbVersion;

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
  // hovered: the tile under the pointer: a video's preview plays there
  const [hovered, setHovered] = useState("");
  return (
    <div ref={grid} className="masonry" style={{ height: laid?.height ?? 0 }}>
      {laid &&
        items.map((it, i) => (
          <div
            key={it.id}
            className="masonry-tile"
            // audio plays in its tile; a video's hover preview is not "opened"
            data-seen={
              it.kind === "audio" ? `/v1/gallery/${enc(it.id)}` : undefined
            }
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
                color={it.color}
              />
            ) : (
              <button
                type="button"
                className="masonry-view"
                aria-label={it.title}
                onClick={() => {
                  setHovered(""); // never playing behind the viewer
                  onView(it.id);
                }}
                onMouseEnter={() => setHovered(it.id)}
                onMouseLeave={() => setHovered("")}
              >
                <Tile it={it} hovered={hovered === it.id} onKept={onKept} />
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
// grid (12/12). Under the pointer a video plays in its tile, silent, as
// a preview (12/12, Antonio: the film's glass in the middle was ugly):
// loaded only then, never for one in reduced motion.
export function Tile({
  it,
  hovered,
  onKept,
}: {
  it: GalleryItem;
  hovered: boolean;
  onKept: (it: GalleryItem) => void;
}) {
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    if (!video || it.poster) return;
    let live = true;
    void keepPoster(it, video).then((kept) => live && kept && onKept(kept));
    return () => {
      live = false;
    };
  }, [video, it.poster]);
  const preview = hovered && !reducedMotion();
  useEffect(() => {
    if (!preview) setPlaying(false);
  }, [preview]);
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
        {preview && (
          <video
            className={"masonry-preview" + (playing ? " playing" : "")}
            src={content(it)}
            muted
            loop
            autoPlay
            playsInline
            aria-hidden="true"
            onPlaying={() => setPlaying(true)}
          />
        )}
        {/* its length, a play's sign before it: a video at a glance,
            the frame left clean (12/12) */}
        <span className="masonry-badge">
          <PlayIcon size={10} />
          {length(it.duration)}
        </span>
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
