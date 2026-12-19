// artifactActions.ts: what an artifact's menus offer, and how a rename
// finds the rows it changes (12/12)
import { mediaCategory } from "./category";
import type { Artifact } from "./types";

// ArtifactAction is a choice of an artifact's ⋯.
export type ArtifactAction =
  | "details"
  | "move"
  | "reference"
  | "chat"
  | "copy"
  | "open"
  | "folder"
  | "download"
  | "delete";

// artifactActions are an artifact's ⋯, in its order: its details first
// (its name: what is done most from a list; «Edit details», T3b), then where it is (into a project, a work
// made for none: 13/12), then the chats (a new one from it, the one
// it was made in), then its text copied (the page's ⋯, 13/12), then its
// file: opened by this computer's program, or
// brought down from a server; last, a Canvas's file deleted alone (what
// cannot be undone at the end: T3). A file gone has its name and its
// chat.
export function artifactActions(o: {
  details: boolean;
  move?: boolean;
  reference: boolean;
  chat?: boolean;
  copy?: boolean;
  open: boolean;
  missing: boolean;
  remove?: boolean;
}): ArtifactAction[] {
  const out: ArtifactAction[] = [];
  if (o.details) out.push("details");
  if (o.move && !o.missing) out.push("move");
  if (o.reference && !o.missing) out.push("reference");
  if (o.chat) out.push("chat");
  if (o.missing) return out;
  if (o.copy) out.push("copy");
  out.push(
    ...(o.open ? (["open", "folder"] as const) : (["download"] as const)),
  );
  if (o.remove) out.push("delete");
  return out;
}

// renamedWith says y is renamed with a, as the server renames them: the
// same artifact, the same file in another chat, or a media of the same
// content (a document only by its file: two of the same bytes are two).
export function renamedWith(a: Artifact, y: Artifact): boolean {
  if (y.id === a.id || y.path === a.path) return true;
  return (
    mediaCategory(a) && mediaCategory(y) && !!a.sha256 && y.sha256 === a.sha256
  );
}
