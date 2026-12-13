// opened.ts: a file a person looked at, said to the server (12/12,
// Antonio): the gallery's and the artifacts' lists put the last opened
// first, as a drive's "opened by me". Looked at is shown whole, played,
// downloaded; passing by in a list is not. Opened with the computer's
// program the server knows itself.

import { api } from "./api";

// lastSeen is when a person last met a file: opened, else changed (made
// at the least), the later of the two, as the server sorts them.
// (As dates, never as text: the server trims a time's zeros.)
export const lastSeen = (f: { opened?: string; updated: string }) =>
  f.opened && Date.parse(f.opened) > Date.parse(f.updated)
    ? f.opened
    : f.updated;

// dateOf is the date a list's row says: the one it is sorted by.
export function dateOf(
  f: { opened?: string; created?: string; updated: string },
  order: string,
) {
  if (order === "opened") return lastSeen(f);
  if (order === "created") return f.created ?? f.updated;
  return f.updated;
}

// pending are the "looked at" not answered yet.
const pending = new Set<Promise<unknown>>();

// seen says the file at base (/v1/gallery/{id}, /v1/artifacts/{id}) was
// looked at now; its failure changes nothing on screen.
export function seen(base: string) {
  const p = api(base + "/viewed", "POST").catch(() => {});
  pending.add(p);
  void p.finally(() => pending.delete(p));
}

// seenSaid settles when every "looked at" asked is answered: a list read
// again after (audit 13/12: one closed at once read the old order).
export const seenSaid = () => Promise.all([...pending]).then(() => {});

// seenOnPlay says a media played was looked at: the one inside the place
// marked data-seen (its base). Media events do not bubble: caught on
// their way down, once for the page.
export function seenOnPlay(root: Document) {
  const played = (e: Event) => {
    const at = (e.target as Element | null)?.closest?.("[data-seen]");
    const base = at?.getAttribute("data-seen");
    if (base) seen(base);
  };
  root.addEventListener("play", played, true);
  return () => root.removeEventListener("play", played, true);
}
