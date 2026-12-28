import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api, ApiError, enc, message } from "./api";
import { useI18n, type Key } from "./i18n";
import {
  matches,
  PageEnd,
  pageFrom,
  pageQuery,
  usePages,
  type Find,
} from "./pages";
import { Segmented } from "./ui";
import {
  ClockIcon,
  FolderBoxIcon,
  GalleryIcon,
  FilmIcon,
  ImageIcon,
  MusicIcon,
  LibraryBigIcon,
  MemoryIcon,
  MessageIcon,
  SearchIcon,
  TrashIcon,
  XIcon,
} from "./icons";
import type { Artifact, Conversation, GalleryItem, Project } from "./types";

// Kind is one of the search's tags (07/12): what it looks among.
export type Kind =
  "chats" | "memory" | "artifacts" | "gallery" | "projects" | "automations";
const kinds: Kind[] = [
  "chats",
  "memory",
  "artifacts",
  "gallery",
  "projects",
  "automations",
];
const tagLabel: Record<Kind | "all", Key> = {
  all: "searchAll",
  chats: "chats",
  memory: "memory",
  artifacts: "artifacts",
  gallery: "gallery",
  projects: "projects",
  automations: "automations",
};
// placeholder: the field's words, as its tag narrows it (11/12): a
// list's lens opens on its own, and says so
const placeholder: Record<Kind | "all", Key> = {
  all: "searchPlaceholder",
  chats: "searchChats",
  memory: "searchMemories",
  artifacts: "searchArtifacts",
  gallery: "searchGallery",
  projects: "searchProjects",
  automations: "searchAutomations",
};
const kindIcon: Record<Kind, ReactNode> = {
  chats: <MessageIcon size={16} />,
  memory: <MemoryIcon size={16} />,
  artifacts: <LibraryBigIcon size={16} />,
  gallery: <GalleryIcon size={16} />,
  projects: <FolderBoxIcon size={16} />,
  automations: <ClockIcon size={16} />,
};

// Found is one result: what it says, and how it opens (a memory opens
// nothing: it can be forgotten).
type Found = {
  kind: Kind;
  id: string;
  title: string;
  detail?: string;
  // icon: its own, else its kind's (a gallery's video, its sound: 12/12)
  icon?: ReactNode;
};
// mediaIcon is a gallery item's, by its kind: a picture, a film, a note.
const mediaIcon = (kind: string) =>
  kind === "video" ? (
    <FilmIcon size={16} />
  ) : kind === "audio" ? (
    <MusicIcon size={16} />
  ) : (
    <ImageIcon size={16} />
  );
type Memory = {
  id: string;
  content: string;
  created: string;
  project_name?: string;
};

// shown: the results of each kind shown under All.
const shown = 6;

// listed is a list of the server's, searched there, a page at a time; one
// it does not keep (no gallery) has nothing.
const listed =
  <G, X>(path: string, list: (x: X) => G[], as: (g: G) => Found): Find<Found> =>
  (words, ask) =>
    api<X>(path + pageQuery(words, ask), "GET", undefined, ask.signal)
      .then((x) => pageFrom(list(x) ?? [], ask, as))
      .catch((e) => {
        if (
          ask.from === 0 &&
          e instanceof ApiError &&
          (e.status === 404 || e.status === 409 || e.status === 501)
        )
          return { rows: [] }; // feature not kept here
        throw e;
      });
// the archived chats too, last: found, they open as any (11/12)
const findChats = listed(
  "/v1/conversations?archived=any&",
  (x: Conversation[]) => x,
  (c) => ({ kind: "chats", id: c.id, title: c.title || c.id }),
);
const findArtifacts = listed(
  "/v1/artifacts?",
  (x: { artifacts: Artifact[] }) => x.artifacts,
  (a) => ({
    kind: "artifacts",
    id: a.id,
    title: a.title,
    detail: a.conversation_title,
  }),
);
const findGallery = listed(
  "/v1/gallery?",
  (x: { items: GalleryItem[] }) => x.items,
  (g) => ({
    kind: "gallery",
    id: g.id,
    title: g.title,
    detail: g.tags.join(", "),
    icon: mediaIcon(g.kind),
  }),
);
const findProjects = listed(
  "/v1/projects?",
  (x: Project[]) => x,
  (p) => ({ kind: "projects", id: p.id, title: p.name, detail: p.brief }),
);

// SearchDialog is the app's search (the lens at the top left, Ctrl/⌘+K):
// one field over the chats' titles, the memories (by meaning, as the
// agent recalls them), the artifacts, the projects and the automations;
// a tag narrows it. Enter opens the first result, arrows move; a memory
// found can be forgotten here (the user sees and removes what the app
// keeps of them).
export function SearchDialog({
  onClose,
  onOpen,
  byKey,
  tag: first = "all",
}: {
  onClose: () => void;
  onOpen: (f: Found) => void;
  // byKey: opened from the keyboard (Ctrl/⌘+K), the focus goes back
  // where it was; opened with a click, nothing is left marked (07/12)
  byKey: boolean;
  // tag: the tag it opens on (a list's lens opens on its own, 11/12)
  tag?: Kind | "all";
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const field = useRef<HTMLInputElement>(null);
  // opening: a result is being opened: the focus is the new screen's
  const opening = useRef(false);
  const [q, setQ] = useState("");
  const [tag, setTag] = useState<Kind | "all">(first);
  const [error, setError] = useState("");
  // words: what the lists are asked for, a moment after the typing stops
  const [words, setWords] = useState("");
  useEffect(() => {
    const wait = setTimeout(() => setWords(q.trim()), 120);
    return () => clearTimeout(wait);
  }, [q]);
  const pages = {
    chats: usePages(findChats, words),
    artifacts: usePages(findArtifacts, words),
    gallery: usePages(findGallery, words),
    projects: usePages(findProjects, words),
  };
  const all = Object.values(pages);
  const [automations, setAutomations] =
    useState<{ name: string; prompt?: string }[]>();
  // read: the lists are in; until then no "nothing found" (14/12)
  const read = !!automations && all.every((p) => p.rows);
  const [memories, setMemories] = useState<Memory[]>([]);
  // memoryOff: the memory is off here (--no-memory): no tag, no error
  const [memoryOff, setMemoryOff] = useState(false);
  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    d?.showModal();
    field.current?.focus();
    // few, read once, filtered here
    api<{ name: string; prompt?: string }[]>("/v1/triggers")
      .then((x) => setAutomations(x ?? []))
      .catch(() => setAutomations([]));
    return () => {
      d?.close(); // the browser gives the focus back to the lens, or...
      if (byKey && !opening.current) back?.focus();
      else (document.activeElement as HTMLElement | null)?.blur();
    };
  }, []);
  // the memories by meaning, as the agent recalls them: asked of the
  // server, a moment after the typing stops
  useEffect(() => {
    if (memoryOff || (tag !== "all" && tag !== "memory")) return;
    let live = true;
    setMemories([]); // never another query's while this one is asked
    const timer = setTimeout(() => {
      api<Memory[]>(`/v1/memories?q=${enc(q.trim())}&limit=20`)
        .then((m) => {
          if (!live) return;
          setMemories(m ?? []);
          setError("");
        })
        .catch((e) => {
          if (!live) return;
          if (e instanceof ApiError && e.status === 409) setMemoryOff(true);
          else setError(message(e));
        });
    }, 250);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [q, tag, memoryOff]);
  const found: Record<Kind, Found[]> = {
    chats: pages.chats.rows ?? [],
    memory: memories.map((m) => ({
      kind: "memory",
      id: m.id,
      title: m.content,
      detail: m.project_name,
    })),
    artifacts: pages.artifacts.rows ?? [],
    gallery: pages.gallery.rows ?? [],
    projects: pages.projects.rows ?? [],
    automations: (automations ?? [])
      .filter((a) => matches(a.name + " " + (a.prompt ?? ""), words))
      .map((a) => ({
        kind: "automations",
        id: a.name,
        title: a.name,
        detail: a.prompt,
      })),
  };
  // page: the one list shown, read on as it scrolls; none under All
  const page = tag in pages ? pages[tag as keyof typeof pages] : undefined;
  // failed: what went wrong of what is shown, one list of All's enough
  const failed =
    tag === "all"
      ? (all.find((p) => p.end.failed)?.end.failed ?? "")
      : (page?.end.failed ?? "");
  // other words or another tag, from the top
  const results = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (results.current) results.current.scrollTop = 0;
  }, [words, tag]);
  // entered: Enter was pressed; the first of the words written opens once
  // it is known, never of the list before, never waiting for the lists
  // under it (audit 26/12)
  const entered = useRef(false);
  useEffect(() => {
    if (entered.current) openFirst();
  });
  const resultButtons = () =>
    Array.from(
      dialog.current?.querySelectorAll<HTMLButtonElement>(".search-result") ??
        [],
    );
  // openFirst: the first result that opens: never a memory's bin (Enter
  // would forget it, audit 07/12)
  function openFirst() {
    if (!read || q.trim() !== words) return;
    for (const kind of tag === "all" ? kinds : [tag]) {
      if (kind === "memory") continue;
      if (kind !== "automations" && !pages[kind].settled) return;
      if (found[kind].length) break;
    }
    entered.current = false;
    resultButtons()
      .find((x) => !x.closest(".search-row"))
      ?.click();
  }
  const groups = (tag === "all" ? kinds : [tag])
    .map((k) => ({
      kind: k,
      items: tag === "all" ? found[k].slice(0, shown) : found[k],
    }))
    .filter((g) => g.items.length > 0);
  function forget(id: string) {
    api(`/v1/memories/${enc(id)}`, "DELETE")
      .then(() => {
        setMemories((m) => m.filter((x) => x.id !== id));
        field.current?.focus(); // the row gone, the keyboard back at the field
      })
      .catch((e) => setError(message(e)));
  }
  function move(e: React.KeyboardEvent) {
    const items = resultButtons();
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const to = e.key === "ArrowDown" ? at + 1 : at - 1;
      if (to === items.length) page?.end.grow();
      if (to < 0) field.current?.focus();
      else items[Math.min(to, items.length - 1)]?.focus();
    } else if (e.key === "Enter" && e.target === field.current) {
      e.preventDefault();
      entered.current = true;
      openFirst();
    }
  }
  return (
    <dialog
      ref={dialog}
      className="search-dialog"
      aria-label={t("search")}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        // the dialog itself is only its backdrop: its content is a box
        if (e.target === dialog.current) onClose();
      }}
      onKeyDown={move}
    >
      <div className="search-box">
        <div className="search-field">
          <SearchIcon size={18} />
          <input
            ref={field}
            value={q}
            placeholder={t(placeholder[tag])}
            aria-label={t("search")}
            onChange={(e) => {
              entered.current = false;
              setQ(e.target.value);
            }}
          />
          <button
            type="button"
            className="quiet search-close"
            aria-label={t("close")}
            title={t("close")}
            onClick={onClose}
          >
            <XIcon size={18} />
          </button>
        </div>
        <Segmented
          label={t("searchIn")}
          value={tag}
          options={(["all", ...kinds] as const)
            .filter((k) => k !== "memory" || !memoryOff)
            .map((k) => ({
              value: k,
              label: t(tagLabel[k]),
            }))}
          onChange={(v) => {
            entered.current = false;
            setTag(v as Kind | "all");
          }}
        />
        {error && <p className="danger">{error}</p>}
        <div className="search-results" ref={results}>
          {/* until the lists are in, their rows' skeleton (15/12,
              Antonio): nothing found, or found only in part, is not said */}
          {!read && (
            <div className="search-loading" aria-busy="true">
              {[70, 45, 60, 35, 55].map((w) => (
                <span className="search-skeleton" key={w}>
                  <span className="search-skeleton-icon" />
                  <span
                    className="search-skeleton-line"
                    style={{ width: `${w}%` }}
                  />
                </span>
              ))}
            </div>
          )}
          {read && groups.length === 0 && !failed && (
            <p className="muted search-none">{t("searchNothing")}</p>
          )}
          {read &&
            groups.map((g) => (
              <section key={g.kind} aria-label={t(tagLabel[g.kind])}>
                {tag === "all" && (
                  <p className="picker-heading" aria-hidden="true">
                    {t(tagLabel[g.kind])}
                  </p>
                )}
                {g.items.map((f) =>
                  f.kind === "memory" ? (
                    <div className="search-row" key={f.id}>
                      <span className="search-memory">
                        {kindIcon.memory}
                        <span className="search-text">{f.title}</span>
                      </span>
                      <button
                        type="button"
                        className="quiet search-result"
                        aria-label={`${t("forget")}: ${f.title}`}
                        title={t("forget")}
                        onClick={() => forget(f.id)}
                      >
                        <TrashIcon size={16} />
                      </button>
                    </div>
                  ) : (
                    <button
                      key={f.kind + f.id}
                      type="button"
                      className="search-result"
                      onClick={() => {
                        opening.current = true; // the new screen takes the focus
                        onOpen(f);
                      }}
                    >
                      {f.icon ?? kindIcon[f.kind]}
                      <span className="search-text">
                        {f.title}
                        {f.detail && (
                          <span className="muted"> · {f.detail}</span>
                        )}
                      </span>
                    </button>
                  ),
                )}
              </section>
            ))}
          {read && failed && <p className="muted search-none">{failed}</p>}
          {read && page && <PageEnd {...page.end} />}
        </div>
      </div>
    </dialog>
  );
}
export type { Found };
