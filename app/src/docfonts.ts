// docfonts.ts: the typefaces a document may take, and their loading
//
// The computer's own and Google Fonts' whole catalog (18/12, Antonio),
// listed by the server (GET /v1/fonts). Ringil's own are in the app
// (fonts.css); the computer's the browser finds by their name; Google's
// come from the server, which fetches each once and keeps it
// (fonts/cache.go): the whole family when a document takes it, its name
// alone for a picker's preview, when its row stays in view.

import { useEffect, useRef, useState } from "react";
import { api, enc } from "./api";

export type FontKind = "sans" | "serif" | "mono" | "display" | "handwriting";

export type FontFamily = {
  name: string;
  kind?: FontKind;
  source: "app" | "system" | "google";
};

export type FontList = { system: FontFamily[]; google: FontFamily[] };

// Ringil's own (fonts.css): never fetched
const own: FontFamily[] = [
  { name: "Google Sans", kind: "sans", source: "app" },
  { name: "Google Sans Code", kind: "mono", source: "app" },
  { name: "Atkinson Hyperlegible Next", kind: "sans", source: "app" },
  { name: "OpenDyslexic", kind: "sans", source: "app" },
];
const ownNames = new Set(own.map((f) => f.name));

let listing: Promise<FontList> | null = null;

// fontList is the typefaces, read once: the computer's (Ringil's own
// among them, as the app has them), then Google's, most used first; a
// family both the computer's and Google's is the computer's.
export function fontList(): Promise<FontList> {
  listing ??= api<FontList>("/v1/fonts")
    .then((r) => {
      const system = [
        ...own,
        ...r.system.filter((f) => !ownNames.has(f.name)),
      ].map((f) => ({ ...f, kind: f.kind || undefined }));
      const local = new Set(system.map((f) => f.name));
      return {
        system,
        google: r.google.filter((f) => !local.has(f.name)),
      };
    })
    .catch((e) => {
      listing = null; // asked again next time
      throw e;
    });
  return listing;
}

// useFontList is the typefaces, null until read.
export function useFontList(): FontList | null {
  const [list, setList] = useState<FontList | null>(null);
  useEffect(() => {
    let gone = false;
    fontList()
      .then((l) => !gone && setList(l))
      .catch(() => !gone && setList({ system: own, google: [] }));
    return () => {
      gone = true;
    };
  }, []);
  return list;
}

// find is the family of that name in list.
export function find(list: FontList | null, name: string) {
  return (
    list?.system.find((f) => f.name === name) ??
    list?.google.find((f) => f.name === name) ??
    own.find((f) => f.name === name)
  );
}

// linked: the stylesheets asked for, each loading or loaded; one that
// failed (offline) leaves, asked again next time
const linked = new Map<string, Promise<void>>();

function link(href: string): Promise<void> {
  let p = linked.get(href);
  if (p) return p;
  const el = document.createElement("link");
  el.rel = "stylesheet";
  el.href = href;
  p = new Promise<void>((ok, fail) => {
    el.onload = () => ok();
    el.onerror = () => {
      linked.delete(href);
      el.remove();
      fail(new Error("font not reached"));
    };
  });
  p.catch(() => {}); // a caller says it; none, nothing unhandled
  linked.set(href, p);
  document.head.appendChild(el);
  return p;
}

const cssOf = (name: string) => `/v1/fonts/css?family=${enc(name)}`;

// loadFamily resolves when a family a document takes is in, for a
// text: Google's fetched from the server first; after a while, as it
// is (the page then goes on with what stands in for it).
export async function loadFamily(list: FontList | null, name: string) {
  const f = find(list, name);
  const wait = (async () => {
    if (f?.source === "google") await link(cssOf(name));
    const faces = await document.fonts.load(`16px ${quoted(name)}`, name);
    if (f?.source !== "google" || faces.length > 0) loadedNames.add(name);
  })().catch(() => {});
  await Promise.race([wait, new Promise((r) => setTimeout(r, 5000))]);
}

// loadedNames: the families a page has in (loadFamily)
const loadedNames = new Set<string>();

// isLoaded: a family is in, or is no Google one to fetch (document.fonts
// .check says yes for a family not defined yet: no use here)
export function isLoaded(list: FontList | null, name: string) {
  return loadedNames.has(name) || find(list, name)?.source !== "google";
}

// useLoadedFonts is the typefaces a page shows: the document's, each
// once it is in (18/12, Antonio: the page never jumps to a stand-in and
// back); a change, once in, is put on the page by onSwap (to fade the
// page from the one to the other), the first ones at once.
export function useLoadedFonts(
  list: FontList | null,
  names: { body?: string; headings?: string; code?: string },
  onSwap: (put: () => void) => void,
) {
  const [shown, setShown] = useState(names);
  const key = `${names.body}\n${names.headings}\n${names.code}`;
  const first = useRef(true);
  const swap = useRef(onSwap);
  swap.current = onSwap;
  useEffect(() => {
    if (!list) return;
    let gone = false;
    const all = [names.body, names.headings, names.code].filter(
      (n): n is string => !!n,
    );
    void Promise.all(all.map((n) => loadFamily(list, n))).then(() => {
      if (gone) return;
      const put = () => !gone && setShown(names);
      if (first.current) put();
      else swap.current(put);
      first.current = false;
    });
    return () => {
      gone = true;
    };
    // the names, as one key
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, key]);
  return list ? shown : names;
}

// shown: the families whose preview is in, by name: the CSS family to
// write it in
const shown = new Map<string, string>();

// faceOf is the CSS family a picker's row writes its name in now: the
// family itself (the computer's, Ringil's), its preview once in;
// undefined until then.
export function faceOf(f: FontFamily): string | undefined {
  return f.source === "google" ? shown.get(f.name) : f.name;
}

// previewOf loads a family's preview, its name alone in it (the whole
// family, when a document has it already): the CSS family once in; a
// failure at once when the server cannot have it (offline).
export async function previewOf(f: FontFamily): Promise<string> {
  const known = faceOf(f);
  if (known) return known;
  if (Date.now() - (missed.get(f.name) ?? -Infinity) < retry)
    throw new Error("font not reached");
  const whole = linked.has(cssOf(f.name));
  const family = whole ? f.name : `${f.name} preview`;
  try {
    await link(whole ? cssOf(f.name) : `${cssOf(f.name)}&preview`);
    await loaded(family, f.name);
  } catch (e) {
    missed.set(f.name, Date.now());
    throw e;
  }
  shown.set(f.name, family);
  return family;
}

// missed: when a family's preview could not be had (offline; a font
// with no Latin letters for its name, Chenla), asked again after retry
const missed = new Map<string, number>();
const retry = 30000;

// loaded resolves when family's face for text is in: its stylesheet is,
// its file is asked for now (a few tries while the browser takes it).
async function loaded(family: string, text: string) {
  for (let i = 0; i < 12; i++) {
    const faces = await document.fonts
      .load(`16px ${quoted(family)}`, text)
      .catch(() => []);
    if (faces.length) return;
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error("font not loaded");
}

// fallbacks: what stands in for a family of a kind while it loads, or
// where it is missing (a document from another computer)
const fallbacks: Record<FontKind, string> = {
  sans: `"Google Sans", ui-sans-serif, system-ui, sans-serif`,
  serif: `ui-serif, Georgia, serif`,
  mono: `"Google Sans Code", ui-monospace, monospace`,
  display: `"Google Sans", ui-sans-serif, system-ui, sans-serif`,
  handwriting: `"Google Sans", ui-sans-serif, cursive`,
};

// stack is the CSS font-family of name, a family of kind (sans when not
// known), with what stands in for it.
export function stack(name: string, kind: FontKind = "sans") {
  return `${quoted(name)}, ${fallbacks[kind]}`;
}

export function quoted(name: string) {
  return `"${name.replace(/["\\]/g, "")}"`;
}

// popularNames: the typefaces people know, in Google's order of use,
// first in a list (18/12, Antonio: as Docs', a list of known names, not
// the most fetched: those are Noto's for Japanese)
export const popularNames = [
  "Inter",
  "Roboto",
  "Open Sans",
  "Montserrat",
  "Lato",
  "Poppins",
  "Playfair Display",
  "Merriweather",
  "Lora",
  "Source Sans 3",
  "Nunito",
  "Raleway",
  "Work Sans",
  "DM Sans",
  "Libre Baskerville",
  "EB Garamond",
  "PT Serif",
  "Noto Serif",
  "Oswald",
  "Rubik",
  "JetBrains Mono",
  "Fira Code",
  "Source Code Pro",
  "IBM Plex Mono",
];
