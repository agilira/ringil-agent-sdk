// ArtifactTabs.tsx: an artifact is a work, the folder an agent writes its
// files in (13/12, Antonio): its title and its menu are the work's, its
// files its tabs, by their names (renaming style.css would break the
// page). A work is text: a page, its CSS, its script, its SVG, documents;
// a picture is made, seen in the page, kept in the gallery. Many tabs
// narrow, then the row scrolls, the one shown always in sight.
import {
  useEffect,
  useRef,
  useState,
  type HTMLAttributes,
  type ReactNode,
} from "react";
import { CategoryIcon, categoryOf } from "./category";
import { XIcon } from "./icons";
import type { Artifact } from "./types";

// folder is the folder a path is in, on any system.
export const folder = (path: string) => path.replace(/[\\/][^\\/]*$/, "");

// fileName is a path's last part, on any system.
export const fileName = (path: string) => path.split(/[\\/]/).pop() ?? path;

// oneDocument: a's work is a document alone (a folder of one text): to
// a reader a document, called and renamed as its file (19/12, Antonio:
// a site is its work, a lone note its own name)
export const oneDocument = (a: Artifact) =>
  a.kind === "markdown" && (a.work?.files ?? 1) <= 1;

// named is what an artifact is called: its work's title, else its own
// (a work of one document, the document's: oneDocument).
export const named = (a: Artifact) =>
  oneDocument(a) ? a.title : (a.work?.title ?? a.title);

// byFile says whether a is renamed by its own file, alone in its work: a
// document, each its file (19/12, Antonio); a page's file never, its
// links name it (index.html, style.css): its work is renamed instead
export const byFile = (a: Artifact) => a.kind === "markdown";

// sameWork: y is a file of a's work (the server says which files are
// a work's: a file in css/ is the work's too, 16/12; a set's files have
// no folder in common, 18/12), by the work's ID, never its folder.
export const sameWork = (a: Artifact, y: Artifact) =>
  !!a.work && !!y.work && a.work.id === y.work.id;

// workName is how a file of a work is named: its path in the work's
// folder (css/style.css: two style.css told apart), else its name (a
// set's file, of no folder).
export function workName(a: Artifact): string {
  const dir = a.work?.dir;
  if (!dir || !a.path.startsWith(dir) || !/[\\/]/.test(a.path[dir.length]))
    return fileName(a.path);
  return a.path.slice(dir.length + 1).replace(/\\/g, "/");
}

// besides are the files before and after the one shown in its work, in
// its tabs' order, its main one first (14/12, Antonio: the arrows go
// through the work open; the chat's works are the panel's menu).
export function besides(
  chat: Artifact[],
  shown: Artifact,
): { prev?: Artifact; next?: Artifact } {
  const files = tabsOf(chat, shown);
  const at = files.findIndex((x) => x.id === shown.id);
  return { prev: files[at - 1], next: files[at + 1] };
}

// worksOf are a chat's cards, each work once (the first of its files):
// what the panel's arrows go through, and its button's badge counts
// (audit 14/12: it counted a work's files)
export function worksOf(cards: Artifact[]): Artifact[] {
  return cards.filter(
    (a, i) => !cards.slice(0, i).some((x) => x.id === a.id || sameWork(x, a)),
  );
}

// linked is the artifact a page's link names, among its chat's: the
// link from the page's folder (13/12: a site of pages, its links went
// nowhere in the preview); none, undefined.
export function linked(
  chat: Artifact[],
  page: Artifact,
  href: string,
): Artifact | undefined {
  const sep = page.path.includes("\\") ? "\\" : "/";
  let name: string;
  try {
    name = decodeURIComponent(href.replace(/[?#].*$/, ""));
  } catch {
    return undefined;
  }
  const parts = folder(page.path).split(/[\\/]/);
  for (const p of name.split("/")) {
    if (p === "..") parts.pop();
    else if (p && p !== ".") parts.push(p);
  }
  const path = parts.join(sep);
  return chat.find((a) => a.path === path);
}

// tabsOf are the files of the work shown, among its chat's: its main
// page first (the server's: index.html, else the one the others link to),
// the other pages, then the rest, the order its work keeps (tabs dragged)
// before all; of one rank, the one made first first
// (T3, Antonio 19/12: a new tab never opens on the left; renamed, a file
// keeps its place), else as the chat lists them; one of no work alone.
export function tabsOf(chat: Artifact[], shown: Artifact): Artifact[] {
  if (!shown.work) return [shown];
  const files = chat.filter((a) => a.id === shown.id || sameWork(shown, a));
  if (!files.some((a) => a.id === shown.id)) files.unshift(shown);
  const rank = (a: Artifact) =>
    a.path === shown.work?.main ? 0 : categoryOf(a) === "web" ? 1 : 2;
  // the order a person dragged them in first (T3), the others after
  const order = shown.work.order ?? [];
  const placed = (a: Artifact) => {
    const at = order.indexOf(a.path);
    return at < 0 ? order.length : at;
  };
  const made = (a: Artifact) => a.created ?? "";
  return files.sort(
    (x, y) =>
      placed(x) - placed(y) ||
      rank(x) - rank(y) ||
      made(x).localeCompare(made(y)),
  );
}

// Tab is a file of the work: its kind's icon and its name (13/12,
// Antonio: told apart from the work's title); the one shown marked; a
// Canvas's, its X after its ⋯, always (T3, Antonio 19/12).
export function Tab({
  a,
  active,
  onOpen,
  name,
  menu,
  onClose,
  closeLabel,
  drag,
}: {
  a: Artifact;
  active?: boolean;
  onOpen: () => void;
  // name: what it says, its file's name else (a Canvas's: its title)
  name?: string;
  // menu: its own ⋯, in it after its name (a Canvas's document shown)
  menu?: ReactNode;
  // onClose, closeLabel: its X, which closes it (never deletes it)
  onClose?: () => void;
  closeLabel?: string;
  // drag: its handlers when it can be dragged (a Canvas's: tabdrag.ts)
  drag?: HTMLAttributes<HTMLElement>;
}) {
  const icon = (
    <span
      className={"artifact-tab-icon kind-" + categoryOf(a)}
      aria-hidden="true"
    >
      <CategoryIcon category={categoryOf(a)} />
    </span>
  );
  return (
    <span className={"artifact-tab" + (active ? " active" : "")}>
      <button
        type="button"
        className="artifact-tab-title"
        aria-current={active ? "page" : undefined}
        onClick={onOpen}
        {...drag}
        data-tip={name}
        data-tip-cut={name ? "" : undefined}
      >
        {icon}
        <span className="artifact-file" data-cut={name ? "" : undefined}>
          {name ?? workName(a)}
        </span>
      </button>
      {menu}
      {onClose && (
        <button
          type="button"
          className="frame-button artifact-tab-close"
          aria-label={closeLabel}
          onClick={onClose}
        >
          <XIcon size={14} />
        </button>
      )}
    </span>
  );
}

// cutNames marks each tab's name cut short, faded at its end then (T3,
// Antonio 19/12: never "…", read as the ⋯ beside it).
function cutNames(row: Element) {
  for (const f of row.querySelectorAll<HTMLElement>(
    ".artifact-tab-title .artifact-file",
  ))
    f.classList.toggle("cut", f.scrollWidth > f.clientWidth + 1);
}

// TabStrip is the row of tabs: past its width it scrolls (the wheel
// too), a fade at a side with more; the one shown brought in sight.
export function TabStrip({
  shown,
  children,
}: {
  shown: string;
  children: ReactNode;
}) {
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ left: false, right: false });
  const measure = () => {
    const el = row.current;
    if (!el) return;
    setMore({
      left: el.scrollLeft > 1,
      right: el.scrollLeft + el.clientWidth < el.scrollWidth - 1,
    });
    cutNames(el);
  };
  // a name renamed, a tab added: its fade said again
  useEffect(() => {
    if (row.current) cutNames(row.current);
  });
  useEffect(() => {
    if (row.current) showActive(row.current);
    measure();
    const el = row.current;
    if (!el) return;
    const sized = new ResizeObserver(measure);
    sized.observe(el);
    return () => sized.disconnect();
  }, [shown]);
  return (
    <div
      ref={row}
      className={
        "artifact-tabs" +
        (more.left ? " more-left" : "") +
        (more.right ? " more-right" : "")
      }
      onScroll={measure}
      onWheel={(e) => {
        if (!e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
        e.currentTarget.scrollLeft += e.deltaY;
      }}
    >
      {children}
    </div>
  );
}

// showActive scrolls the row of tabs, alone, to its active tab: never
// the chat or the window around it (scrollIntoView moves every box it
// is in: 19/12, the chat beside a Canvas moved in the desktop's window)
function showActive(row: HTMLElement) {
  const tab = row.querySelector<HTMLElement>(".artifact-tab.active");
  if (!tab) return;
  const box = tab.getBoundingClientRect();
  const from = box.left - row.getBoundingClientRect().left + row.scrollLeft;
  const to = from + box.width;
  if (from < row.scrollLeft) row.scrollLeft = from;
  else if (to > row.scrollLeft + row.clientWidth)
    row.scrollLeft = to - row.clientWidth;
}
