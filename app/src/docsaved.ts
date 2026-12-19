// docsaved.ts: the documents' saves, the app's
//
// A page saves its writing a moment after the person stops (docsync.ts);
// the chat sends a message at once. Before it goes, every page's writing
// is saved (F0, 18/12: the agent read the file without the last words).
// A page closed with writing it could not save (its tab left, offline)
// keeps trying by itself; the warning stays until it goes through, and
// the page opened again takes that writing back.

import { useSyncExternalStore } from "react";
import type { Left, Sync } from "./docsync";

// open: the pages shown, with their document; left: the pages closed
// with writing not saved, by document; failing: the documents whose last
// save failed
const open = new Map<Sync, string>();
const left = new Map<string, Sync>();
const failing = new Set<string>();
// moves: the open pages' documents renamed (old ID: new), till they
// close; handed: what each left for the page at its new ID
const moves = new Map<string, string>();
const handed = new Map<string, Promise<Left>>();
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((l) => l());

// opened: a page's sync, for the chat to save before it sends; the
// function given back is its closing.
export function opened(
  id: string,
  s: Sync,
  adopting?: Promise<unknown>,
): () => void {
  open.set(s, id);
  tell();
  return () => {
    open.delete(s);
    const to = moves.get(id);
    if (to !== undefined) {
      moves.delete(id);
      handed.set(to, s.hand());
      tell();
      return;
    }
    // left at once, before its last save: a page opened again at once
    // takes it (adopt waits for that save)
    left.set(id, s);
    tell();
    void Promise.allSettled([s.close(), adopting]).then(() => {
      if (!s.unsaved() && left.get(id) === s) left.delete(id);
    });
  };
}

// leftOf: whether a page closed before may still have the document's
// writing to save (adopt then takes it, or finds it saved meanwhile).
export const leftOf = (id: string) => left.has(id) || handed.has(id);

// follow: documents renamed or moved (moved: each new ID by its old):
// the open pages of each hand what they have to the page at its new ID
// as they close, the old file never saved again.
export function follow(moved: Record<string, string>) {
  const shown = new Set(open.values());
  for (const [from, to] of Object.entries(moved))
    if (shown.has(from)) moves.set(from, to);
}

// adopt: what a page closed before left of the document's, taken back
// (that page tries no more); null, nothing.
export async function adopt(id: string): Promise<Left | null> {
  const h = handed.get(id);
  if (h) {
    handed.delete(id);
    return h;
  }
  const s = left.get(id);
  if (!s) return null;
  left.delete(id);
  return s.adopt();
}

// said: a document's save failed (e) or went through (null).
export function said(id: string, e: unknown | null) {
  const was = failing.has(id);
  if (e === null) {
    failing.delete(id);
    const s = left.get(id);
    if (s && !s.unsaved()) left.delete(id);
  } else failing.add(id);
  if (was !== failing.has(id)) tell();
}

// saved: every page's writing saved, at most within ms (a server not
// answering never holds the chat). One not answered in time is said as
// a failed save (audit 18/12: the message went with no warning); the
// save going through later takes the warning away.
export async function saved(ms = 3000): Promise<void> {
  const pages = [...open, ...[...left].map(([id, s]) => [s, id] as const)];
  const all = Promise.all([
    ...[...open.keys()].map((s) => s.flush()),
    ...[...left.values()].map((s) => s.flush()),
  ]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const late = await Promise.race([
    all.then(() => false),
    new Promise<boolean>((r) => (timer = setTimeout(() => r(true), ms))),
  ]);
  clearTimeout(timer);
  if (late)
    for (const [s, id] of pages)
      if (s.unsaved()) said(id, new Error("not answered"));
}

// useUnsaved: whether some document's writing is not saved: said on the
// page shown, whichever it is (a tab left may be the one); with none
// shown (the Canvas closed), by the chat (audit 18/12: said nowhere).
export function useUnsaved(where: "page" | "chat"): boolean {
  const now = where === "page" ? onPage : onChat;
  return useSyncExternalStore(subscribe, now, now);
}
const onPage = () => failing.size > 0;
const onChat = () => failing.size > 0 && open.size === 0;
function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}
