// pages.tsx: a list searched and read a page at a time
//
// The lists to choose from and the search (26/12, Antonio: with long lists
// the app froze): a first page is drawn, the next as its end comes near.
// The search looks in all of them, drawn or not.

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { message } from "./api";

// pageSize is a page's rows; served the most of them a server's list gives.
export const pageSize = 50;
const served = (size: number) => Math.min(size, 200);

export type Page<T> = { rows: T[]; next?: number };
// Ask is which rows: size of them from from.
export type Ask = { from: number; size: number; signal: AbortSignal };
// Find gives the rows that have the words, at once or from the server.
export type Find<T> = (words: string, ask: Ask) => Page<T> | Promise<Page<T>>;

// pageOf is a page of a list the app has whole.
export function pageOf<T>(list: T[], { from, size }: Ask): Page<T> {
  const end = from + size;
  return {
    rows: list.slice(from, end),
    next: end < list.length ? end : undefined,
  };
}

// pageFrom is a page the server gave, all of got: a full one has a next.
export function pageFrom<G, T>(
  got: G[],
  { from, size }: Ask,
  as: (g: G) => T,
): Page<T> {
  return {
    rows: got.map(as),
    next: got.length < served(size) ? undefined : from + served(size),
  };
}

// pageQuery is what a server's list is asked for a page of it.
export const pageQuery = (words: string, { from, size }: Ask) =>
  `offset=${from}&limit=${served(size)}&q=${encodeURIComponent(words)}`;

// End is what PageEnd is told of a list: answer is another at each answer.
type End = {
  next?: number;
  failed: string;
  answer: unknown;
  grow: () => boolean;
};

type Got<T> = Page<T> & { find: Find<T>; words: string; failed: string };

// usePages is the list as far as it was read. The rows before stay until
// the new words' are here (settled); find changed, the words the same (a
// project linked), as many rows are read again: the list never jumps.
export function usePages<T extends { id: string }>(
  find: Find<T>,
  words: string,
) {
  const [got, setGot] = useState<Got<T>>();
  const last = useRef(got);
  last.current = got;
  const asking = useRef<AbortController>(undefined);
  const busy = useRef(false);

  function ask(stop: AbortController, from: number, size: number, before: T[]) {
    busy.current = true;
    const answer = (p: Page<T>, failed = "") => {
      if (stop.signal.aborted) return;
      busy.current = false;
      const has = new Set(before.map((r) => r.id));
      const rows = [...before, ...p.rows.filter((r) => !has.has(r.id))];
      setGot({ find, words, rows, next: p.next, failed });
    };
    const page = find(words, { from, size, signal: stop.signal });
    if (page instanceof Promise)
      page.then(answer, (e) =>
        // the rows read stay, and what failed can be asked again
        answer({ rows: [], next: from || undefined }, message(e)),
      );
    else answer(page);
  }
  useLayoutEffect(() => {
    const stop = new AbortController();
    asking.current = stop;
    const was = last.current;
    const kept = was?.words === words ? was.rows.length : 0;
    ask(stop, 0, Math.max(pageSize, kept), []);
    return () => stop.abort();
  }, [find, words]);

  const settled = got?.find === find && got.words === words;
  // grow reads the next page; false: there is none
  const grow = () => {
    if (!settled || got.next === undefined) return false;
    if (!busy.current && asking.current)
      ask(asking.current, got.next, pageSize, got.rows);
    return true;
  };
  const failed = got?.failed ?? "";
  const end: End = { next: got?.next, failed, answer: got, grow };
  return { rows: got?.rows, settled, end };
}

// PageEnd is the end of what is drawn: near the sight of the list it is
// the last child of, the next page is read. Looked at again at each answer
// (a page may show nothing); one that failed, a while after. Nothing where
// there is none.
const again = 3000;
export function PageEnd({ next, failed, answer, grow }: End) {
  const end = useRef<HTMLSpanElement>(null);
  const growing = useRef(grow);
  growing.current = grow;
  useEffect(() => {
    const el = end.current;
    if (!el) return;
    const seen = new IntersectionObserver(
      (es) => {
        if (es.some((e) => e.isIntersecting)) growing.current();
      },
      { root: el.parentElement, rootMargin: "300px" },
    );
    const wait = setTimeout(() => seen.observe(el), failed ? again : 0);
    return () => {
      clearTimeout(wait);
      seen.disconnect();
    };
  }, [answer, failed]);
  return next === undefined ? null : (
    <span ref={end} className="page-end" aria-hidden="true" />
  );
}

const fold = (s: string) =>
  s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

// matches: every word of q is in text, case and accents aside, as the
// server searches (internal/match).
export function matches(text: string, q: string) {
  const hay = fold(text);
  return fold(q)
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => hay.includes(w));
}
