// chatmove.ts: a chat moved into a project or a workspace, its works with
// it (16/12, Antonio: a chat moved takes what it made)

import { api, enc } from "./api";
import type { Key } from "./i18n";
import type { Artifact } from "./types";

// KeptWork is a work that stayed where it was, and why (the server's
// words: a folder of its name there, another chat working in it, a
// project with no folder, a move that failed).
export type KeptWork = {
  title: string;
  folder: string;
  reason: "exists" | "busy" | "no_folder" | "failed";
};

// ChatMoved is what the move did: the works gone with the chat, those
// kept, each moved file's new ID by its old one.
export type ChatMoved = {
  project: string;
  moved: { title: string; folder: string }[];
  kept: KeptWork[];
  ids: Record<string, string>;
};

// moveChat moves the chat id into project, its works with it.
export function moveChat(id: string, project: string) {
  return api<ChatMoved>(`/v1/conversations/${enc(id)}/move`, "POST", {
    project,
  });
}

const why: Record<KeptWork["reason"], Key> = {
  exists: "keptExists",
  busy: "keptBusy",
  no_folder: "keptNoFolder",
  failed: "keptFailed",
};

// keptSaid says each work that stayed, by its title and why, one after
// the other; "" when all went.
export function keptSaid(kept: KeptWork[], t: (k: Key) => string) {
  return kept
    .map((k) => t(why[k.reason] ?? "keptFailed").replace("{title}", k.title))
    .join(" ");
}

// movedTo is the artifact of list that was at the place of was before
// its work moved (its ID is its place's: a new one), "" for none.
export function movedTo(list: Artifact[], was: Artifact | undefined) {
  if (!was) return "";
  return list.find((a) => a.before?.includes(was.path))?.id ?? "";
}

// movedIDs are the new IDs, by their old ones, of the artifacts was that
// list has at another place.
export function movedIDs(was: Artifact[], list: Artifact[]) {
  const now = new Set(list.map((a) => a.id));
  const ids: Record<string, string> = {};
  for (const a of was) {
    const to = now.has(a.id) ? "" : movedTo(list, a);
    if (to) ids[a.id] = to;
  }
  return ids;
}

// copyIn is the ID of the copy of the file sent at path that list has, still
// there: opened again, the file sent shows as it was changed (31/12, Antonio);
// "" for none.
export const copyIn = (list: Artifact[], path: string) =>
  list.find((a) => a.copy_of === path && a.state !== "missing")?.id ?? "";

// copyChanged is the ID of the copy of the file sent at path that list has
// new, or changed since was: it takes that file's place in the panel
// (29/12, Antonio); "" for none.
export function copyChanged(was: Artifact[], list: Artifact[], path: string) {
  const copy = list.find((a) => a.copy_of === path);
  const before = was.find((a) => a.id === copy?.id);
  return copy && copy.updated !== before?.updated ? copy.id : "";
}
