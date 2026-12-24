// details.ts: an artifact's details, from «Edit details» (T3b, 19/12)
//
// «Rename» is gone (Antonio 19/12: a field put in a card's place moved
// the chat, and a title changed in one place was not in the others):
// one window says a work's title and, for a document, its description
// and its context, saved once; the views then read the list again.

import { api, ApiError, enc, response } from "./api";
import type { Key } from "./i18n";
import type { Pending } from "./Attach";
import { renameArtifact } from "./renamed";
import { byFile, named, oneDocument } from "./ArtifactTabs";
import type { Artifact } from "./types";

// Context is a context's file the server keeps, by its ID.
// One linked has the path of its artifact or its gallery's item, never a
// copy (23/12); missing, it is there no more.
export type Context = {
  id: string;
  name: string;
  size: number;
  artifact?: string;
  gallery?: string;
  missing?: boolean;
};
// Link is what is chosen to be linked: its key (keyOf's), its name, and
// the ID of its artifact or of its gallery's item.
export type Link = {
  key: string;
  name: string;
  artifact?: string;
  gallery?: string;
};
// workKey is what a link to a's work is known by, as the server has it
// (artifact.Works.Key): its folder, its set's ID, else a's own path.
export const workKey = (a: Artifact) =>
  a.work ? a.work.dir || a.work.id : a.path;
// keyOf tells what a context's file links to: its work's key, its item's
// ID; "" a file given.
export const keyOf = (c: Context) => c.artifact ?? c.gallery ?? "";
// linkedKeys are the keys of all that a context links to.
export const linkedKeys = (kept: Context[], links: Link[]) => [
  ...kept.map(keyOf).filter(Boolean),
  ...links.map((l) => l.key),
];
// toggled is a context with l linked, or taken off when it was; full, it
// takes no more: null.
export function toggled(
  kept: Context[],
  links: Link[],
  l: Link,
  others: number,
): { kept: Context[]; links: Link[] } | null {
  if (linkedKeys(kept, links).includes(l.key))
    return {
      kept: kept.filter((k) => keyOf(k) !== l.key),
      links: links.filter((x) => x.key !== l.key),
    };
  if (kept.length + links.length + others >= maxContext) return null;
  return { kept, links: [...links, l] };
}
// linkBody is links as the API takes them.
export const linkBody = (links: Link[]) =>
  links.map(({ artifact, gallery }) => (artifact ? { artifact } : { gallery }));
// rev is what a change sends back, for it to be of these.
export type Details = {
  description: string;
  context: Context[];
  rev?: string;
};

// Fields are what a Canvas's details ask (each type its own: Antonio
// 19/12): a document, its description and its context; any other, its
// title alone until its Canvas has its own.
export type Fields = { description: boolean; context: boolean };
export const fieldsOf = (a: Artifact): Fields =>
  a.kind === "markdown"
    ? { description: true, context: true }
    : { description: false, context: false };

// hasDetails says whether a Canvas has any detail fields besides its title.
export const hasDetails = (a: Artifact): boolean => {
  const f = fieldsOf(a);
  return f.description || f.context;
};

// maxContextFile bounds a context's file, as the server does (20 MB).
export const maxContextFile = 20 << 20;
// maxContext bounds the files of a context, as the server does.
export const maxContext = 20;
// maxContextBatch bounds the raw bytes uploaded in one save (stays under
// the server's 64 MB JSON body limit after base64 expansion).
export const maxContextBatch = 45 << 20;

// batchTooLarge says whether files exceed maxContextBatch together.
export const batchTooLarge = (files: File[]): boolean =>
  files.reduce((sum, f) => sum + f.size, 0) > maxContextBatch;

// contextKinds are the files a context reads: notes and drafts as text,
// documents, PDFs, sheets (the server reads their text); pictures, which
// the server keeps as a model is shown them (21/12); sounds and videos,
// transcribed by the server in the background (23/12).
const contextKinds = new Set(
  ".txt .md .markdown .csv .tsv .json .docx .docm .xlsx .xlsm .pptx .pptm .odt .ods .odp .pdf .jpg .jpeg .png .gif .webp .mp3 .wav .m4a .ogg .oga .opus .flac .aac .aiff .aif .mp4 .m4v .mov .webm".split(
    " ",
  ),
);

// refusedName says why a file of name and bytes cannot be in a context,
// by its words; null when it can: a kind not read, or too large.
export function refusedName(name: string, bytes: number): Key | null {
  const dot = name.lastIndexOf(".");
  if (dot < 0 || !contextKinds.has(name.slice(dot).toLowerCase()))
    return "contextKindRefused";
  return bytes > maxContextFile ? "contextTooLarge" : null;
}

// refusedFile says why p cannot be in a context, by its words; null when
// it can. A folder (taken by its files: contextFiles), a link, a file of a
// kind not read or too large; one of this computer not read here (larger
// than the app reads itself) is too large when of a kind read.
export function refusedFile(p: Pending): Key | null {
  if (p.kind === "file") return refusedName(p.file.name, p.file.size);
  if (p.kind === "local" && !p.folder)
    return refusedName(p.name, Math.max(p.bytes ?? 0, maxContextFile + 1));
  return "contextKindRefused";
}

// Refused is a file a context did not take, and why, by its words.
export type Refused = { key: Key; name: string };

// LocalIO reads a folder of this computer given by its path (the desktop
// window's drop, its dialog): its files listed, one read.
export type LocalIO = {
  list: (
    path: string,
  ) => Promise<{ path: string; name: string; bytes?: number }[]>;
  read: (path: string, name: string) => Promise<File>;
};

const localIO: LocalIO = {
  list: (path) =>
    api<{ files: { path: string; name: string; bytes?: number }[] }>(
      "/v1/local/list",
      "POST",
      { from: path },
    ).then((r) => r.files),
  read: async (path, name) => {
    const r = await response("/v1/local/read", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ from: path }),
    });
    const blob = await r.blob();
    return new File([blob], name, { type: blob.type });
  },
};

// baseName is a slash path's last name.
const baseName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

// contextFiles are the files of got a context takes: a file as it is, a
// folder's files (20/12, Antonio: files and folders, no links), each of a
// kind it reads and not too large; of a folder of this computer, at most
// room read and within bytesRoom (never reading gigabytes into RAM just to
// drop them), over counting the others it would have taken (audit 20/12:
// never left without a word). The others are said, each by its name; one
// that cannot be read too, the rest taken all the same.
export async function contextFiles(
  got: Pending[],
  room: number,
  io: LocalIO = localIO,
  bytesRoom = maxContextBatch,
): Promise<{
  files: File[];
  refused: Refused[];
  over: number;
  batchOver: boolean;
}> {
  const files: File[] = [];
  const refused: Refused[] = [];
  let over = 0;
  let usedBytes = 0;
  let batchOver = false;
  const take = (f: File) => {
    const key = refusedName(f.name, f.size);
    if (key) refused.push({ key, name: f.name });
    else {
      files.push(f);
      usedBytes += f.size;
    }
  };
  for (const p of got) {
    if (p.kind === "file") take(p.file);
    else if (p.kind === "folder") p.files.forEach((f) => take(f.file));
    else if (p.kind === "local" && p.folder) {
      for (const f of await io.list(p.path)) {
        const name = baseName(f.name);
        const key = refusedName(name, f.bytes ?? 0);
        if (key) refused.push({ key, name });
        else if (files.length >= room) over++;
        else if (usedBytes + (f.bytes ?? 0) > bytesRoom) batchOver = true;
        else
          try {
            const read = await io.read(f.path, name);
            files.push(read);
            usedBytes += read.size;
          } catch {
            refused.push({ key: "contextUnreadable", name });
          }
      }
    } else
      refused.push({
        key: refusedFile(p) ?? "contextKindRefused",
        name: p.kind === "link" ? p.url : p.name,
      });
  }
  return { files, refused, over, batchOver };
}

// refusedText says what a context did not take, in one line a kind:
// each by its name when it is one, counted when more (a folder's).
export function refusedText(refused: Refused[], t: (k: Key) => string) {
  const said: string[] = [];
  for (const [one, many] of [
    ["contextKindRefused", "contextSkipped"],
    ["contextTooLarge", "contextTooLargeMany"],
    ["contextUnreadable", "contextUnreadableMany"],
  ] as const) {
    const these = refused.filter((r) => r.key === one);
    if (these.length === 1) said.push(t(one).replace("{name}", these[0].name));
    else if (these.length > 1)
      said.push(t(many).replace("{n}", String(these.length)));
  }
  return said.join(" · ");
}

// titleOf is the title the window starts from: a document's own, a page's
// file's work's (byFile).
// whole (the artifacts' page, a row a work): its work's always
export const titleOf = (a: Artifact, whole = false) =>
  byFile(a) && (!whole || oneDocument(a)) ? a.title : named(a);

// addedTo is added with files after it: each once, one kept already of
// its name and size too (a file dropped twice is one: T3b #14), within
// the room the kept ones and the links leave.
export function addedTo(
  added: File[],
  files: File[],
  kept: Context[],
  links = 0,
): File[] {
  const next = [...added];
  for (const f of files)
    if (![...next, ...kept].some((x) => x.name === f.name && x.size === f.size))
      next.push(f);
  return next.slice(0, Math.max(0, maxContext - kept.length - links));
}

// detailsOf reads a's work's details.
export const detailsOf = (a: Artifact) =>
  api<Details>(`/v1/artifacts/${enc(a.id)}/details`);

// base64 is file's bytes in base64, as JSON sends them (read in pieces:
// a call takes so many arguments only).
async function base64(file: File): Promise<string> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000)
    bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}

// Changes are what the window saves: its title, and for a document its
// description, the context's files kept (by ID), added and linked.
export type Changes = {
  title: string;
  description: string;
  keep: string[];
  add: File[];
  link: Link[];
};

// detailsChanged says the description or the context changed from was.
export const detailsChanged = (was: Details, c: Changes) =>
  c.description.trim() !== was.description ||
  c.add.length > 0 ||
  c.link.length > 0 ||
  c.keep.length !== was.context.length ||
  c.keep.some((id, i) => was.context[i]?.id !== id);

// keptOf is what a context keeps, now being now: what the person kept, and
// what another (a chat) put there since they read was.
export function keptOf(was: Context[], keep: string[], now: Context[]) {
  const there = new Set(now.map((k) => k.id));
  const read = new Set(was.map((k) => k.id));
  return [
    ...keep.filter((id) => there.has(id)),
    ...now.filter((k) => !read.has(k.id)).map((k) => k.id),
  ];
}

// isBusy: refused for now: a chat works on it, or others keep changing it.
export const isBusy = (e: unknown) =>
  e instanceof ApiError && e.code === "SERVE_BUSY";

// putOver puts a context whole, over what it was read as; changed since
// (409), it is read again and the person's change made on it: nothing of
// either is lost.
export async function putOver<D extends { rev?: string }>(
  path: string,
  was: D,
  body: (now: D) => object,
) {
  let now = was;
  for (let left = 4; ; left--) {
    try {
      return await api<D>(path, "PUT", { ...body(now), rev: now.rev });
    } catch (e) {
      if (!isBusy(e) || left === 0) throw e;
      now = await api<D>(path);
    }
  }
}

// saveDetails saves c for a: the title first (a document by its own
// file, a page's file by its work: byFile), so a title refused (taken,
// a chat at work) saves nothing; then the details, on its new ID. It
// notifies onRenamed immediately after a rename succeeds so a failed
// details PUT never leaves the caller holding a stale artifact ID.
export async function saveDetails(
  a: Artifact,
  was: Details,
  c: Changes,
  // whole: its work renamed, never its file alone (titleOf)
  whole = false,
  onRenamed?: (y: Artifact) => void,
): Promise<Artifact | undefined> {
  const title = c.title.trim();
  const y =
    title !== titleOf(a, whole)
      ? await renameArtifact(a, title, byFile(a) && (!whole || oneDocument(a)))
      : undefined;
  if (y) onRenamed?.(y);
  if (hasDetails(a) && detailsChanged(was, c)) {
    const add = await Promise.all(
      c.add.map(async (f) => ({ name: f.name, data: await base64(f) })),
    );
    await putOver(`/v1/artifacts/${enc((y ?? a).id)}/details`, was, (now) => ({
      description:
        c.description.trim() === was.description
          ? now.description
          : c.description.trim(),
      keep: keptOf(was.context, c.keep, now.context),
      add,
      link: linkBody(c.link),
    }));
  }
  return y;
}
