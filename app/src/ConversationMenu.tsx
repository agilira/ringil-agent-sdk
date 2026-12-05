import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api, enc, message } from "./api";
import type { Conversation, Project } from "./types";
import { useI18n } from "./i18n";
import {
  ChevronRightIcon,
  FolderIcon,
  PenLineIcon,
  PinIcon,
  TrashIcon,
} from "./icons";

// ConversationMenu is a conversation's menu, the same in the sidebar's row
// and in the bar above the chat (05/12): Rename (the title becomes a field
// where it is), Move to a project (a menu beside it, searched), Pin, and
// Delete in red; an icon before each word. at: where it opens, under the
// "…" at the row's end, or from the title's chevron.
export function ConversationMenu({
  conversation: c,
  projects,
  summary,
  label,
  at = "end",
  onRename,
  onDelete,
  onChanged,
  onError,
}: {
  conversation: Conversation;
  projects: Project[];
  summary: ReactNode;
  // label names a summary without words (an icon); one with words is
  // named by them.
  label?: string;
  at?: "end" | "chevron";
  onRename: () => void;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const details = useRef<HTMLDetailsElement>(null);
  const moveButton = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [moving, setMoving] = useState(false);
  const subId = useId();
  // flip: no room where it opens (the window's right, or under a short title
  // its left), so it opens the other way
  const [flip, setFlip] = useState(false);
  useLayoutEffect(() => {
    if (!open) return setFlip(false);
    const r = details.current
      ?.querySelector<HTMLElement>(":scope > .menu")
      ?.getBoundingClientRect();
    if (r && (r.right > window.innerWidth - 8 || r.left < 8)) setFlip(true);
  }, [open]);
  // the side menu is placed by the window: a scroll or a resize outside
  // it would leave it behind, so it closes (its own list scrolls freely)
  useEffect(() => {
    if (!moving) return;
    const away = (e: Event) => {
      const t = e.target;
      if (
        t instanceof Node &&
        details.current?.querySelector(".submenu")?.contains(t)
      )
        return;
      setMoving(false);
    };
    window.addEventListener("scroll", away, true);
    window.addEventListener("resize", away);
    return () => {
      window.removeEventListener("scroll", away, true);
      window.removeEventListener("resize", away);
    };
  }, [moving]);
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
      className={
        "conversation-menu" +
        (at === "chevron" ? " at-chevron" : "") +
        (flip ? " flip" : "")
      }
      onToggle={(e) => {
        const now = e.currentTarget.open;
        setOpen(now);
        if (!now) setMoving(false);
      }}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || !e.currentTarget.open) return;
        e.stopPropagation(); // the menu's Escape, not the page's
        if (moving) {
          // the projects' menu first, then the menu
          setMoving(false);
          moveButton.current?.focus();
          return;
        }
        close();
        e.currentTarget.querySelector("summary")?.focus();
      }}
    >
      <summary aria-label={label} title={label}>
        {summary}
      </summary>
      {open && (
        <div className="menu">
          <button
            onClick={() => {
              close();
              onRename();
            }}
          >
            <PenLineIcon size={16} />
            {t("rename")}
          </button>
          {c.project ? (
            // in a project, the way out of it: then it is a chat as any,
            // to move where the person wants (05/12)
            <button onClick={() => patch({ project: "" })}>
              <FolderIcon size={16} />
              {t("removeFromProject")}
            </button>
          ) : (
            <div className="menu-sub">
              <button
                ref={moveButton}
                aria-expanded={moving}
                aria-controls={moving ? subId : undefined}
                onClick={() => setMoving((m) => !m)}
                onKeyDown={(e) => {
                  if (e.key === "ArrowRight") {
                    e.preventDefault();
                    setMoving(true);
                  }
                }}
              >
                <FolderIcon size={16} />
                {t("moveProject")}
                <ChevronRightIcon size={14} />
              </button>
              {moving && moveButton.current && (
                <ProjectChoice
                  id={subId}
                  anchor={moveButton.current.getBoundingClientRect()}
                  projects={projects}
                  onMove={(project) => patch({ project })}
                />
              )}
            </div>
          )}
          <button onClick={() => patch({ pinned: !c.pinned })}>
            <PinIcon size={16} />
            {t(c.pinned ? "unpin" : "pin")}
          </button>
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
// to, beside the menu: searched as typed.
function ProjectChoice({
  id,
  anchor,
  projects,
  onMove,
}: {
  // anchor: the item it opens from; the menu is placed by the window, so
  // a list that scrolls (the sidebar's) does not cut it
  anchor: DOMRect;
  id: string;
  projects: Project[];
  onMove: (project: string) => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const live = projects.filter((p) => !p.archived);
  const q = query.trim().toLowerCase();
  const found = live.filter((p) => p.name.toLowerCase().includes(q));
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
      aria-label={t("moveProject")}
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
          <input
            autoFocus
            type="search"
            aria-label={t("searchProjects")}
            placeholder={t("searchProjects")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          {found.length === 0 && (
            <p className="menu-note">{t("noProjectFound")}</p>
          )}
          <div className="menu-list">
            {found.map((p) => (
              <button key={p.id} onClick={() => onMove(p.id)}>
                <FolderIcon size={16} />
                <span className="menu-label">{p.name}</span>
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

const submenuWidth = 240;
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
  const { t } = useI18n();
  const [value, setValue] = useState(c.title || "");
  const field = useRef<HTMLInputElement>(null);
  const done = useRef(false); // Enter, then the blur it causes: once
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, []);
  function finish(save: boolean) {
    if (done.current) return;
    done.current = true;
    const title = value.trim();
    if (!save || !title || title === c.title) return onDone(false);
    api(`/v1/conversations/${enc(c.id)}`, "PATCH", { title })
      .then(() => onDone(true))
      .catch((e) => {
        onError(message(e));
        onDone(false);
      });
  }
  return (
    <input
      ref={field}
      className={"title-edit " + (className ?? "")}
      aria-label={t("rename")}
      value={value}
      onChange={(e) => setValue(fitBytes(e.target.value, maxTitle))}
      onBlur={() => finish(true)}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          finish(true);
        }
        if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          finish(false);
        }
      }}
    />
  );
}
