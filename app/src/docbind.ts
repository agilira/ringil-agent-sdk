// docbind.ts: a document's bar and its page, bound
//
// The bar sits above the panel, the page in it (Artifacts.tsx): the page
// says here its editor and what is where the person writes (docformat.ts
// reads it), the bar shows it and acts on that editor.

import { createContext, useContext, useSyncExternalStore } from "react";
import type { LexicalEditor } from "lexical";
import { emptyAt, type DocAt } from "./docformat";

// DocBinding is one document's: its editor (null until the page is
// made), what is at the person's place, and who listens.
export type DocBinding = {
  editor: () => LexicalEditor | null;
  at: () => DocAt;
  bind: (editor: LexicalEditor | null) => void;
  show: (at: DocAt) => void;
  subscribe: (listen: () => void) => () => void;
};

export function docBinding(): DocBinding {
  let editor: LexicalEditor | null = null;
  let at: DocAt = emptyAt;
  const listeners = new Set<() => void>();
  const tell = () => listeners.forEach((l) => l());
  return {
    editor: () => editor,
    at: () => at,
    bind(e) {
      editor = e;
      if (!e) at = emptyAt;
      tell();
    },
    show(next) {
      if (!editor || sameAt(at, next)) return;
      at = next;
      tell();
    },
    subscribe(listen) {
      listeners.add(listen);
      return () => listeners.delete(listen);
    },
  };
}

function sameAt(a: DocAt, b: DocAt): boolean {
  return (Object.keys(b) as (keyof DocAt)[]).every((k) => a[k] === b[k]);
}

// DocBind is the binding of the document shown (none: a bar alone, as in
// its tests, shows a page with nothing written yet).
export const DocBind = createContext<DocBinding | null>(null);

// useDocAt is what is at the person's place in the document shown.
export function useDocAt(): DocAt {
  const b = useContext(DocBind);
  return useSyncExternalStore(
    b?.subscribe ?? noSubscribe,
    b?.at ?? noAt,
    b?.at ?? noAt,
  );
}
const noSubscribe = () => () => {};
const noAt = () => emptyAt;
