// place.ts: where the page is and what is being written in it, kept so that
// a page that falls (the window opens it again, desktop_recover.go) or is
// reloaded comes back as it was. In the tab's own storage: two tabs never
// take each other's. The window is one, and its browser or the whole program
// may start again under it: there in the storage that stays, emptied as
// Ringil starts.

import type { Cite } from "./cites";
import { newKept, pendingName, type Kept, type Pending } from "./Attach";
import type { Picked } from "./Composer";
import { extension } from "./category";
import { inWindow, sayPlace, started } from "./desktop";
import { api, enc } from "./api";
import { places, type PdfPlace } from "./pdf";
import type { Artifact, Message, Run } from "./types";

// KeptFile is an attachment that comes back: a link, a path of this
// computer, or what is on the server already (there, its path in the
// uploads). A file the page alone had is gone with it.
type KeptFile =
  | { kind: "link"; url: string }
  | {
      kind: "local";
      path: string;
      name: string;
      folder: boolean;
      bytes?: number;
      there?: { path: string; folder?: boolean };
      // named: a message going took it: never deleted from the server
      named?: boolean;
    };

// Writing is a chat as it is left: its message, and its panel.
export interface Writing {
  conversation: string; // "" a new chat
  // project, mode, memoryOff: a new chat's, made with its first message
  project: string;
  mode: string;
  memoryOff: boolean;
  draft: string;
  mentions: Picked[];
  cites: Cite[];
  work: string;
  files: KeptFile[];
  lost: string[]; // the names of those that cannot come back
  batch: string;
  taken: string[];
  side: boolean;
  canvas: string;
  file: string; // the one open in the panel
  sent: Artifact | null; // the one sent with a message, of no list
  posting?: Posting;
}

// Posting is a message on its way to the server as the page fell, and when it
// went: the computer's time is the server's.
export type Posting = { conversation: string; since: number };

const name = "ringil.writing";
const box = () => (inWindow ? localStorage : sessionStorage);

// keepWriting keeps it; one too large for the storage is not kept.
export function keepWriting(w: Writing) {
  try {
    box().setItem(name, JSON.stringify(w));
  } catch {
    dropWriting();
  }
}

export function dropWriting() {
  try {
    box().removeItem(name);
  } catch {
    // no storage: nothing was kept
  }
}

// kept is what the storage has, whole, or nothing: the page opens anyway.
function kept(): Writing | undefined {
  try {
    const raw = JSON.parse(box().getItem(name) ?? "null") as unknown;
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return undefined;
    const w = raw as Record<string, unknown>;
    const strs = [
      w.conversation,
      w.project,
      w.mode,
      w.draft,
      w.work,
      w.batch,
      w.canvas,
      w.file,
    ].every((s) => typeof s === "string");
    const bools =
      typeof w.memoryOff === "boolean" && typeof w.side === "boolean";
    const mentions =
      Array.isArray(w.mentions) &&
      w.mentions.every(
        (m) =>
          m &&
          typeof m === "object" &&
          typeof (m as Record<string, unknown>).text === "string",
      );
    const cites =
      Array.isArray(w.cites) &&
      w.cites.every((c) => c != null && typeof c === "object");
    const files =
      Array.isArray(w.files) &&
      w.files.every((f) => {
        if (!f || typeof f !== "object") return false;
        const x = f as Record<string, unknown>;
        if (x.kind === "link") return typeof x.url === "string";
        if (x.kind === "local")
          return (
            typeof x.path === "string" &&
            typeof x.name === "string" &&
            typeof x.folder === "boolean"
          );
        return false;
      });
    const lost =
      Array.isArray(w.lost) && w.lost.every((s) => typeof s === "string");
    const taken =
      Array.isArray(w.taken) && w.taken.every((s) => typeof s === "string");
    const sent =
      w.sent === null ||
      (typeof w.sent === "object" &&
        typeof (w.sent as Record<string, unknown>).id === "string" &&
        typeof (w.sent as Record<string, unknown>).kind === "string" &&
        typeof (w.sent as Record<string, unknown>).path === "string");
    const posting =
      w.posting === undefined ||
      (w.posting != null &&
        typeof w.posting === "object" &&
        typeof (w.posting as Record<string, unknown>).conversation ===
          "string" &&
        Number.isFinite((w.posting as Record<string, unknown>).since));
    const whole =
      strs &&
      bools &&
      mentions &&
      cites &&
      files &&
      lost &&
      taken &&
      sent &&
      posting;
    return whole ? (raw as Writing) : undefined;
  } catch {
    return undefined;
  }
}

// landed asks, before the app opens, whether the message that was on its way
// as the page fell got there: it is then the chat's, and not to be written
// (and sent) again. Not answered in time, it comes back as it was written.
export async function landed() {
  const w = started ? undefined : kept();
  if (!w?.posting) return;
  const { conversation: id, since } = w.posting;
  const soon = AbortSignal.timeout(5000);
  let there = false;
  try {
    // none was going in that chat before it
    there = (await api<Run[]>("/v1/runs", "GET", undefined, soon)).some(
      (r) => r.conversation === id && ["running", "waiting"].includes(r.state),
    );
    // the person's last message may be many steps before the answer's end
    for (let from = Infinity, most = 50; !there && from > 0 && most--;) {
      const page = await api<{ messages?: Message[]; from: number }>(
        `/v1/conversations/${enc(id)}/messages${from < Infinity ? `?from=${Math.max(0, from - 200)}&limit=${Math.min(200, from)}` : ""}`,
        "GET",
        undefined,
        soon,
      );
      const last = (page.messages ?? [])
        .filter((m) => m.role === "user" && !m.notice)
        .at(-1);
      if (last) {
        there = Date.parse(last.at ?? "") >= since;
        break;
      }
      from = page.from;
    }
  } catch {
    // no such chat yet, or no answer
  }
  const { posting: _, ...left } = w;
  if (!there) return keepWriting(left);
  keepWriting({
    ...left,
    conversation: id,
    draft: "",
    mentions: [],
    cites: [],
    work: "",
    files: [],
    lost: [],
    batch: "",
    taken: [],
  });
  if (!w.conversation)
    history.replaceState(
      history.state,
      "",
      "/chat/" + enc(id) + location.search, // ?file=closed is read after
    );
}

// The place in the PDF looked at last, kept as the rest.
const pdfName = "ringil.pdf";
let pdfTimer: ReturnType<typeof setTimeout> | undefined;
export function keepPdf(id: string, place: PdfPlace) {
  places.set(id, place);
  clearTimeout(pdfTimer);
  pdfTimer = setTimeout(() => {
    try {
      box().setItem(pdfName, JSON.stringify([id, place]));
    } catch {
      // no storage: it opens at its start
    }
  }, 300);
}
function pdfBack() {
  try {
    if (started) {
      box().removeItem(pdfName);
      return;
    }
    const parsed: unknown = JSON.parse(box().getItem(pdfName) ?? "[]");
    if (!Array.isArray(parsed)) return;
    const [id, place] = parsed;
    if (
      typeof id === "string" &&
      id !== "" &&
      place != null &&
      typeof place === "object" &&
      Number.isInteger((place as PdfPlace).page) &&
      (place as PdfPlace).page >= 0 &&
      Number.isFinite((place as PdfPlace).part)
    )
      places.set(id, place as PdfPlace);
  } catch {
    // as above
  }
}

// cameBack is what the page being loaded had of this chat. fell: the
// window says its file made it fall twice (?file=closed), and it comes
// back with its panel closed. Pure with respect to location so StrictMode
// sees the same result on its second pass; App clears the query in an effect.
export function cameBack(conversation: string): {
  writing?: Writing;
  fell: boolean;
} {
  const fell = location.search === "?file=closed";
  if (started) dropWriting();
  pdfBack();
  const w = kept();
  if (w?.conversation !== conversation) return { fell };
  return {
    fell,
    writing: fell ? { ...w, side: false, canvas: "", file: "" } : w,
  };
}

// filesKept are the attachments to keep, of those of the message.
export function filesKept(files: Pending[], kept: Kept): KeptFile[] {
  return files.flatMap((p): KeptFile[] => {
    if (p.kind === "link") return [p];
    const there = kept.done.get(p);
    const named = kept.named.has(p);
    if (p.kind === "local") return [{ ...p, there, named }];
    if (!there) return [];
    return [
      {
        kind: "local",
        path: "",
        name: pendingName(p),
        folder: p.kind === "folder",
        bytes: p.kind === "file" ? p.file.size : undefined,
        there,
        named,
      },
    ];
  });
}

// filesLost are the names of the attachments the page alone has.
export const filesLost = (files: Pending[], kept: Kept) =>
  files
    .filter((p) => p.kind !== "link" && p.kind !== "local" && !kept.done.has(p))
    .map(pendingName);

// filesBack are the attachments come back, and what of them is on the
// server.
export function filesBack(w?: Writing): { files: Pending[]; kept: Kept } {
  const kept = newKept();
  if (!w) return { files: [], kept };
  kept.batch = w.batch;
  kept.taken = new Set(w.taken);
  const files = w.files.map((f): Pending => {
    if (f.kind === "link") return f;
    const { there, named, ...p } = f;
    if (named) kept.named.add(p);
    if (there) kept.done.set(p, there);
    return p;
  });
  return { files, kept };
}

// The window is told where the page is: its address (App says it) and the
// file open in the chat's panel (Chat says it).
let file = "";
let kind = "";
export function saidFile(id: string, path = "") {
  file = id;
  kind = extension(path);
  saidPath();
}
export const saidPath = () => sayPlace(location.pathname, file, kind);
