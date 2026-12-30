import {
  useEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { opens } from "./actions";
import { ApiError, api, enc, message, response } from "./api";
import {
  nativeDragEvent,
  nativeDropEvent,
  type NativeDrop,
} from "./nativeDrop";
import {
  MarkIcon,
  KindTile,
  markOf,
  type Mark,
  categoryOf,
  extension,
  officeFile,
  type Category,
} from "./category";
import { useI18n, type Key } from "./i18n";
import { PlusIcon } from "./icons";
import type { Sent } from "./types";

// What a message takes with it: a file, a folder (its files, by their
// path in it) or a link. An image goes as itself; every other file, and a folder, is kept by the server where the
// agent works (POST /v1/uploads), and the message says where.
export type Pending =
  | { kind: "file"; file: File }
  | { kind: "folder"; name: string; files: { file: File; path: string }[] }
  | { kind: "link"; url: string }
  // local: a file or a folder of this computer, by its path (dropped on
  // the desktop window, chosen in the system's dialog): the server copies it
  | {
      kind: "local";
      path: string;
      name: string;
      folder: boolean;
      bytes?: number;
    };

const images = ["image/png", "image/jpeg", "image/gif", "image/webp"];

// inline says a file goes to the model as itself: an image up to 20 MB
// (the server shows it the model at its bounds, 21/12). A PDF is a file as
// the others, read by Ringil's own tool (29/12, Antonio): sent whole, it
// took the answer to the one model that reads PDFs.
export const inline = (f: File) =>
  images.includes(f.type) && f.size <= 20 << 20;

export const pendingName = (p: Pending) =>
  p.kind === "file"
    ? p.file.name
    : p.kind === "folder" || p.kind === "local"
      ? p.name
      : p.url;

// link is a web address typed or dropped, whole, or "".
export function link(text: string): string {
  const s = text.trim();
  if (!s || /\s/.test(s) || s.length > 2048) return "";
  try {
    const u = new URL(s);
    return u.protocol === "https:" || u.protocol === "http:" ? u.href : "";
  } catch {
    return "";
  }
}

// size says bytes as people read them.
export function size(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

// sentCategory sorts what was sent: by its kind, then as a file.
export function sentCategory(a: Sent): Category {
  if (a.type === "link") return "link";
  if (a.type === "folder") return "folder";
  if (a.type === "document") return "document";
  if (a.mime?.startsWith("video/")) return "video";
  if (a.mime?.startsWith("audio/")) return "audio";
  return categoryOf({ kind: "", path: a.name ?? "" });
}

// sentMark is its icon: its format's, else its category's.
export const sentMark = (a: Sent): Mark => {
  const cat = sentCategory(a);
  if (a.type === "document" || a.mime === "application/pdf") return "pdf";
  return a.type === "file" && cat !== "video" && cat !== "audio"
    ? markOf({ kind: "", path: a.name ?? "" })
    : cat;
};

// sentTitle is what a card is called: the file's name, a link's address
// without its scheme.
export const sentTitle = (a: Sent, t: (k: Key) => string) =>
  a.type === "link"
    ? (a.url ?? "").replace(/^https?:\/\//, "")
    : a.name || (a.type === "document" ? "PDF" : t("cat_other"));

// sentLine is what a card says under it: kind, extension, size.
export function sentLine(a: Sent, t: (k: Key) => string): string {
  const cat = sentCategory(a);
  const kind = t(("cat_" + cat) as Key);
  if (a.type === "link") {
    try {
      return `${kind} · ${new URL(a.url ?? "").hostname}`;
    } catch {
      return kind;
    }
  }
  if (a.type === "folder")
    return `${kind} · ${a.files ?? 0} ${t("filesCount")} · ${size(a.bytes ?? 0)}`;
  const ext = (a.type === "document" ? "pdf" : extension(a.name ?? ""))
    .toUpperCase()
    .slice(0, 8);
  return [kind, ext, size(a.bytes ?? 0)].filter(Boolean).join(" · ");
}

// shownBeside: a file sent the chat's panel shows.
export const shownBeside = (a: Sent) =>
  a.type === "document" ||
  (a.type === "file" &&
    (officeFile(a.name ?? "") || extension(a.name ?? "") === "pdf"));

// SentCard is a file, a folder or a link sent with a message, as an
// artifact's card: its kind's icon, its name, kind and size. A link opens
// in a new tab, a PDF or an Office file in the panel beside (onShow); any
// other file, or a folder, on the computer.
export function SentCard({
  a,
  from,
  onShow,
}: {
  a: Sent;
  from: string;
  onShow?: (from: string) => Promise<void>;
}) {
  const { t } = useI18n();
  const [failed, setFailed] = useState("");
  // act opens it, or its card says why not
  const act = async (open: () => Promise<unknown>) => {
    setFailed("");
    try {
      await open();
    } catch (e) {
      setFailed(
        e instanceof ApiError && e.status === 404 ? t("sentGone") : message(e),
      );
    }
  };
  const body = (
    <>
      <KindTile mark={sentMark(a)} />
      <span className="artifact-card-text">
        <span className="artifact-card-title">{sentTitle(a, t)}</span>
        <span className="artifact-card-kind">{failed || sentLine(a, t)}</span>
      </span>
    </>
  );
  if (a.type === "link" && a.url)
    return (
      <a
        className="sent-card"
        href={a.url}
        target="_blank"
        rel="noreferrer noopener"
      >
        {body}
      </a>
    );
  if (from && onShow && shownBeside(a))
    return (
      <button
        {...opens()}
        type="button"
        className="sent-card"
        onClick={() => act(() => onShow(from))}
      >
        {body}
      </button>
    );
  if (a.type === "document" && from)
    return (
      <a className="sent-card" href={from} download>
        {body}
      </a>
    );
  if ((a.type === "file" || a.type === "folder") && from)
    return (
      <button
        type="button"
        className="sent-card"
        title={t(a.type === "folder" ? "openFolder" : "openFile")}
        onClick={() => act(() => response(from + "/open", { method: "POST" }))}
      >
        {body}
      </button>
    );
  return <span className="sent-card">{body}</span>;
}

// Kept is what a message being written has on the server: its batch, the
// names taken in it (each before its first byte goes, so a send cut half
// way never reuses one) and the files and folders there whole. A send
// retried names those by their path, never sending their bytes again.
// Uploads go one after the other (queue): a recording goes as it is
// attached (23/12), the rest with the message. named: what a message going
// takes, no longer to drop, unless it fails (release); dropped: what the
// person took away.
export interface Kept {
  batch: string;
  taken: Set<string>;
  done: Map<Pending, { path: string; folder?: boolean }>;
  queue: Promise<unknown>;
  named: Set<Pending>;
  dropped: Set<Pending>;
}
export const newKept = (): Kept => ({
  batch: "",
  taken: new Set(),
  done: new Map(),
  queue: Promise.resolve(),
  named: new Set(),
  dropped: new Set(),
});

// inTurn does work once the uploads before it have ended.
function inTurn<T>(kept: Kept, work: () => Promise<T>): Promise<T> {
  const mine = kept.queue.then(work);
  kept.queue = mine.catch(() => {});
  return mine;
}

// uploadAhead sends the recordings of items at once, for the server to
// make their text while the message is written; one that fails goes again
// with the message, which says why.
export function uploadAhead(items: Pending[], kept: Kept) {
  const now = items.filter((p) =>
    ["audio", "video"].includes(pendingCategory(p)),
  );
  if (now.length) upload(now, kept).catch(() => {});
}

// drop takes away from the server what is there of items, or will be once
// its upload ends, not sent after all. One not taken away now stays in
// done, for the next drop (the chat left) to try again.
export function drop(items: Pending[], kept: Kept) {
  for (const p of items) kept.dropped.add(p);
  void inTurn(kept, async () => {
    for (const p of items) {
      const there = kept.done.get(p);
      if (!there || kept.named.has(p)) continue;
      try {
        await api(
          `/v1/uploads?path=${enc(there.path)}${there.folder ? "&folder=true" : ""}`,
          "DELETE",
        );
      } catch (e) {
        if (!(e instanceof ApiError) || e.status >= 500) continue;
      }
      kept.done.delete(p);
    }
  });
}

// gone is what is kept once a message went with items: those are the
// message's, no longer to drop; what was attached meanwhile (rest), or is
// still to take away, stays.
export function gone(items: Pending[], rest: Pending[], kept: Kept): Kept {
  for (const p of items) {
    kept.done.delete(p);
    kept.dropped.delete(p);
  }
  kept.named.clear();
  return rest.length || kept.done.size ? kept : newKept();
}

// upload sends each file and folder to the server, in one batch, and says
// what the run names: their paths there, and the links. Every path is
// checked before the first byte goes.
export function upload(items: Pending[], kept: Kept, signal?: AbortSignal) {
  // nothing to send: never behind an upload that is not this one's
  if (items.every((p) => kept.done.has(p) || p.kind === "link"))
    return uploadNow(items, kept, signal);
  return inTurn(kept, () => uploadNow(items, kept, signal));
}
async function uploadNow(
  items: Pending[],
  kept: Kept,
  signal?: AbortSignal,
): Promise<{ files: { path: string; folder?: boolean }[]; links: string[] }> {
  const plan = planned(
    items.filter((p) => !kept.done.has(p)),
    kept.taken,
  );
  const send = async (file: File, path: string) => {
    const q = `path=${enc(path)}${kept.batch ? `&batch=${enc(kept.batch)}` : ""}`;
    const r = await response(`/v1/uploads?${q}`, {
      method: "POST",
      headers: { "Content-Type": "application/octet-stream" },
      body: file,
      signal,
    });
    const got = (await r.json()) as { path: string; batch: string };
    kept.batch = got.batch;
    return got.path;
  };
  for (const { item, files, name } of plan) {
    if (kept.dropped.has(item) && !kept.named.has(item)) continue;
    if (item.kind === "local") {
      // copied by the server, from where it is on this computer
      const got = await api<{ path: string; batch: string; folder?: boolean }>(
        "/v1/uploads/local",
        "POST",
        { from: item.path, as: name, batch: kept.batch },
        signal,
      );
      kept.batch = got.batch;
      kept.done.set(item, { path: got.path, folder: got.folder });
    } else if (item.kind === "file")
      kept.done.set(item, { path: await send(files[0].file, name) });
    else {
      for (const f of files) await send(f.file, f.path);
      kept.done.set(item, { path: `${kept.batch}/${name}`, folder: true });
    }
  }
  const out: { path: string; folder?: boolean }[] = [];
  for (const p of items) {
    const k = kept.done.get(p);
    if (k) out.push(k);
  }
  return {
    files: out,
    links: items.flatMap((p) => (p.kind === "link" ? [p.url] : [])),
  };
}

// release lets go of what a message that did not go named: what was
// dropped meanwhile goes.
export function release(kept: Kept) {
  kept.named.clear();
  drop([...kept.dropped], kept);
}

// planned are the files and folders to upload, each under a path the
// server takes, unique in the batch (taken, which it adds them to); a
// path it would refuse fails here, before anything is sent.
export function planned(items: Pending[], taken = new Set<string>()) {
  const key = (x: string) => x.normalize("NFC").toLowerCase();
  // a path not yet in the batch: "d/a.txt", then "d/a (2).txt"
  const unique = (path: string) => {
    const cut = path.lastIndexOf("/") + 1;
    const dir = path.slice(0, cut);
    const name = path.slice(cut);
    const dot = name.lastIndexOf(".");
    let out = path;
    for (let n = 2; taken.has(key(out)); n++)
      out =
        dir +
        (dot > 0
          ? `${name.slice(0, dot)} (${n})${name.slice(dot)}`
          : `${name} (${n})`);
    taken.add(key(out));
    return out;
  };
  const plan: {
    item: Pending;
    name: string;
    files: { file: File; path: string }[];
  }[] = [];
  for (const item of items) {
    if (item.kind === "file" && !inline(item.file)) {
      const name = unique(safe(item.file.name));
      plan.push({ item, name, files: [{ file: item.file, path: name }] });
    } else if (item.kind === "folder") {
      const name = unique(safe(item.name));
      const files = item.files.map((f) => ({
        file: f.file,
        path: unique([name, ...f.path.split("/").map(safe)].join("/")),
      }));
      const deep = files.find(
        (f) =>
          f.path.split("/").length > 31 ||
          new TextEncoder().encode(f.path).length > 1000,
      );
      if (deep) throw new Error(`${deep.path}: ${tooDeep}`);
      plan.push({ item, name, files });
    } else if (item.kind === "local")
      plan.push({ item, name: unique(safe(item.name)), files: [] });
  }
  return plan;
}

const tooDeep =
  "the path is too long or too deep to send (32 folders, 1000 bytes)";

// safe is a name the server takes: no slash, backslash or control
// character, not "." or "..", at most 200 bytes (whole characters).
export function safe(name: string): string {
  let out = "";
  let bytes = 0;
  const clean = name
    // a slash or a control character; half a character (a Windows name)
    .replace(
      /[\\/]|\p{Cc}|[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/gu,
      "_",
    )
    // a name Windows keeps for a device, wherever the server is
    .replace(/^(con|prn|aux|nul|com[0-9]|lpt[0-9])(?=\.|$)/i, "_$1");
  for (const ch of clean) {
    bytes += new TextEncoder().encode(ch).length;
    if (bytes > 200) break;
    out += ch;
  }
  return out === "" || out === "." || out === ".." ? "_" : out;
}

// folderFiles are the files of a folder dropped on the page, by their
// path in it (the browser reads them a batch at a time).
export async function folderFiles(
  dir: FileSystemDirectoryEntry,
): Promise<{ file: File; path: string }[]> {
  const out: { file: File; path: string }[] = [];
  const walk = async (d: FileSystemDirectoryEntry, at: string) => {
    const reader = d.createReader();
    for (;;) {
      const batch = await new Promise<FileSystemEntry[]>((ok, fail) =>
        reader.readEntries(ok, fail),
      );
      if (!batch.length) return;
      for (const e of batch) {
        if (e.isDirectory)
          await walk(e as FileSystemDirectoryEntry, at + e.name + "/");
        else if (e.isFile)
          out.push({
            file: await new Promise<File>((ok, fail) =>
              (e as FileSystemFileEntry).file(ok, fail),
            ),
            path: at + e.name,
          });
      }
    }
  };
  await walk(dir, "");
  return out;
}

// fromPaths are the files and folders of this computer given by their
// paths (the desktop window's drop, the system's folder dialog), each
// checked by the server: a file small enough is read, and goes as one
// picked would (an image to the model as itself); the others, and
// folders, the server copies when the message is sent.
export async function fromPaths(paths: string[]): Promise<Pending[]> {
  const out: Pending[] = [];
  let refused: unknown;
  for (const from of paths) {
    try {
      out.push(await fromPath(from));
    } catch (e) {
      refused ??= e; // said once the others are taken
    }
  }
  if (refused && !out.length) throw refused;
  if (refused) console.warn(message(refused));
  return out;
}

async function fromPath(from: string): Promise<Pending> {
  {
    const got = await api<{
      path: string;
      name: string;
      folder?: boolean;
      bytes?: number;
    }>("/v1/local/check", "POST", { from });
    if (!got.folder && (got.bytes ?? 0) <= 32 << 20) {
      const r = await response("/v1/local/read", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ from: got.path }),
      });
      const blob = await r.blob();
      return {
        kind: "file",
        file: new File([blob], got.name, { type: blob.type }),
      };
    }
    return {
      kind: "local",
      path: got.path,
      name: got.name,
      folder: !!got.folder,
      bytes: got.bytes,
    };
  }
}

// useNativeDrop takes the window's drops (desktop.ts) that land on box:
// over, while one is above it; onDrop, the paths dropped on it.
export function useNativeDrop(
  box: RefObject<HTMLElement | null>,
  onDrop: (paths: string[]) => void,
  over?: (on: boolean) => void,
) {
  const latest = useRef({ onDrop, over });
  latest.current = { onDrop, over };
  useEffect(() => {
    const on = (x: number, y: number) =>
      !!box.current?.contains(document.elementFromPoint(x, y));
    const drag = (e: Event) => {
      const at = (e as CustomEvent<{ x: number; y: number } | null>).detail;
      latest.current.over?.(!!at && on(at.x, at.y));
    };
    const drop = (e: Event) => {
      const d = (e as CustomEvent<NativeDrop>).detail;
      // (a link dragged from a page comes with no path: nothing to take)
      if (d.paths.length && on(d.x, d.y)) latest.current.onDrop(d.paths);
    };
    window.addEventListener(nativeDragEvent, drag);
    window.addEventListener(nativeDropEvent, drop);
    return () => {
      window.removeEventListener(nativeDragEvent, drag);
      window.removeEventListener(nativeDropEvent, drop);
    };
  }, [box]);
}

// dropped are what was dropped on the composer: files, folders (whole),
// or a link dragged from a page.
export async function dropped(data: DataTransfer): Promise<Pending[]> {
  const entries = Array.from(data.items)
    .filter((i) => i.kind === "file")
    .map((i) => i.webkitGetAsEntry?.() ?? null);
  if (entries.some((e) => e?.isDirectory)) {
    const out: Pending[] = [];
    const files = Array.from(data.files);
    for (const [i, e] of entries.entries()) {
      if (e?.isDirectory)
        out.push({
          kind: "folder",
          name: e.name,
          files: await folderFiles(e as FileSystemDirectoryEntry),
        });
      else if (files[i]) out.push({ kind: "file", file: files[i] });
    }
    return out;
  }
  if (data.files.length)
    return Array.from(data.files).map((file) => ({ kind: "file", file }));
  const url = link(
    data
      .getData("text/uri-list")
      .split(/\r?\n/)
      .find((l) => l && !l.startsWith("#")) ?? "",
  );
  return url ? [{ kind: "link", url }] : [];
}

// fromPicker are the files of the folder picker, as one folder each top
// name (the browser gives them with their path from it).
export function fromPicker(list: File[]): Pending[] {
  const folders = new Map<string, { file: File; path: string }[]>();
  for (const file of list) {
    const [top, ...rest] = file.webkitRelativePath.split("/");
    if (!rest.length) continue;
    folders.set(top, [
      ...(folders.get(top) ?? []),
      { file, path: rest.join("/") },
    ]);
  }
  return [...folders].map(([name, files]) => ({ kind: "folder", name, files }));
}

// PlusMenu is the + at the left of the field (07/12): it turns into × while
// open. Its menu adds files, a folder or media of the gallery to the
// message, and turns the chat's memory on or off. The same button, with
// its wand, is the Create beside it (16/12): what the message asks to
// make.
export function PlusMenu({
  adds,
  toggles = [],
  label = "plusMenu",
  disabled = false,
  icon,
  kind = "create-button",
}: {
  // icon: the button's, a + by default (one that turns into × open); the
  // Create's its wand (16/12), a context's its paperclip (20/12)
  icon?: ReactNode;
  // kind: the class of a button with its own icon
  kind?: string;
  // adds: what the menu adds, each its words, icon and action
  adds: [Key, ReactNode, () => void][];
  // toggles: an on/off of the message's chat, each its words, icon and
  // switch; the menu stays open on it (its memory, 16/12)
  toggles?: {
    key: Key;
    icon: ReactNode;
    on: boolean;
    onChange: (on: boolean) => void;
  }[];
  label?: Key;
  disabled?: boolean;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);
  useEffect(() => {
    if (!open) return;
    box.current?.querySelector<HTMLButtonElement>("[role=menuitem]")?.focus();
    const away = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [open]);
  const shut = () => {
    setOpen(false);
    button.current?.focus();
  };
  const item = (
    key: string,
    label: string,
    icon: ReactNode,
    act: () => void,
  ) => (
    <button
      key={key}
      type="button"
      role="menuitem"
      onClick={() => {
        setOpen(false);
        act();
      }}
    >
      <span className="attach-item">
        {icon}
        {label}
      </span>
    </button>
  );
  return (
    <div
      className="picker attach-picker"
      ref={box}
      onKeyDown={(e) => {
        if (!open) return;
        const all = Array.from(
          box.current?.querySelectorAll<HTMLButtonElement>(
            "[role=menuitem], [role=menuitemcheckbox]",
          ) ?? [],
        );
        const at = all.indexOf(document.activeElement as HTMLButtonElement);
        const to = {
          ArrowDown: at + 1,
          ArrowUp: at - 1,
          Home: 0,
          End: all.length - 1,
        }[e.key];
        if (e.key === "Escape") {
          // the menu's alone: not the dialog it may be in (its cancel)
          e.preventDefault();
          e.stopPropagation();
          shut();
        } else if (e.key === "Tab") setOpen(false);
        else if (to !== undefined) {
          e.preventDefault();
          all[(to + all.length) % all.length]?.focus();
        }
      }}
    >
      <button
        ref={button}
        type="button"
        className={
          "composer-icon " +
          (icon ? kind : "plus-button") +
          (open ? " open" : "")
        }
        aria-label={t(open ? "close" : label)}
        data-tip={open ? undefined : t(label)}
        aria-haspopup="menu"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => !disabled && setOpen((o) => !o)}
      >
        {icon ?? <PlusIcon size={18} />}
      </button>
      {open && (
        <div
          className="picker-menu attach-menu"
          role="menu"
          aria-label={t(label)}
        >
          {adds.map(([key, icon, act]) => item(key, t(key), icon, act))}
          {toggles.length > 0 && <hr className="app-menu-line" />}
          {toggles.map((x) => (
            <button
              key={x.key}
              type="button"
              role="menuitemcheckbox"
              aria-checked={x.on}
              onClick={() => x.onChange(!x.on)}
            >
              <span className="attach-item">
                {x.icon}
                {t(x.key)}
              </span>
              <span className="switch menu-switch" aria-hidden="true">
                <span className="switch-knob" />
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// pendingCategory sorts a thing to send.
export function pendingCategory(p: Pending): Category {
  if (p.kind === "link") return "link";
  if (p.kind === "folder") return "folder";
  if (p.kind === "local")
    return p.folder ? "folder" : categoryOf({ kind: "", path: p.name });
  if (p.file.type.startsWith("video/")) return "video";
  if (p.file.type.startsWith("audio/")) return "audio";
  return categoryOf({ kind: "", path: p.file.name });
}

// pendingMark is its chip's icon: its format's, else its category's.
export function pendingMark(p: Pending): Mark {
  if (p.kind === "file" && p.file.type === "application/pdf") return "pdf";
  const cat = pendingCategory(p);
  return ["link", "folder", "video", "audio"].includes(cat)
    ? cat
    : markOf({ kind: "", path: pendingName(p) });
}
export { MarkIcon };
