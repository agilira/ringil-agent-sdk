import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { useI18n } from "./i18n";
import {
  CheckIcon,
  ChevronRightIcon,
  FolderIcon,
  FolderOpenIcon,
  LaptopIcon,
  ProjectIcon,
  SearchIcon,
  SquarePenIcon,
  ChevronDownIcon,
  FolderAddIcon,
  LogoIcon,
} from "./icons";
import { api } from "./api";
import type { Project } from "./types";

// Place is where a new chat works: a project, or a workspace (a folder of
// the person's own, 14/12).
export type Place = {
  id: string;
  name: string;
  workspace?: boolean;
  icon?: string;
  color?: string;
};

// placeIcon: a workspace is a computer's folder, a project its own icon;
// from scratch, a new session's (14/12, Antonio).
export function placeIcon(p: Place | undefined, size: number) {
  if (!p) return <SquarePenIcon size={size} />;
  if (p.workspace) return <LaptopIcon size={size} />;
  return <ProjectIcon name={p.icon} color={p.color} size={size} />;
}

// PlacePicker chooses where a new chat works, over its box (14/12): From
// scratch first, the latest places used, the projects in a list at the
// side with a search, and a folder of one's own to work in. It opens
// downwards; arrows move, Esc or a click elsewhere closes it. A chat
// going on, in none, moves there with it (16/12): no From scratch.
export function PlacePicker({
  value,
  recent,
  places,
  onChange,
  onFolder,
  scratch = true,
  compact = false,
  disabled = false,
}: {
  // value: the place's id, "" for from scratch
  value: string;
  recent: Place[];
  // places: every place, the workspaces too (one just opened is in no
  // list yet: audit 14/12); the side list shows the projects
  places: Place[];
  onChange: (id: string) => void;
  // onFolder asks the system for a folder to work in; none where there
  // is no dialog for it (a browser)
  onFolder?: () => void;
  // scratch: From scratch offered (a new chat's), first
  scratch?: boolean;
  // compact: a folder+ for the button, the sidebar's (16/12): its menu
  // placed over the page, out of the sidebar's scroll
  compact?: boolean;
  // disabled: there, still, while it cannot change (a chat working is
  // not moved): never gone and back, the line jumping (16/12, Antonio)
  disabled?: boolean;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  // disabled while open: closed, never back by itself (audit 16/12)
  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);
  const [side, setSide] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const sideId = useId();
  const chosen = places.find((p) => p.id === value);
  // at: the compact menu's place, under its button, inside the window
  // (above it where there is no room under), closed if the page scrolls
  const [at, setAt] = useState<CSSProperties>();
  const menu = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const b = button.current?.getBoundingClientRect();
    const m = menu.current;
    if (!open || !compact || !b || !m) return;
    const edge = 8;
    const under = b.bottom + 4;
    const top =
      under + m.offsetHeight <= innerHeight - edge
        ? under
        : Math.max(edge, b.top - 4 - m.offsetHeight);
    setAt({
      position: "fixed",
      top,
      left: Math.max(edge, Math.min(b.left, innerWidth - edge - m.offsetWidth)),
      bottom: "auto",
      right: "auto",
    });
    const close = (e: Event) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    const resized = () => setOpen(false);
    addEventListener("scroll", close, true);
    addEventListener("resize", resized);
    return () => {
      removeEventListener("scroll", close, true);
      removeEventListener("resize", resized);
    };
  }, [open, compact]);
  const projects = places.filter((p) => !p.workspace);
  useEffect(() => {
    if (!open) {
      setSide(false);
      return;
    }
    (
      box.current?.querySelector<HTMLButtonElement>('[aria-checked="true"]') ??
      // the first item: with no From scratch nor recents, the projects'
      box.current?.querySelector<HTMLButtonElement>(".picker-menu > button")
    )?.focus();
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  function shut() {
    setOpen(false);
    button.current?.focus();
  }
  // choose: the menu closes, the focus goes where onChange puts it (the
  // message box), not back to the pill (audit 14/12)
  function choose(id: string) {
    setOpen(false);
    onChange(id);
  }
  function move(e: KeyboardEvent) {
    if (side) {
      if (e.key === "Tab") setOpen(false);
      return;
    }
    const items = Array.from(
      box.current?.querySelectorAll<HTMLButtonElement>(
        ".picker-menu:not(.picker-side) > button",
      ) ?? [],
    );
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    const to = {
      ArrowDown: at + 1,
      ArrowUp: at - 1,
      Home: 0,
      End: items.length - 1,
    }[e.key];
    if (e.key === "Escape" || e.key === "Tab") {
      if (e.key === "Escape") e.stopPropagation();
      shut();
    } else if (to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length]?.focus();
    }
  }
  const row = (p: Place | undefined) => {
    const id = p?.id ?? "";
    return (
      <button
        key={id || "scratch"}
        type="button"
        role="menuitemradio"
        aria-checked={id === value}
        onClick={() => choose(id)}
      >
        <span className="place-row">
          {placeIcon(p, 16)}
          <span className="picker-title">{p?.name ?? t("fromScratch")}</span>
        </span>
        {id === value && <CheckIcon size={16} />}
      </button>
    );
  };
  return (
    <div
      className="picker place-picker"
      ref={box}
      onKeyDown={open ? move : undefined}
    >
      {compact ? (
        <button
          ref={button}
          type="button"
          className="side-add"
          aria-haspopup="menu"
          aria-expanded={open}
          aria-label={t("openWorkspace")}
          data-tip={t("openWorkspace")}
          data-tip-side="above"
          onClick={() => setOpen((o) => !o)}
        >
          <FolderAddIcon size={14} />
        </button>
      ) : (
        <button
          ref={button}
          type="button"
          className="quiet place-button"
          aria-haspopup="menu"
          aria-expanded={open}
          aria-label={`${t("placeMenu")}: ${chosen?.name ?? t("projectOrFolder")}`}
          disabled={disabled}
          onClick={() => setOpen((o) => !o)}
        >
          {/* Ringil's star, the place's name (none chosen: what there is
            to choose, 14/12), the arrow down. The star stays whatever is
            chosen: the name says the place, the star is Ringil's (15/12,
            Antonio: one icon there, its brand) */}
          <span className="place-logo">
            <LogoIcon size={18} />
          </span>
          <span className="place-name">
            {chosen?.name ?? t("projectOrFolder")}
          </span>
          <ChevronDownIcon size={14} />
        </button>
      )}
      {open && !disabled && (
        <div
          className="picker-menu"
          role="menu"
          aria-label={t("placeMenu")}
          ref={menu}
          style={compact ? (at ?? { visibility: "hidden" }) : undefined}
        >
          {/* a light line between the groups: from scratch, the recents,
              the workspaces (14/12, Antonio) */}
          {scratch && (
            <>
              {row(undefined)}
              <div className="picker-line" role="separator" />
            </>
          )}
          {recent.length > 0 && (
            <p className="picker-heading" aria-hidden="true">
              {t("recents")}
            </p>
          )}
          {recent.map(row)}
          {recent.length > 0 && (
            <div className="picker-line" role="separator" />
          )}
          <p className="picker-heading" aria-hidden="true">
            {t("workspaces")}
          </p>
          <button
            type="button"
            role="menuitem"
            className="picker-more"
            aria-haspopup="menu"
            aria-expanded={side}
            aria-controls={side ? sideId : undefined}
            onClick={() => setSide((s) => !s)}
            onKeyDown={(e) => {
              if (e.key === "ArrowRight") {
                e.preventDefault();
                setSide(true);
              }
            }}
          >
            <span className="place-row">
              <FolderIcon size={16} />
              <span className="picker-title">{t("projects")}</span>
            </span>
            <ChevronRightIcon size={16} />
          </button>
          {onFolder && (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                setOpen(false);
                onFolder();
              }}
            >
              <span className="place-row">
                <FolderOpenIcon size={16} />
                <span className="picker-title">{t("selectFolder")}</span>
              </span>
            </button>
          )}
        </div>
      )}
      {open && !disabled && side && (
        <ProjectSearch
          id={sideId}
          projects={projects}
          value={value}
          anchor={box.current?.querySelector<HTMLElement>(".picker-more")}
          onBack={() => {
            setSide(false);
            box.current?.querySelector<HTMLElement>(".picker-more")?.focus();
          }}
          onChosen={choose}
        />
      )}
    </div>
  );
}

// ProjectSearch is the projects' list beside the menu's row, a search on
// top: the words narrow it as they are written; arrows move from the
// search to the list, Esc or the arrow left go back to the row.
function ProjectSearch({
  id,
  projects,
  value,
  anchor,
  onBack,
  onChosen,
}: {
  id: string;
  projects: Place[];
  value: string;
  anchor: HTMLElement | null | undefined;
  onBack: () => void;
  onChosen: (id: string) => void;
}) {
  const { t } = useI18n();
  const list = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const [words, setWords] = useState("");
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  const shown = projects.filter((p) =>
    p.name.toLowerCase().includes(words.trim().toLowerCase()),
  );
  useLayoutEffect(() => {
    const el = list.current;
    const menu = anchor?.closest(".picker-menu");
    if (!el || !anchor || !menu) return;
    const row = anchor.getBoundingClientRect();
    const box = menu.getBoundingClientRect();
    const gap = 4;
    const edge = 8;
    // at the right of the menu, which sits at the left; else at its left
    const left =
      box.right + gap + el.offsetWidth <= innerWidth - edge
        ? box.right + gap
        : Math.max(edge, box.left - gap - el.offsetWidth);
    const top = Math.max(
      edge,
      Math.min(row.top, innerHeight - edge - el.offsetHeight),
    );
    setPlace({ left, top });
  }, [anchor]);
  // the search once the list is placed: a hidden field takes no focus
  const placed = place.visibility !== "hidden";
  useEffect(() => {
    if (placed) search.current?.focus();
  }, [placed]);
  function keys(e: KeyboardEvent) {
    const items = Array.from(
      list.current?.querySelectorAll<HTMLElement>(
        "input, [role=menuitemradio]",
      ) ?? [],
    );
    const at = items.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1 }[e.key];
    const inSearch = document.activeElement === search.current;
    if (e.key === "Escape" || (e.key === "ArrowLeft" && !inSearch)) {
      e.preventDefault();
      e.stopPropagation();
      onBack();
    } else if (to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length]?.focus();
    } else if (e.key === "Enter" && inSearch && shown.length) {
      e.preventDefault();
      onChosen(shown[0].id);
    }
  }
  return (
    <div
      ref={list}
      id={id}
      className="picker-menu picker-side place-side"
      role="menu"
      aria-label={t("projects")}
      style={place}
      onKeyDown={keys}
    >
      <label className="place-search">
        <SearchIcon size={14} />
        <input
          ref={search}
          type="search"
          value={words}
          placeholder={t("searchProjects")}
          aria-label={t("searchProjects")}
          onChange={(e) => setWords(e.target.value)}
        />
      </label>
      {shown.map((p) => (
        <button
          key={p.id}
          type="button"
          role="menuitemradio"
          aria-checked={p.id === value}
          onClick={() => onChosen(p.id)}
        >
          <span className="place-row">
            {placeIcon(p, 16)}
            <span className="picker-title">{p.name}</span>
          </span>
          {p.id === value && <CheckIcon size={16} />}
        </button>
      ))}
      {!shown.length && (
        <p className="picker-heading place-none">{t("noProjectsFound")}</p>
      )}
    </div>
  );
}

// pickWorkspace asks the system for a folder and gives its workspace, made
// the first time (14/12); none where the person chose none.
export async function pickWorkspace(): Promise<Project | undefined> {
  const got = await api<{ dir: string }>("/v1/projects/pick", "POST", {
    for: "workspace",
  });
  if (!got.dir) return undefined;
  return api<Project>("/v1/projects", "POST", {
    workspace: true,
    folder: got.dir,
  });
}

// useFolderDialog: the system's folder dialog is there (the desktop
// window on Linux gives the page none of its own, 08/12).
export function useFolderDialog() {
  const [can, setCan] = useState(false);
  useEffect(() => {
    api<{ pick?: boolean }>("/v1/settings/workdir")
      .then((w) => setCan(!!w.pick))
      .catch(() => {}); // the page's own dialog, then
  }, []);
  return can;
}

// recentPlaces are the latest places the chats worked in, newest first,
// once each and only those still there: at most n (14/12: three).
export function recentPlaces<T extends Place>(
  chats: { project?: string; updated?: string }[],
  places: T[],
  n: number,
): T[] {
  const byId = new Map(places.map((p) => [p.id, p]));
  const out: T[] = [];
  const sorted = [...chats].sort((a, b) =>
    (b.updated ?? "").localeCompare(a.updated ?? ""),
  );
  for (const c of sorted) {
    const p = c.project ? byId.get(c.project) : undefined;
    if (p && !out.includes(p)) out.push(p);
    if (out.length === n) break;
  }
  return out;
}
