// pages.tsx: every list that can grow, read and drawn a page at a time
//
// 26/12, Antonio: with long lists the app froze. A first page is drawn, the
// next as its end comes near (PageEnd), or asked for where more of the page
// comes under it (PageMore). What is asked (its words, its order) is asked
// of all of it, drawn or not. No screen has a way of its own: a test
// (pages.whole.test.ts) stops one that reads a list whole.

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { opens } from "./actions";
import { message } from "./api";
import { useI18n } from "./i18n";

// pageSize is a page's rows. A server's list is asked one more than it
// draws, to know whether another page follows; it gives 200 at most.
export const pageSize = 50;
const served = (size: number) => Math.min(size, 199);

export type Page<T> = { rows: T[]; next?: number };
// Ask is which rows: size of them from from.
export type Ask = { from: number; size: number; signal: AbortSignal };
// Find gives the rows of what is asked (the words, or a whole query of the
// server's: its order, its type), at once or from the server.
export type Find<T> = (what: string, ask: Ask) => Page<T> | Promise<Page<T>>;

// pageOf is a page of a list the app has whole.
export function pageOf<T>(list: T[], { from, size }: Ask): Page<T> {
  const end = from + size;
  return {
    rows: list.slice(from, end),
    next: end < list.length ? end : undefined,
  };
}

// pageFrom is a page of the server's, got: asked with pageAsk.
export function pageFrom<G, T>(
  got: G[],
  { from, size }: Ask,
  as: (g: G) => T,
): Page<T> {
  const n = served(size);
  return {
    rows: got.slice(0, n).map(as),
    next: got.length > n ? from + n : undefined,
  };
}

// pageAsk is the page in the server's words; pageQuery with the words too.
export const pageAsk = ({ from, size }: Ask) =>
  `offset=${from}&limit=${served(size) + 1}`;
export const pageQuery = (words: string, ask: Ask) =>
  `${pageAsk(ask)}&q=${encodeURIComponent(words)}`;

// End is what PageEnd is told of a list: answer is another at each answer.
type End = {
  next?: number;
  failed: string;
  answer: unknown;
  grow: () => boolean;
};

type Got<T> = Page<T> & { find: Find<T>; what: string; failed: string };

// reads are a list's, one at a time: what is asked now, the read on its
// way, and what is to be done after it.
type Reads<T> = {
  find: Find<T>;
  what: string;
  stop: AbortController;
  busy: boolean;
  // stale: the rows changed since it was asked: asked anew
  stale: boolean;
  again: boolean;
  more: boolean;
  retryAgain: boolean;
};

// joined are rows and those after them: one added meanwhile moves the rest
// a place, and is never there twice.
function joined<T extends { id: string }>(rows: T[], more: T[]) {
  const has = new Set(rows.map((x) => x.id));
  return [...rows, ...more.filter((x) => !has.has(x.id))];
}

// within is stop's signal, ended too when the server does not answer in
// time (why says it): a list never waits for ever.
const answered = 30_000;
function within(stop: AbortSignal, why: string) {
  const one = new AbortController();
  const stopped = () => one.abort();
  stop.addEventListener("abort", stopped);
  const late = setTimeout(() => one.abort(new Error(why)), answered);
  const end = () => {
    clearTimeout(late);
    stop.removeEventListener("abort", stopped);
  };
  return { signal: one.signal, end };
}

// usePages is the list as far as it was read. The rows before stay until
// those of what is asked now are here (settled); read again (find changed,
// or again), as many rows are: the list never jumps. again, change and grow
// are of what is asked now, whenever they are called (after a slow upload,
// the order changed meanwhile: audit 26/12).
export function usePages<T extends { id: string }>(
  find: Find<T>,
  what: string,
) {
  const [got, setGot] = useState<Got<T>>();
  const { t } = useI18n();
  const last = useRef(got);
  const reads = useRef<Reads<T>>(undefined);
  const put = (g: Got<T>) => {
    last.current = g;
    setGot(g);
  };
  // here is what is read of what is asked now, nothing of what was before
  const here = () =>
    last.current?.what === reads.current?.what ? last.current : undefined;

  // read is size rows from from, in as many pages as the server needs
  function read(from: number, size: number, before: T[]) {
    const r = reads.current!;
    const { find, what, stop } = r;
    const done = (p: Page<T>, failed = "") => {
      if (stop.signal.aborted) return;
      if (r.stale) {
        r.stale = r.busy = false;
        if (from === 0) r.again = true;
        else r.more = true;
        return run();
      }
      put({ find, what, rows: joined(before, p.rows), next: p.next, failed });
      r.busy = false;
      // failed: not tried again at once, but what else was asked is done
      if (failed) r.more = false;
      else r.retryAgain = false;
      run();
    };
    // failed: what was read stays, and can be asked again
    const fail = (e: unknown) => {
      if (stop.signal.aborted) return;
      const was = here();
      before = [];
      r.stale = false;
      if (from === 0) r.retryAgain = true;
      done(
        { rows: was?.rows ?? [], next: was ? was.next : 0 },
        message(e) || "error",
      );
    };
    const step = (at: number, rows: T[]) => {
      const { signal, end } = within(stop.signal, t("serverTimeout"));
      const left = { from: at, size: from + size - at, signal };
      const gave = (p: Page<T>) => {
        if (stop.signal.aborted) return;
        const all = joined(rows, p.rows);
        if (
          p.next !== undefined &&
          p.next > at &&
          p.next < from + size &&
          !r.stale
        )
          step(p.next, all);
        else done({ rows: all, next: p.next });
      };
      const page = find(what, left);
      if (page instanceof Promise) page.finally(end).then(gave).catch(fail);
      else {
        end();
        gave(page);
      }
    };
    r.busy = true;
    step(from, []);
  }
  // run does what is to be done, once nothing is on its way
  function run() {
    const r = reads.current;
    if (!r || r.busy) return;
    const was = here();
    if (r.again || !was) {
      r.again = false;
      return read(
        0,
        Math.max(pageSize, was?.next ?? was?.rows.length ?? 0),
        [],
      );
    }
    if (!r.more) return;
    r.more = false;
    if (was.next !== undefined) read(was.next, pageSize, was.rows);
  }
  useLayoutEffect(() => {
    const stop = new AbortController();
    reads.current = {
      find,
      what,
      stop,
      busy: false,
      stale: false,
      again: true,
      more: false,
      retryAgain: false,
    };
    run();
    return () => {
      stop.abort();
      reads.current = undefined;
    };
  }, [find, what]);

  // again reads what is read of the list anew
  const again = () => {
    if (reads.current) reads.current.again = true;
    run();
  };
  // grow reads the next page; false: there is none
  const grow = () => {
    const r = reads.current;
    if (!r) return false;
    if (r.retryAgain) {
      r.retryAgain = false;
      r.again = true;
      run();
      return true;
    }
    if (here()?.next === undefined) return false;
    r.more = true;
    run();
    return true;
  };
  // change makes the rows drawn as the server has them now (one renamed,
  // one deleted: the rest a place back). All of them gone, the next come.
  const change = (as: (rows: T[]) => T[]) => {
    const was = here();
    if (!was) return again();
    const rows = as(was.rows);
    const gone = was.rows.length - rows.length;
    const next =
      was.next === undefined ? undefined : Math.max(0, was.next - gone);
    put({ ...was, rows, next });
    if (reads.current?.busy) reads.current.stale = true;
    if (!rows.length) grow();
  };
  const settled = got?.find === find && got.what === what;
  const failed = got?.failed ?? "";
  const end: End = { next: got?.next, failed, answer: got, grow };
  return { rows: got?.rows, settled, end, again, change };
}

// scroller is what el scrolls in, null the window.
function scroller(el: HTMLElement): HTMLElement | null {
  for (let x = el.parentElement; x; x = x.parentElement)
    if (/auto|scroll/.test(getComputedStyle(x).overflowY)) return x;
  return null;
}

// PageEnd is the end of what is drawn: near the sight of what it
// scrolls in, the next page is read. Looked at again at each answer
// (a page may show nothing); one that failed, a while after. Nothing where
// there is none.
const later = 3000;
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
      { root: scroller(el), rootMargin: "600px" },
    );
    const wait = setTimeout(() => seen.observe(el), failed ? later : 0);
    return () => {
      clearTimeout(wait);
      seen.disconnect();
    };
  }, [answer, failed]);
  return next === undefined ? null : (
    <span ref={end} className="page-end" aria-hidden="true" />
  );
}

// PageMore is the end of a list with more of its page under it: the next
// page is asked for, what is under stays in reach. The first one failed,
// it asks it again.
export function PageMore({ next, failed, grow }: End) {
  const { t } = useI18n();
  return next === undefined && !failed ? null : (
    <button {...opens()} type="button" className="view-all" onClick={grow}>
      {t(failed ? "tryAgain" : "showMore")}
    </button>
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
