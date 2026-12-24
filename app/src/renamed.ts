// renamed.ts: an artifact renamed, its file with it (T2; Antonio 18/12:
// a title changed renames the file), and the tabs open following it

import { api, enc } from "./api";
import { follow, saved } from "./docsaved";
import type { Artifact } from "./types";

// renameArtifact gives a title: its work's (its folder renamed with it),
// or, of no work or file alone (a Canvas's tab), its file's. The
// documents being written are saved first: a file renamed has a new ID,
// and what was still to save would go to one gone.
// renamedAs: each file's new ID by its old, its renames' in this page:
// a page on its new ID is the same page, never one opened (19/12: the
// Canvas took the focus to its tab as for a document opened, and the
// chat beside it moved in the desktop's window)
const renamedAs = new Map<string, string>();

// renamedFrom: to is from renamed (renameArtifact).
export const renamedFrom = (from: string, to: string) =>
  renamedAs.get(from) === to;

export async function renameArtifact(a: Artifact, title: string, file = false) {
  await saved();
  const y = await api<Artifact>(
    `/v1/artifacts/${enc(a.id)}${file ? "?only=file" : ""}`,
    "PATCH",
    { title },
  );
  movedFiles(y.moved ?? {});
  return y;
}

// movedFiles: files renamed or moved, by the person or by a chat (each new
// ID by its old): their pages open hand what is written meanwhile to them.
export function movedFiles(moved: Record<string, string>) {
  follow(moved);
  for (const [from, to] of Object.entries(moved)) renamedAs.set(from, to);
}

// deleteFile is the path that deletes a's file alone (a Canvas's tab),
// its work kept with its others.
export const deleteFile = (a: Artifact) =>
  `/v1/artifacts/${enc(a.id)}?only=file`;

// followed is id, an open tab's, once a rename or a move moved files
// (moved: each new ID by its old): its new ID, else itself.
export function followed(
  id: string,
  moved: Record<string, string> | undefined,
) {
  return (id && moved?.[id]) || id;
}
