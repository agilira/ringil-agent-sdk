// mentions.ts: what a message names with @ (15/12, Antonio), apart from
// the editor that writes it: its kinds, the choices offered as one
// types, the names kept, the text of a sent message cut at them.
import type { ReactNode } from "react";
import type { Artifact, GalleryItem, Message } from "./types";

// MentionKind is what a message can name: with @, a file sent in the
// chat, an artifact of it, a gallery's item, a file of the project's
// folder; with / (15/12, the / menu), a skill or a command (create-skill).
export type MentionKind =
  "upload" | "artifact" | "gallery" | "file" | "skill" | "command";

// signOf is what a mention of kind is written with: / for a skill or a
// command, @ for a thing.
export const signOf = (kind: MentionKind) =>
  kind === "skill" || kind === "command" ? "/" : "@";

// Mention is one as the server keeps it with the message: its words in
// the text (@ and the title), its kind, the name it goes by (the file
// attached for it, or its path in the folder).
export interface Mention {
  text: string;
  kind: MentionKind;
  name?: string;
}

// MentionChoice is one the @ or / menu offers: what is shown (title, a
// detail grey beside it, a picture's thumbnail, an icon of its own) and
// what it names (ref: the gallery's id, for the file sent). One that
// runs (a command of the app: plan, a new chat, a Create) is done when
// picked and leaves nothing in the text.
export interface MentionChoice {
  kind: MentionKind;
  title: string;
  name: string;
  detail?: string;
  thumb?: string;
  ref?: string;
  icon?: ReactNode;
  run?: () => void;
}

// MentionGroup is a heading of the menu and its choices: the @'s, the
// /'s.
export type MentionGroup =
  "chat" | "gallery" | "folder" | "commands" | "skills";

// skillChoices are skills as the / menu offers them, by name, their
// description beside it.
export function skillChoices(
  skills: { name: string; description?: string }[],
): MentionChoice[] {
  return skills.map((s) => ({
    kind: "skill",
    title: s.name,
    name: s.name,
    detail: s.description?.replace(/\s+/g, " ").trim() || undefined,
  }));
}

// fold is text as it is compared: case and accents aside.
function fold(s: string) {
  return s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

// matchesAll: every word of q is in text, case and accents aside.
export function matchesAll(text: string, q: string) {
  const hay = fold(text);
  return fold(q)
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => hay.includes(w));
}

// mentionTitle is a title as it may follow the @: one line, no
// controls, at most 80 characters (the server takes 256 bytes).
export function mentionTitle(title: string) {
  const one = title
    .replace(/\p{Cc}+/gu, " ")
    .replace(/\s+/g, " ")
    .trim();
  return [...one].slice(0, 80).join("") || "?";
}

// uploadsOf are the files sent in the chat, by their name, the latest
// first, each once: those the person sent, not the reports.
export function uploadsOf(messages: Message[]): MentionChoice[] {
  const seen = new Set<string>();
  const out: MentionChoice[] = [];
  for (const m of [...messages].reverse()) {
    if (m.role !== "user" || m.notice) continue;
    for (const a of m.attachments ?? []) {
      if (!a.name || a.type === "link" || seen.has(a.name)) continue;
      seen.add(a.name);
      out.push({ kind: "upload", title: a.name, name: a.name });
    }
  }
  return out;
}

// artifactChoices are the chat's artifacts as choices, by their title,
// their file's name beside it when it is another (its path is where the
// agent finds it).
export function artifactChoices(arts: Artifact[]): MentionChoice[] {
  return arts.map((a) => {
    const file = a.path.slice(a.path.lastIndexOf("/") + 1);
    const title = a.title || file;
    return {
      kind: "artifact",
      title,
      name: a.path,
      detail: file !== title ? file : undefined,
    };
  });
}

// extensionOf is a file name's extension with its dot, "" for none.
export function extensionOf(name: string) {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot) : "";
}

// galleryFileName is the name a gallery's item is sent under: its title
// (what the person called it), with its file's extension; no slashes.
export function galleryFileName(it: Pick<GalleryItem, "title" | "name">) {
  const ext = extensionOf(it.name);
  let base = (it.title || it.name).replace(/[/\\]/g, "-").trim();
  if (ext && base.toLowerCase().endsWith(ext.toLowerCase()))
    base = base.slice(0, -ext.length);
  return (base || "file") + ext;
}

// folderChoices are paths of the project's folder as choices: the name
// shown, its folder grey beside it.
export function folderChoices(paths: string[]): MentionChoice[] {
  return paths.map((p) => {
    const at = p.lastIndexOf("/");
    return {
      kind: "file",
      title: at < 0 ? p : p.slice(at + 1),
      name: p,
      detail: at < 0 ? undefined : p.slice(0, at),
    };
  });
}

// filterChoices are those of choices whose title or name has the words
// of q, at most limit.
export function filterChoices(
  choices: MentionChoice[],
  q: string,
  limit: number,
) {
  return choices
    .filter((c) => matchesAll(c.title + " " + c.name, q))
    .slice(0, limit);
}

// Piece is a piece of a message's text: words, or a mention.
export type Piece = { text: string; mention?: Mention };

// piecesOf cuts text at its mentions, the longest found first where two
// start at the same place; text with none is one piece.
export function piecesOf(text: string, mentions: Mention[] = []): Piece[] {
  const known = [...mentions].sort((a, b) => b.text.length - a.text.length);
  const out: Piece[] = [];
  let rest = text;
  while (rest) {
    let at = -1;
    let found: Mention | undefined;
    for (const m of known) {
      const i = m.text ? rest.indexOf(m.text) : -1;
      if (i >= 0 && (at < 0 || i < at)) [at, found] = [i, m];
    }
    if (!found) {
      out.push({ text: rest });
      break;
    }
    if (at > 0) out.push({ text: rest.slice(0, at) });
    out.push({ text: found.text, mention: found });
    rest = rest.slice(at + found.text.length);
  }
  return out;
}

// sentMentions are a message's mentions as sent: each once, by its text
// and kind.
export function sentMentions(mentions: Mention[]): Mention[] {
  const seen = new Set<string>();
  return mentions.filter((m) => {
    const key = m.kind + "\u0000" + m.text + "\u0000" + (m.name ?? "");
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}
