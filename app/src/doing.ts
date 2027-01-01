// doing.ts: what the agent is doing now, in a few plain words (28/12,
// Antonio: it must be understood, and suit any tool; no endless list)
//
// The words are a gesture (search, read, write...: a few, and no more to
// come) and what it is done to, which the call itself says: a file, a
// site, how many images. The gesture is read in the tool's own name, so a
// tool never seen, an extension's, is told as well as ours.

import { categoryOf } from "./category";
import type { Key } from "./i18n";
import type { Place } from "./imageplaces";
import type { Artifact, Call } from "./types";

export type Gesture =
  | "think"
  | "search"
  | "read"
  | "look"
  | "write"
  | "edit"
  | "make"
  | "run"
  | "send"
  | "try"
  | "choose"
  | "remember"
  | "delete"
  | "use";

// said are the words tools are named with, by gesture.
const said: Partial<Record<Gesture, string>> = {
  search: "search find query grep glob lookup recall browse",
  read: "read get fetch download import load open",
  look: "view look list show check watch inspect capture screenshot",
  write: "write compose present draft add append insert",
  edit: "edit update change set rename move replace modify patch fix organize",
  make: "generate create make build render export convert draw start new",
  run: "run bash shell exec execute command",
  send: "send post reply share publish notify email message",
  try: "try test",
  choose: "pick choose select",
  remember: "remember memorize",
  delete: "delete remove forget cancel clear",
};
const gestures = new Map(
  Object.entries(said).flatMap(([g, words]) =>
    words.split(" ").map((w) => [w, g as Gesture] as const),
  ),
);

// things are what a tool's name says it is done to, when its input does not.
const things: Record<string, Key> = {
  image: "whatImage",
  images: "whatPictures",
  photo: "whatImage",
  video: "whatVideo",
  audio: "whatAudio",
  speech: "whatAudio",
  music: "whatAudio",
  sound: "whatAudio",
  fonts: "whatFonts",
  project: "whatProject",
  plan: "whatPlan",
  memory: "whatMemory",
  recall: "whatMemory",
  bash: "whatCommand",
  command: "whatCommand",
  grep: "whatFiles",
  glob: "whatFiles",
  // a folder's name is the machine's, not the person's (their own home)
  directory: "whatFiles",
  folder: "whatFiles",
  files: "whatYourFiles",
};

const wordsOf = (name: string) =>
  name
    .replace(/([a-z])([A-Z])/g, "$1 $2")
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter(Boolean);

// gestureOf is the first gesture a tool's name says; the program one runs on
// is no news to the person.
export function gestureOf(name: string): Gesture {
  if (name === "run_python") return "use";
  for (const w of wordsOf(name)) {
    const g = gestures.get(w);
    if (g) return g;
  }
  return "use";
}

// Doing is what is being done: words to show, and key, the same as long as
// only a number in them changes.
// later: what it says once it has been long. still: it waits for the
// person, so no light goes over it.
export type Doing = {
  key: string;
  words: string;
  later?: string;
  still?: boolean;
};

type Told = {
  t: (k: Key) => string;
  // files: the chat's artifacts, for the names people know them by
  files?: Artifact[];
  // places: the turn's images, there and to come
  places?: Place[];
};

const text = (v: unknown) => (typeof v === "string" ? v.trim() : "");

// inputOf is a call's input, whole or still text.
function inputOf(call: Call): Record<string, unknown> {
  let v = call.input as unknown;
  if (typeof v === "string") {
    try {
      v = JSON.parse(v);
    } catch {
      return {};
    }
  }
  return v && typeof v === "object" ? (v as Record<string, unknown>) : {};
}

const inMemory = /^\/*memory(\/|$)/;

// fileWords is a file as a person calls it: by its title, when the chat
// has it; a page still without one, "the page"; else its name.
function fileWords(path: string, { t, files = [] }: Told): string {
  if (inMemory.test(path)) return t("whatMemory");
  const clean = path.replace(/\\/g, "/").replace(/\/+$/, "");
  const known = files.find(
    (a) => clean === a.path || clean.endsWith("/" + a.path),
  );
  const name = clean.split("/").pop() ?? "";
  const web = /\.html?$/i.test(name);
  if (known) {
    const kind = web ? "web" : categoryOf(known);
    const what = kind === "web" || kind === "document" || kind === "data";
    return what
      ? `${t(("what_" + kind) as Key)} ${t("quoted").replace("{x}", () => known.title)}`
      : known.title;
  }
  return web ? t("what_web") : name === "." ? t("whatFiles") : name;
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
}

// imagesWords is how many images are there of those that will be.
function imagesWords({ t, places = [] }: Told): string {
  if (places.length < 2) return t("whatImage");
  const at = Math.min(places.filter((p) => p.image).length + 1, places.length);
  return t("whatImages")
    .replace("{n}", String(at))
    .replace("{all}", String(places.length));
}

// objectOf is what a call of ours is done to, as its input says it.
function objectOf(call: Call, told: Told): string {
  const { t } = told;
  const input = inputOf(call);
  const words = wordsOf(call.name);
  if (call.name === "generate_image") return imagesWords(told);
  if (words.includes("web") && words.includes("search")) {
    const q = text(input.query);
    return q ? `${t("whatWeb")}: ${q}` : t("whatWeb");
  }
  const host = hostOf(text(input.url));
  if (host) return host;
  for (const w of words) if (things[w]) return t(things[w]);
  const path = text(input.path) || text(input.file);
  return path ? fileWords(path, told) : "";
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

// one is what one call is.
function one(call: Call, told: Told): Doing {
  const { t } = told;
  const cut = call.name.indexOf("__");
  if (cut > 0) {
    // an extension's: its server, and the gesture its tool's name says
    const g = gestureOf(call.name.slice(cut + 2));
    const where = capital(call.name.slice(0, cut).replace(/[-_]+/g, " "));
    const at = t(g === "send" ? "whatWith" : "whatIn").replace(
      "{x}",
      () => where,
    );
    return {
      key: g + at,
      words: `${t(g === "look" ? "doing_look_in" : (("doing_" + g) as Key))} ${at}`,
    };
  }
  const g = gestureOf(call.name);
  const what = objectOf(call, told);
  // "Looking at" alone is no words, as a tool that says no gesture
  const none = g === "use" || (!what && g === "look");
  return {
    // a number alone changing is not another thing done
    key: g + (call.name === "generate_image" ? "" : what),
    words: none ? t("working") : `${t(("doing_" + g) as Key)} ${what}`.trim(),
  };
}

// doing is what the calls going on are (writing, the one the model is
// writing), else that it thinks. Several of one kind are said together.
export function doing(
  running: Call[],
  writing: Call | undefined,
  told: Told,
): Doing {
  const { t } = told;
  const calls = running.length ? running : writing ? [writing] : [];
  const last = calls[calls.length - 1];
  if (!last) {
    // a model thinking two minutes reads as stuck (24/12), and some give
    // a page they write only once it is whole: nobody knows meanwhile
    return { key: "think", words: t("doing_think"), later: t("working") };
  }
  const g = gestureOf(last.name);
  const alike = calls.filter((c) => c.name === last.name);
  if (alike.length === calls.length && alike.length > 1 && g === "read") {
    const pages = alike.every((c) => hostOf(text(inputOf(c).url)));
    const files = alike.every((c) => text(inputOf(c).path));
    if (pages || files)
      return {
        key: "read many" + pages,
        words: `${t("doing_read")} ${t(pages ? "noun_page_n" : "noun_file_n").replace("{n}", String(alike.length))}`,
      };
  }
  return one(last, told);
}
