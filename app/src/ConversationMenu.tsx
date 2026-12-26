import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ChangeEvent,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { api, enc, message } from "./api";
import { matches, PageEnd, pageOf, usePages, type Ask } from "./pages";
import type { Conversation, Project } from "./types";
import { useI18n } from "./i18n";
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  CheckIcon,
  ChevronRightIcon,
  FolderIcon,
  EyeOffIcon,
  MoreIcon,
  PenLineIcon,
  PinIcon,
  SearchIcon,
  TrashIcon,
} from "./icons";

// CardMenu is a card's ⋯ menu in a list (artifacts, projects; 09/12), as
// a chat's in the sidebar: an icon before each word, the one that deletes
// in red.
export type CardMenuItem = {
  icon?: ReactNode;
  label: string;
  onClick: () => void;
  danger?: boolean;
  // checked: a choice among the menu's (a list's order): its check at
  // the end when it is the one
  checked?: boolean;
  // toggle: checked says it is on, not the one of a choice (a document's
  // Bold in its bar's ⋯): a checkbox's item
  toggle?: boolean;
  // keys: its shortcut, said at its end, muted (a document's Strikethrough)
  keys?: string;
  // heading: a group's name, said above its first item (a list's
  // order, then its type)
  heading?: string;
  // disabled: it says what is so (a media in the gallery), nothing to
  // do; still reached by the keys and read (aria-disabled, audit 11/12)
  disabled?: boolean;
  // projects: it opens the projects' menu beside it, searched, as a
  // chat's Move to a project (an artifact's: 13/12); onClick unused.
  // With linked, the projects it is in among many (a media's, 14/12): each
  // ticked, a click links or unlinks it at once and the menu stays open.
  projects?: {
    list: Project[];
    onPick: (id: string) => void | Promise<void>;
    linked?: string[];
  };
};
// groups are a menu's items in their groups: one starts at each item with
// a heading; those before the first have none.
function groups(items: CardMenuItem[]) {
  const out: { heading?: string; items: CardMenuItem[] }[] = [];
  for (const it of items) {
    if (it.heading || !out.length) out.push({ heading: it.heading, items: [] });
    out[out.length - 1].items.push(it);
  }
  return out;
}
// menuArrows: the arrows in a ⋯ menu (audit 17/12: only Tab went into
// them): down from its button opens it and goes to its first item, then
// down and up go through its items and round; a submenu keeps its own
export function menuArrows(e: KeyboardEvent<HTMLDetailsElement>) {
  if (e.defaultPrevented || (e.key !== "ArrowDown" && e.key !== "ArrowUp"))
    return;
  const d = e.currentTarget;
  const items = () =>
    Array.from(
      d.querySelectorAll<HTMLElement>(".menu button:not(:disabled)"),
    ).filter((b) => !b.closest(".submenu") && b.getClientRects().length);
  if (!d.open) {
    if (e.key !== "ArrowDown") return;
    e.preventDefault();
    d.open = true;
    requestAnimationFrame(() => items()[0]?.focus());
    return;
  }
  e.preventDefault();
  const all = items();
  if (!all.length) return;
  const at = all.indexOf(document.activeElement as HTMLElement);
  const to =
    at < 0
      ? e.key === "ArrowDown"
        ? 0
        : all.length - 1
      : at + (e.key === "ArrowDown" ? 1 : -1);
  all[(to + all.length) % all.length].focus();
}

// With an icon of its own it is a page's menu (a list's order, 11/12):
// the bare icon button of the page's header; with a class of its own, a
// menu placed by its container (a media's, over it or in a bar).
export function CardMenu({
  label,
  items,
  icon,
  className,
  tip = true,
  tipSide,
  beside = false,
  disabled = false,
}: {
  label: string;
  items: CardMenuItem[];
  // disabled: nothing to choose there (a document's styles in a table's
  // cell): seen, read, not opened
  disabled?: boolean;
  icon?: ReactNode;
  className?: string;
  // tip: its name as a tooltip; none where it shows its name (a title),
  // nor on a media's or an artifact's ⋯, which says itself (15/12, Antonio)
  tip?: boolean;
  // tipSide: where the tooltip goes, as the tooltips' data-tip-side
  tipSide?: string;
  // beside: the menu opens at the button's right (useMenuPlace)
  beside?: boolean;
}) {
  const details = useRef<HTMLDetailsElement>(null);
  const subButton = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [sub, setSub] = useState(false);
  const close = () => {
    if (details.current) details.current.open = false;
  };
  const place = useMenuPlace(details, open, close, beside);
  const menuId = useId();
  const subId = menuId + "-sub";
  return (
    <details
      ref={details}
      className={
        "conversation-menu " +
        (className ?? (icon ? "page-menu" : "item-card-menu"))
      }
      onToggle={(e) => {
        setOpen(e.currentTarget.open);
        if (!e.currentTarget.open) setSub(false);
      }}
      onKeyDown={(e) => {
        if (disabled && !e.currentTarget.open) return;
        menuArrows(e);
        if (e.key !== "Escape" || !e.currentTarget.open) return;
        // the menu's Escape, not the page's, nor the dialog's it is in
        // (the whole screen's image: Escape closed it with the menu)
        e.stopPropagation();
        e.preventDefault();
        if (sub) {
          // the projects' menu first, then the menu
          setSub(false);
          subButton.current?.focus();
          return;
        }
        close();
        e.currentTarget.querySelector("summary")?.focus();
      }}
    >
      <summary
        aria-label={label}
        aria-disabled={disabled || undefined}
        onClick={disabled ? (e) => e.preventDefault() : undefined}
        data-tip={tip ? label : undefined}
        data-tip-side={tip ? tipSide : undefined}
      >
        {icon ?? <MoreIcon size={16} />}
      </summary>
      {open && (
        <div
          className="menu placed"
          style={place}
          role={
            items.some((it) => it.checked !== undefined) ? "menu" : undefined
          }
        >
          {groups(items).map((g, gi) => {
            const buttons = g.items.map((it) =>
              it.projects ? (
                <div key={it.label} className="menu-sub">
                  <button
                    ref={subButton}
                    type="button"
                    aria-expanded={sub}
                    aria-controls={sub ? subId : undefined}
                    onClick={() => setSub((m) => !m)}
                    onKeyDown={(e) => {
                      if (e.key === "ArrowRight") {
                        e.preventDefault();
                        setSub(true);
                      }
                    }}
                  >
                    {it.icon}
                    {it.label}
                    <ChevronRightIcon size={14} />
                  </button>
                  {sub && subButton.current && (
                    <ProjectChoice
                      id={subId}
                      label={it.label}
                      anchor={subButton.current.getBoundingClientRect()}
                      projects={it.projects.list}
                      linked={it.projects.linked}
                      onBack={() => {
                        setSub(false);
                        subButton.current?.focus();
                      }}
                      onMove={(id) => {
                        if (it.projects!.linked) return it.projects!.onPick(id);
                        const summary =
                          details.current?.querySelector("summary");
                        close();
                        summary?.focus();
                        it.projects!.onPick(id);
                      }}
                    />
                  )}
                </div>
              ) : (
                <button
                  key={it.label}
                  type="button"
                  className={it.danger ? "danger" : undefined}
                  aria-disabled={it.disabled}
                  role={
                    it.checked === undefined
                      ? undefined
                      : it.toggle
                        ? "menuitemcheckbox"
                        : "menuitemradio"
                  }
                  aria-checked={it.checked}
                  onClick={(e) => {
                    if (it.disabled) return;
                    // the focus back on the menu's button, as with Escape:
                    // the item goes with the menu, and the focus with it out
                    // of its place (a dialog's keys lost, audit 11/12)
                    const summary = e.currentTarget
                      .closest("details")
                      ?.querySelector("summary");
                    close();
                    summary?.focus();
                    it.onClick();
                  }}
                >
                  {it.icon}
                  {it.label}
                  {it.keys && <span className="menu-keys">{it.keys}</span>}
                  {it.checked && (
                    <span className="menu-check">
                      <CheckIcon size={16} />
                    </span>
                  )}
                </button>
              ),
            );
            if (!g.heading) return buttons;
            // a named group (a list's order, its type): said as one
            const head = menuId + "-g" + gi;
            return (
              <div key={head} role="group" aria-labelledby={head}>
                <p id={head} className="menu-heading">
                  {g.heading}
                </p>
                {buttons}
              </div>
            );
          })}
        </div>
      )}
    </details>
  );
}

// useMenuPlace places a row's menu by the window, beside its button,
// where it is seen whole: under it, else above (a row low in the sidebar,
// 05/12); its right edge with the button's, else its left with the
// title's. Fixed, so a scrolling list never cuts it; closed on a scroll or
// a resize outside it, which would leave it behind.
export function useMenuPlace(
  details: React.RefObject<HTMLDetailsElement | null>,
  open: boolean,
  close: () => void,
  beside = false,
) {
  const [place, setPlace] = useState<CSSProperties>();
  const closeRef = useRef(close);
  closeRef.current = close;
  useLayoutEffect(() => {
    const d = details.current;
    const menu = d?.querySelector<HTMLElement>(":scope > .menu");
    if (!open || !d || !menu) return setPlace(undefined);
    const s = d.querySelector("summary")!.getBoundingClientRect();
    const w = menu.offsetWidth;
    const h = menu.offsetHeight;
    const below = s.bottom + gap + h <= window.innerHeight - edge;
    const above = s.top - gap - h >= edge;
    // beside: at the button's right, its top with the button's (a
    // sidebar row's +, out over the page: 16/12, Antonio)
    const top = beside
      ? s.top
      : below || !above
        ? s.bottom + gap
        : s.top - gap - h;
    const left = beside
      ? s.right + gap
      : s.right - w >= edge
        ? s.right - w
        : s.left;
    setPlace({
      top: Math.max(edge, Math.min(top, window.innerHeight - edge - h)),
      left: Math.max(edge, Math.min(left, window.innerWidth - edge - w)),
    });
  }, [open, details, beside]);
  useEffect(() => {
    if (!open) return;
    const away = (e: Event) => {
      const t = e.target;
      if (t instanceof Node && details.current?.contains(t)) return;
      closeRef.current();
    };
    window.addEventListener("scroll", away, true);
    window.addEventListener("resize", away);
    return () => {
      window.removeEventListener("scroll", away, true);
      window.removeEventListener("resize", away);
    };
  }, [open, details]);
  return place;
}

// ConversationMenu is a conversation's menu, the same in the sidebar's row
// and in the bar above the chat (05/12): Rename (the title becomes a field
// where it is), Pin, Archive, and Delete in red; an icon before each word.
// Where a chat works is chosen over its box (16/12: no Move here).
export function ConversationMenu({
  conversation: c,
  summary,
  label,
  tip = false,
  onRename,
  onHide,
  onDelete,
  onChanged,
  onError,
}: {
  conversation: Conversation;
  summary: ReactNode;
  // label names a summary without words (an icon); one with words is
  // named by them.
  label?: string;
  // tip: the label in the app's tooltip (the top bar's, 16/12); none
  // elsewhere: a chat's ⋯ is its menu, plain to all
  tip?: boolean;
  onRename: () => void;
  // onHide takes it off the sidebar until worked on again (16/12): the
  // sidebar's chats in no place only
  onHide?: () => void;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const details = useRef<HTMLDetailsElement>(null);
  const [open, setOpen] = useState(false);
  const place = useMenuPlace(details, open, close);
  function close() {
    if (details.current) details.current.open = false;
  }
  function patch(body: object) {
    close();
    api(`/v1/conversations/${enc(c.id)}`, "PATCH", body)
      .then(onChanged)
      .catch((e) => onError(message(e)));
  }
  return (
    <details
      ref={details}
      className="conversation-menu"
      onToggle={(e) => {
        setOpen(e.currentTarget.open);
      }}
      onKeyDown={(e) => {
        menuArrows(e);
        if (e.key !== "Escape" || !e.currentTarget.open) return;
        // the menu's Escape, not the page's, nor the dialog's it is in
        e.stopPropagation();
        e.preventDefault();
        close();
        e.currentTarget.querySelector("summary")?.focus();
      }}
    >
      <summary aria-label={label} data-tip={tip ? label : undefined}>
        {summary}
      </summary>
      {open && (
        <div className="menu placed" style={place}>
          <button
            onClick={() => {
              close();
              onRename();
            }}
          >
            <PenLineIcon size={16} />
            {t("rename")}
          </button>
          {!c.archived && (
            <button onClick={() => patch({ pinned: !c.pinned })}>
              <PinIcon size={16} />
              {t(c.pinned ? "unpin" : "pin")}
            </button>
          )}
          <button onClick={() => patch({ archived: !c.archived })}>
            {c.archived ? (
              <ArchiveRestoreIcon size={16} />
            ) : (
              <ArchiveIcon size={16} />
            )}
            {t(c.archived ? "restore" : "archive")}
          </button>
          {onHide && (
            <button
              onClick={() => {
                close();
                onHide();
              }}
            >
              <EyeOffIcon size={16} />
              {t("removeFromSidebar")}
            </button>
          )}
          <button
            className="danger"
            onClick={() => {
              close();
              onDelete(c.id);
            }}
          >
            <TrashIcon size={16} />
            {t("delete")}
          </button>
        </div>
      )}
    </details>
  );
}

// ProjectChoice is the projects to move a conversation that is in none
// to, beside the menu: searched as typed. With linked, those a media is
// in, ticked, each click one linked or unlinked (a click at a time: the
// next waits for the last's answer).
export function ProjectChoice({
  id,
  label,
  anchor,
  projects,
  linked,
  onMove,
  onBack,
}: {
  // anchor: the item it opens from; the menu is placed by the window, so
  // a list that scrolls (the sidebar's) does not cut it
  anchor: DOMRect;
  id: string;
  label?: string;
  projects: Project[];
  linked?: string[];
  onMove: (project: string) => void | Promise<void>;
  // onBack: back to its item (ArrowLeft out of the search)
  onBack: () => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const busy = useRef(false);
  const pick = (project: string) => {
    if (busy.current) return;
    busy.current = true;
    void Promise.resolve(onMove(project)).finally(() => {
      busy.current = false;
    });
  };
  // the keys as the place's menu over the box (audit 14/12: only Tab
  // went through it): the arrows from the search through the projects and
  // round, Enter in the search the first found, ArrowLeft back to its item
  function keys(e: KeyboardEvent) {
    const items = Array.from(
      box.current?.querySelectorAll<HTMLElement>("input, .menu-list button") ??
        [],
    );
    const at = items.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1 }[e.key];
    const inSearch = e.target instanceof HTMLInputElement;
    if (to !== undefined) {
      e.preventDefault();
      // past the last drawn: the next page first, never round to the top
      if (to === items.length && end.grow()) return;
      items[(to + items.length) % items.length]?.focus();
    } else if (e.key === "ArrowLeft" && !inSearch) {
      e.preventDefault();
      onBack();
    } else if (e.key === "Enter" && inSearch && found.length) {
      e.preventDefault();
      pick(found[0].id);
    }
  }
  const live = choosable(projects, linked);
  const find = useCallback(
    (words: string, ask: Ask) =>
      pageOf(
        choosable(projects, linked).filter((p) => matches(p.name, words)),
        ask,
      ),
    [projects, linked],
  );
  const { rows: found = [], end } = usePages(find, query.trim());
  // other words, from the top
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (list.current) list.current.scrollTop = 0;
  }, [query]);
  // top: beside its item, raised when it would pass the window's bottom
  const box = useRef<HTMLDivElement>(null);
  const [top, setTop] = useState(anchor.top - 4);
  useLayoutEffect(() => {
    const h = box.current?.offsetHeight ?? 0;
    setTop(Math.max(8, Math.min(anchor.top - 4, window.innerHeight - 8 - h)));
  }, [anchor.top, found.length]);
  return (
    <div
      ref={box}
      id={id}
      className="menu submenu"
      role="group"
      aria-label={label ?? t("moveProject")}
      onKeyDown={keys}
      style={{
        top,
        ...(anchor.right + 4 + submenuWidth > window.innerWidth - 8
          ? { left: Math.max(8, anchor.left - 4 - submenuWidth) }
          : { left: anchor.right + 4 }),
      }}
    >
      {live.length === 0 ? (
        <p className="menu-note">{t("noProjectsYet")}</p>
      ) : (
        <>
          <label className="place-search">
            <SearchIcon size={14} />
            <input
              autoFocus
              type="search"
              aria-label={t("searchProjects")}
              placeholder={t("searchProjects")}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
          {found.length === 0 && (
            <p className="menu-note">{t("noProjectFound")}</p>
          )}
          <div className="menu-list" ref={list}>
            {found.map((p) => {
              const on = linked?.includes(p.id);
              return (
                <button
                  key={p.id}
                  type="button"
                  role={linked ? "menuitemcheckbox" : undefined}
                  aria-checked={linked ? on : undefined}
                  onClick={() => pick(p.id)}
                >
                  <FolderIcon size={16} />
                  <span className="menu-label">{p.name}</span>
                  {on && (
                    <span className="menu-check">
                      <CheckIcon size={16} />
                    </span>
                  )}
                </button>
              );
            })}
            <PageEnd {...end} />
          </div>
        </>
      )}
    </div>
  );
}

// choosable are the projects the menu offers: those not archived, and an
// archived one the media is in (linked), to take it out.
export function choosable(projects: Project[], linked?: string[]) {
  return projects.filter(
    (p) => !p.archived || (linked?.includes(p.id) ?? false),
  );
}

// toggled are the projects linked after a click on project: out if it was
// in, else in last; the others as they were (those the app does not list
// too: an archived one is never lost, audit 12/12).
export function toggled(linked: string[], project: string) {
  return linked.includes(project)
    ? linked.filter((p) => p !== project)
    : [...linked, project];
}

const submenuWidth = 240;
// gap: a menu from its button; edge: from the window's
const gap = 4;
const edge = 8;
const maxTitle = 120; // agent.MaxTitle, in bytes
const bytes = new TextEncoder();

function fitBytes(s: string, max: number): string {
  if (bytes.encode(s).length <= max) return s;
  let out = "";
  let n = 0;
  for (const ch of s) {
    const w = bytes.encode(ch).length;
    if (n + w > max) break;
    out += ch;
    n += w;
  }
  return out;
}

// TitleEdit is a conversation's title made a field where it shows (the
// sidebar's row, the bar above the chat): Enter or leaving it saves, Esc
// gives up; emptied, the title stays as it was.
export function TitleEdit({
  conversation: c,
  className,
  onDone,
  onError,
}: {
  conversation: Conversation;
  className?: string;
  // onDone: changed says whether the title was saved
  onDone: (changed: boolean) => void;
  onError: (why: string) => void;
}) {
  return (
    <TitleField
      value={c.title || ""}
      className={className}
      onSave={(title) =>
        api(`/v1/conversations/${enc(c.id)}`, "PATCH", { title })
      }
      onDone={onDone}
      onError={onError}
    />
  );
}

// TitleField is a title made a field where it shows, the app's one
// rename (a conversation, an artifact, a gallery's item): Enter or
// leaving it saves, Esc gives up; emptied or the same, nothing is saved.
// wraps: a title shown on more lines keeps them as a field (the
// gallery's side, 15/12): as tall as its text, nothing under it moves.
export function TitleField({
  value: initial,
  className,
  max = maxTitle,
  wraps = false,
  onSave,
  onDone,
  onError,
}: {
  value: string;
  className?: string;
  // max: the title's bytes at most
  max?: number;
  wraps?: boolean;
  onSave: (title: string) => Promise<unknown>;
  // onDone: changed says whether the title was saved
  onDone: (changed: boolean) => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const [value, setValue] = useState(initial);
  const field = useRef<HTMLInputElement & HTMLTextAreaElement>(null);
  const done = useRef(false); // Enter, then the blur it causes: once
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, []);
  // wrapping: as tall as its text, at each letter
  useLayoutEffect(() => {
    const el = field.current;
    if (!wraps || !el) return;
    el.style.height = "0";
    // its text and its edge (scrollHeight is the text and padding alone)
    el.style.height = `${el.scrollHeight + el.offsetHeight - el.clientHeight}px`;
  }, [wraps, value]);
  function finish(save: boolean) {
    if (done.current) return;
    done.current = true;
    const title = value.trim();
    if (!save || !title || title === initial) return onDone(false);
    onSave(title)
      .then(() => onDone(true))
      .catch((e) => {
        onError(message(e));
        onDone(false);
      });
  }
  const props = {
    ref: field,
    className: "title-edit " + (className ?? ""),
    "aria-label": t("rename"),
    value,
    onChange: (e: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      setValue(fitBytes(e.target.value.replace(/\s*\n\s*/g, " "), max)),
    onBlur: () => finish(true),
    onKeyDown: (e: KeyboardEvent) => {
      if (e.key === "Enter") {
        e.preventDefault();
        finish(true);
      }
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        finish(false);
      }
    },
  };
  return wraps ? <textarea rows={1} {...props} /> : <input {...props} />;
}
