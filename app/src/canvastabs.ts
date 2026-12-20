// canvastabs.ts: a Canvas's tabs (T3; Antonio 19/12: an X beside each
// tab's ⋯, always shown; closing is not deleting): which are open, what
// follows one closed, what each says.
import { fileName, folder, tabsOf } from "./ArtifactTabs";
import { categoryOf } from "./category";
import { maxOpenTabs, type Artifact, type Open } from "./types";

// workTabs are the panel's tabs for a shown, of the chat's artifacts: its
// work's files, a document's work its documents. What it is edited as is
// its work's, never its file's (S, Antonio 19/12 night: a site's README or
// .gitignore are the site's, in its Canvas): document, a work of no page
// whose file shown is a document.
export function workTabs(
  chat: Artifact[],
  a: Artifact,
): { tabs: Artifact[]; document: boolean } {
  const files = tabsOf(chat, a);
  const document =
    a.kind === "markdown" && !files.some((x) => categoryOf(x) === "web");
  return {
    tabs: document ? files.filter((x) => x.kind === "markdown") : files,
    document,
  };
}

// openDocs are a Canvas's tabs: its work's documents but those closed,
// the one it shows always among them (a closed one opened again).
export function openDocs(
  docs: Artifact[],
  closed: ReadonlySet<string>,
  shown: string,
): Artifact[] {
  return docs.filter((d) => d.id === shown || !closed.has(d.id));
}

// afterClose is what follows the tab closing closed, of tabs (their IDs,
// in order) with active shown: the only one, the Canvas left; the one
// shown, its right neighbour, else its left; another, the one shown.
export function afterClose(
  tabs: string[],
  closing: string,
  active: string,
): { exit: true } | { show: string } {
  const left = tabs.filter((id) => id !== closing);
  if (!left.length) return { exit: true };
  if (closing !== active) return { show: active };
  const at = tabs.indexOf(closing);
  return { show: tabs[at + 1] ?? tabs[at - 1] };
}

// tabNames is what each tab says, by its ID: its title; two of one title
// (any case: one name on a disk that tells none) each with its folder's
// name after it.
export function tabNames(docs: Artifact[]): Map<string, string> {
  const count = new Map<string, number>();
  for (const d of docs) {
    const k = d.title.toLowerCase();
    count.set(k, (count.get(k) ?? 0) + 1);
  }
  return new Map(
    docs.map((d) => [
      d.id,
      (count.get(d.title.toLowerCase()) ?? 0) > 1
        ? `${d.title} · ${fileName(folder(d.path))}`
        : d.title,
    ]),
  );
}

// dropAt is the place a tab dragged from from lands at, the pointer at
// x, the tabs' middles mids (in order): before the first middle the
// pointer is left of, the dragged one's own left aside.
export function dropAt(mids: number[], from: number, x: number): number {
  let at = 0;
  mids.forEach((m, i) => {
    if (i !== from && x > m) at++;
  });
  return at;
}

// moveTab is ids with id at place to (bounded by the ends), the others
// in their order; id unknown, ids as they were.
export function moveTab(ids: string[], id: string, to: number): string[] {
  if (!ids.includes(id)) return ids;
  const rest = ids.filter((x) => x !== id);
  const at = Math.max(0, Math.min(to, rest.length));
  return [...rest.slice(0, at), id, ...rest.slice(at)];
}

// shownArtifact is what the side panel shows: the Canvas's own, else the
// tab explicitly shown, else the last work made at its main file.
export function shownArtifact(
  all: Artifact[],
  canvas: string,
  shown: string,
  lastMadeId?: string,
): Artifact | undefined {
  const lastMade = lastMadeId
    ? all.find((x) => x.id === lastMadeId)
    : undefined;
  return (
    (canvas ? all.find((x) => x.id === canvas) : undefined) ??
    all.find((x) => x.id === shown) ??
    (lastMade && tabsOf(all, lastMade)[0])
  );
}

// openFor is what is open beside a chat, told to the agent at each turn
// (serve.Open, S3): cur, of any kind, whether edited in the Canvas, and
// the other tabs of its work left open (a few); undefined for one no
// longer there (the server would refuse the run).
export function openFor(
  all: Artifact[],
  cur: Artifact,
  edited: boolean,
  closed: ReadonlySet<string>,
): Open | undefined {
  if (cur.state === "missing") return undefined;
  const tabs = openDocs(workTabs(all, cur).tabs, closed, cur.id)
    .map((d) => d.id)
    .filter((id) => id !== cur.id)
    .slice(0, maxOpenTabs);
  const open: Open = { artifact: cur.id };
  if (edited) open.canvas = true;
  if (tabs.length) open.tabs = tabs;
  return open;
}
