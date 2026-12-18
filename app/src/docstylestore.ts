// docstylestore.ts: a document's style, as its bar and its page see it
//
// The style is the document's .style.json (docstyle, PIANO §3): its
// fonts and their size for every paragraph of a kind, never one by one
// (18/12, Antonio). The bar changes it, the page lays out with it, the
// agent writes it too: read from the server (GET style), changed there
// (PUT style, a merge patch over the version read, a step of the
// person's), read again when the document's steps move.

import { createContext, useContext, useSyncExternalStore } from "react";
import { ApiError, api, enc, response } from "./api";
import { defaultStyle, type Fonts, type Style } from "./docstyle.gen";

// turnEnded is the window's event when an agent's turn ends: the style
// read again then (the agent may have written it, its text unchanged).
export const turnEnded = "ringil:turn-ended";

// StylePatch is a change of the style: a value set, null the default's.
export type StylePatch = { fonts?: { [K in keyof Fonts]?: Fonts[K] | null } };

// Hooks are the page's part in a change: its writing saved first (a
// step of its own), its undo then walking the steps (Ctrl+Z takes the
// style back, as in Docs).
export type StyleHooks = {
  before: () => Promise<void>;
  after: () => void;
};

export type DocStyleStore = {
  style: () => Style;
  set: (patch: StylePatch) => Promise<void>;
  reload: () => Promise<void>;
  hook: (h: StyleHooks | null) => void;
  subscribe: (listen: () => void) => () => void;
};

type Read = { style: Style; version: string };

// docStyleStore is the style of the document id; reads it at once.
export function docStyleStore(id: string): DocStyleStore {
  let style: Style = defaultStyle;
  let version = "";
  let hooks: StyleHooks | null = null;
  let pending = 0;
  // chain: one read or change at a time, in order
  let chain: Promise<void> = Promise.resolve();
  const listeners = new Set<() => void>();
  const tell = () => listeners.forEach((l) => l());
  const path = `/v1/artifacts/${enc(id)}/style`;
  const read = async () => {
    const r = await api<Read>(path);
    version = r.version;
    if (pending === 0 && JSON.stringify(r.style) !== JSON.stringify(style)) {
      style = r.style;
      tell();
    }
  };
  const queue = (f: () => Promise<void>) => {
    chain = chain.then(f, f).catch(() => {});
    return chain;
  };
  const write = async (patch: StylePatch) => {
    if (!version) await read();
    for (let tries = 0; tries < 2; tries++) {
      try {
        const r = await response(path, {
          method: "PUT",
          headers: { "If-Match": version, "Content-Type": "application/json" },
          body: JSON.stringify(patch),
        });
        version = ((await r.json()) as { version: string }).version;
        return;
      } catch (e) {
        // the agent wrote meanwhile: its style read, the change put over
        // it (a value set is the same whatever was there)
        if (!(e instanceof ApiError && e.status === 409) || tries > 0) throw e;
        await read();
      }
    }
  };
  const store: DocStyleStore = {
    style: () => style,
    set(patch) {
      // the page at once, the file after
      style = merged(style, patch);
      tell();
      pending++;
      return queue(async () => {
        try {
          await hooks?.before();
          await write(patch);
          hooks?.after();
        } finally {
          pending--;
          if (pending === 0) await read().catch(() => {});
        }
      });
    },
    reload: () => queue(read),
    hook(h) {
      hooks = h;
    },
    subscribe(listen) {
      listeners.add(listen);
      return () => listeners.delete(listen);
    },
  };
  void store.reload();
  return store;
}

// merged is style with patch put on it, null the default's.
export function merged(style: Style, patch: StylePatch): Style {
  const fonts: Fonts = { ...style.fonts };
  for (const [k, v] of Object.entries(patch.fonts ?? {}) as [
    keyof Fonts,
    never,
  ][]) {
    fonts[k] = v === null ? (defaultStyle.fonts?.[k] as never) : v;
  }
  return { ...style, fonts };
}

// DocStyle is the style store of the document shown (none: a bar alone,
// as in its tests, shows the default).
export const DocStyle = createContext<DocStyleStore | null>(null);

const fixed = () => defaultStyle;
const none = () => () => {};

// useDocStyle is the style of the document shown.
export function useDocStyle(): Style {
  const s = useContext(DocStyle);
  return useSyncExternalStore(
    s?.subscribe ?? none,
    s?.style ?? fixed,
    s?.style ?? fixed,
  );
}

// TypeSizes are the sizes a page's text takes, in points.
export type TypeSizes = {
  body: number;
  h1: number;
  h2: number;
  h3: number;
  code: number;
};

// sizesOf is the sizes of fonts (docstyle/style.go says the rule): the
// main title's sets the others', 80% and 70% of it, the smaller ones as
// the third, none under the body (18/12, Antonio); without one of their
// own, the titles and code follow the body (5/3, 7/8: 20 and 10.5 over
// 12).
export function sizesOf(fonts: Fonts | undefined): TypeSizes {
  const body = fonts?.size || 12;
  const h1 = Math.max(body, fonts?.heading_size || (body * 5) / 3);
  const round = (n: number) => Math.round(n * 100) / 100;
  return {
    body,
    h1: round(h1),
    h2: round(Math.max(body, h1 * 0.8)),
    h3: round(Math.max(body, h1 * 0.7)),
    code: round(fonts?.code_size || body * 0.875),
  };
}

export type Space = { before: boolean; after: boolean };

// spaceOf is where a paragraph has its space (docstyle: fonts.paragraphs,
// after it when unsaid).
export function spaceOf(p: string | undefined): Space {
  const at = p || "after";
  return {
    before: at === "before" || at === "both",
    after: at === "after" || at === "both",
  };
}

// paragraphsOf is spaceOf's way back; the default, after, unsaid (null).
export function paragraphsOf({ before, after }: Space) {
  if (before && after) return "both";
  if (before) return "before";
  if (after) return null;
  return "none";
}
