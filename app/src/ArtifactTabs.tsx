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
  type PointerEvent,
  type ReactNode,
} from "react";
import { CategoryIcon, categoryOf } from "./category";
import { ChevronLeftIcon, ChevronRightIcon, XIcon } from "./icons";
import { useI18n } from "./i18n";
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

// newPage is the last web page the agent made that nobody looked at yet,
// nor any other of its work: what a chat shows as it is opened.
export function newPage(chat: Artifact[]): Artifact | undefined {
  return chat
    .filter(
      (a) =>
        (a.by === "agent" || a.by === "worker") &&
        a.state !== "missing" &&
        categoryOf(a) === "web" &&
        !tabsOf(chat, a).some((x) => x.opened),
    )
    .sort((x, y) => (y.created ?? "").localeCompare(x.created ?? ""))[0];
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
// Antonio: told apart from the work's title); the one shown marked; the
// panel's, its X after its ⋯, always (T3, Antonio 19/12).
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
  // menu: its own ⋯, in it after its name (the panel's)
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
// too), a fade at a side with more, and after it two arrows side by
// side, as wide as one icon (P1, 20/12, Antonio: as VS Code's; one at
// each side went unseen), the one of a side with nothing more off, one
// tab more each click; the one shown brought in sight.
export function TabStrip({
  shown,
  children,
}: {
  shown: string;
  children: ReactNode;
}) {
  const { t } = useI18n();
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ left: false, right: false });
  // slide: the row moved by an arrow, frame by frame (ours: WebKitGTK's
  // smooth scroll may jump; 20/12, Antonio: never in jerks)
  const slide = useRef<Slide | null>(null);
  const measureEdges = () => {
    const el = row.current;
    if (!el) return;
    const left = el.scrollLeft > 1;
    const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 1;
    setMore((m) =>
      m.left === left && m.right === right ? m : { left, right },
    );
  };
  const measureAll = () => {
    const el = row.current;
    if (!el) return;
    measureEdges();
    cutNames(el);
  };
  const stop = () => {
    const s = slide.current;
    if (!s) return;
    cancelAnimationFrame(s.frame);
    clearTimeout(s.hold);
    slide.current = null;
  };
  useEffect(() => stop, []);
  // frame: the row a frame further; taken by anything else (the
  // person's wheel or swipe, the shown tab brought in, a drag), the
  // slide is theirs and stops
  const frame = (now: number) => {
    const el = row.current;
    const s = slide.current;
    if (!el || !s) return;
    if (Math.abs(el.scrollLeft - s.set) > 1.5) return stop();
    const max = el.scrollWidth - el.clientWidth;
    const x = s.held
      ? heldAt(s.set, s.dir, Math.min(100, Math.max(0, now - s.last)), max)
      : slideAt(s.from, s.to, now - s.start);
    el.scrollLeft = x;
    s.set = el.scrollLeft;
    s.last = now;
    const atEnd = x <= 0 || x >= max;
    const done = s.held ? atEnd : now - s.start >= slideFor;
    // at an end, during hold, or after a released click: clean up even if
    // the button becomes disabled and swallows pointerup
    if (done && (s.held || !s.pressed || atEnd)) return stop();
    if (done) return void (s.frame = 0);
    s.frame = requestAnimationFrame(frame);
  };
  // step: one tab more that way, slid to; clicked again on the way, on
  // from where it was going, never back to the tab it was bringing in
  const step = (dir: 1 | -1, keepForHold = false) => {
    const el = row.current;
    if (!el) return;
    const left = el.getBoundingClientRect().left - el.scrollLeft;
    const tabs = Array.from(
      el.querySelectorAll<HTMLElement>(":scope > .artifact-tab"),
      (x) => {
        const r = x.getBoundingClientRect();
        return { from: r.left - left, to: r.right - left };
      },
    );
    const max = el.scrollWidth - el.clientWidth;
    const going = slide.current && !slide.current.held ? slide.current : null;
    const to = stepTo(
      tabs,
      going?.to ?? el.scrollLeft,
      el.clientWidth,
      max,
      dir,
      clear,
    );
    stop();
    const reduced = still();
    // less movement asked: there at once (held, it still goes on: the
    // person moves it, audit 20/12; an instant click never leaves slide set)
    const at = reduced ? to : el.scrollLeft;
    el.scrollLeft = at;
    if (!slides(reduced, keepForHold, to, max)) return;
    const now = performance.now();
    slide.current = {
      dir,
      from: at,
      to,
      start: now,
      last: now,
      set: el.scrollLeft,
      held: false,
      pressed: false,
      frame: reduced ? 0 : requestAnimationFrame(frame),
      hold: 0,
    };
  };
  // press: a tab slid to at once; held, the row goes on, smoothly,
  // until it is let go or at its end
  const press = (dir: 1 | -1, e: PointerEvent<HTMLButtonElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    step(dir, true);
    const s = slide.current;
    if (!s) return;
    s.pressed = true;
    s.hold = window.setTimeout(() => {
      const now = slide.current;
      if (!now) return;
      now.held = true;
      now.last = performance.now();
      if (!now.frame) now.frame = requestAnimationFrame(frame);
    }, holdAfter);
  };
  // release: let go; a held row stops where it is, a click's slide
  // goes on to its tab (over already: done)
  const release = () => {
    const s = slide.current;
    if (!s) return;
    clearTimeout(s.hold);
    s.pressed = false;
    if (s.held || !s.frame) stop();
  };
  // a name renamed, a tab added or removed: arrows, fade and cut names
  // updated even when shown and container width are unchanged
  useEffect(() => {
    measureAll();
  });
  useEffect(() => {
    if (row.current) showActive(row.current);
    measureAll();
    const el = row.current;
    if (!el) return;
    const sized = new ResizeObserver(measureAll);
    sized.observe(el);
    return () => sized.disconnect();
  }, [shown]);
  // arrow: a side's, off with nothing more there; the keyboard goes by
  // the tabs themselves (a tab focused is scrolled to), so never a stop
  // (a click with no pointer, a screen reader's: one tab)
  const arrow = (dir: 1 | -1) => (
    <button
      type="button"
      tabIndex={-1}
      className="tab-arrow"
      aria-label={t(dir < 0 ? "tabsLeft" : "tabsRight")}
      disabled={dir < 0 ? !more.left : !more.right}
      onPointerDown={(e) => press(dir, e)}
      onPointerUp={release}
      onPointerCancel={release}
      onLostPointerCapture={release}
      onClick={(e) => e.detail === 0 && step(dir)}
    >
      {dir < 0 ? <ChevronLeftIcon size={12} /> : <ChevronRightIcon size={12} />}
    </button>
  );
  return (
    <div className="tab-strip">
      <div
        ref={row}
        className={
          "artifact-tabs" +
          (more.left ? " more-left" : "") +
          (more.right ? " more-right" : "")
        }
        onScroll={measureEdges}
        onWheel={(e) => {
          stop(); // the person scrolls: the row is theirs
          if (!e.deltaY || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
          e.currentTarget.scrollLeft += e.deltaY;
        }}
      >
        {children}
      </div>
      {(more.left || more.right) && (
        // never the focus, an arrow or the room of one off: at the row's
        // end it would leave it on nothing (audit 20/12)
        <span className="tab-arrows" onMouseDown={(e) => e.preventDefault()}>
          {arrow(-1)}
          {arrow(1)}
        </span>
      )}
    </div>
  );
}

// Slide is the row moved by an arrow: its way (dir), a click's slide
// from where to where since when, or held (on until let go), its arrow
// pressed; where it was set last and when, its frame (0: none going)
// and its timer to be held.
type Slide = {
  dir: 1 | -1;
  from: number;
  to: number;
  start: number;
  last: number;
  set: number;
  held: boolean;
  pressed: boolean;
  frame: number;
  hold: number;
};

// slides says whether a step leaves the row sliding: always, as it
// moves; there at once (less movement asked), only if pressed, to be
// held, and not at an end (an instant click never leaves a slide set,
// nor a press with nowhere to go; 20/12 night, a step to an end that
// never moved: the end is still slid to).
export function slides(
  reduced: boolean,
  pressed: boolean,
  to: number,
  max: number,
): boolean {
  return !reduced || (pressed && to > 0 && to < max);
}

// slideFor is how long a click's slide takes (ms); holdAfter how long a
// press is before it is held; heldSpeed how fast a held row goes (px/s:
// about three tabs a second, read as they pass).
export const slideFor = 220;
const holdAfter = 300;
const heldSpeed = 480;

// slideAt is where a click's slide from a to b is after ms: fast at
// first, slowing to its place (ease out), there at slideFor.
export function slideAt(a: number, b: number, ms: number): number {
  const t = Math.min(1, Math.max(0, ms / slideFor));
  return a + (b - a) * (1 - (1 - t) ** 3);
}

// heldAt is where a held row is ms after x, its way dir, never past its
// ends (0, max).
export function heldAt(x: number, dir: 1 | -1, ms: number, max: number) {
  return Math.min(
    max,
    Math.max(0, x + (dir * heldSpeed * Math.max(0, ms)) / 1000),
  );
}

// still: the person asked for less movement
const still = () =>
  typeof matchMedia === "function" &&
  matchMedia("(prefers-reduced-motion: reduce)").matches;

// clear is how far in from a side with more a tab is seen whole: past
// its fade, as style.css draws it.
const clear = 24;

// stepTo is where an arrow scrolls the row: the first tab cut by its
// edge that way (one only under the fade is seen: a click on it moved
// the row a few pixels, nothing to the eye: 20/12) comes in whole, clear of it (its start first, then
// its end, if it is wider than the clear room); none left but a few
// pixels, the row's end. tabs are by their place in the row, at its scroll, width what is
// seen of it, max its farthest scroll, fade how far in from a side a
// tab is seen whole.
export function stepTo(
  tabs: { from: number; to: number }[],
  at: number,
  width: number,
  max: number,
  dir: 1 | -1,
  fade: number,
): number {
  const room = width - 2 * fade;
  const clamp = (x: number) => Math.min(max, Math.max(0, x));
  if (dir > 0) {
    const tab = tabs.find((x) => x.to > at + width + 1);
    if (!tab) return max;
    const end = tab.to - width + fade;
    const start = tab.from - fade;
    return clamp(tab.to - tab.from > room && start > at + 1 ? start : end);
  }
  const tab = [...tabs].reverse().find((x) => x.from < at - 1);
  if (!tab) return 0;
  const start = tab.from - fade;
  const end = tab.to - width + fade;
  return clamp(tab.to - tab.from > room && end < at - 1 ? end : start);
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
