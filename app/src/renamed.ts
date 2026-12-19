// renamed.ts: an artifact renamed, its file with it (T2; Antonio 18/12:
// a title changed renames the file), and the tabs open following it

import { api, enc } from "./api";
import { saved } from "./docsaved";
import type { Artifact } from "./types";

// renameArtifact gives a title: its work's (its folder renamed with it),
// or, of no work, its file's. The documents being written are saved
// first: a file renamed has a new ID, and what was still to save would
// go to one gone.
export async function renameArtifact(a: Artifact, title: string) {
  await saved();
  return api<Artifact>(`/v1/artifacts/${enc(a.id)}`, "PATCH", { title });
}

// followed is id, an open tab's, once a rename or a move moved files
// (moved: each new ID by its old): its new ID, else itself.
export function followed(
  id: string,
  moved: Record<string, string> | undefined,
) {
  return (id && moved?.[id]) || id;
}
