import { useEffect, useRef, useState } from "react";
import { enc, message, response } from "./api";
import { ConversationMenu, TitleEdit } from "./ConversationMenu";
import { useI18n } from "./i18n";
import { ChevronLeftIcon, ChevronRightIcon, MoreIcon } from "./icons";
import type { Conversation, Project } from "./types";

// perPage: the chats on a page
export const perPage = 20;

// Chats is every chat, beyond the sidebar's latest: searched by title and
// read a page at a time (the server's pages), each with its date and its
// menu. version is the app's list: when it changes (a chat renamed,
// moved, deleted, a new one) the page is read again.
export function Chats({
  version,
  projects,
  onOpen,
  onDelete,
  onChanged,
  onError,
}: {
  version: unknown;
  projects: Project[];
  onOpen: (c: Conversation) => void;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t, language } = useI18n();
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [list, setList] = useState<Conversation[] | null>(null);
  const [total, setTotal] = useState(0);
  const [renaming, setRenaming] = useState("");
  // the words searched: what is typed, once the typing pauses
  const [words, setWords] = useState("");
  const said = useRef("");
  useEffect(() => {
    const later = setTimeout(() => {
      const next = query.trim();
      // other words, other results: from their first page
      if (next !== said.current) {
        said.current = next;
        setWords(next);
        setPage(1);
      }
    }, 250);
    return () => clearTimeout(later);
  }, [query]);
  useEffect(() => {
    const stop = new AbortController();
    const path =
      `/v1/conversations?offset=${(page - 1) * perPage}&limit=${perPage}` +
      (words ? `&q=${enc(words)}` : "");
    response(path, { signal: stop.signal })
      .then(async (r) => {
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        const got = ((await r.json()) ?? []) as Conversation[];
        // a page emptied (its last chat deleted): the one before it
        if (!got.length && page > 1) return setPage(pages(n));
        setTotal(n);
        setList(got);
      })
      .catch((e) => {
        if (!stop.signal.aborted) onError(message(e));
      });
    return () => stop.abort();
  }, [words, page, version]);
  return (
    <>
      <div className="page-header">
        <h1>{t("chats")}</h1>
      </div>
      <input
        type="search"
        className="chats-search"
        placeholder={t("searchChats")}
        aria-label={t("searchChats")}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      {list && !list.length && (
        <p className="muted">{t(words ? "noChatFound" : "empty")}</p>
      )}
      <ul className="chats-list">
        {list?.map((c) => (
          <li
            key={c.id}
            data-conversation={c.id}
            className="conversation-row chats-row"
          >
            {renaming === c.id ? (
              <TitleEdit
                conversation={c}
                onDone={(changed) => {
                  setRenaming("");
                  if (changed) onChanged();
                  // back to the row, as in the sidebar
                  requestAnimationFrame(() =>
                    document
                      .querySelector<HTMLElement>(
                        `.chats-row[data-conversation="${CSS.escape(c.id)}"] > button`,
                      )
                      ?.focus(),
                  );
                }}
                onError={onError}
              />
            ) : (
              <button title={c.title || c.id} onClick={() => onOpen(c)}>
                <span className="row-title">{c.title || c.id}</span>
                <time className="chats-date" dateTime={c.updated}>
                  {when(c.updated, language)}
                </time>
              </button>
            )}
            <ConversationMenu
              conversation={c}
              projects={projects}
              label={t("conversationMenu")}
              summary={<MoreIcon size={16} />}
              onRename={() => setRenaming(c.id)}
              onDelete={onDelete}
              onChanged={onChanged}
              onError={onError}
            />
          </li>
        ))}
      </ul>
      <Pages page={page} last={pages(total)} onPage={setPage} />
    </>
  );
}

// pages is how many pages total chats fill.
function pages(total: number) {
  return Math.max(1, Math.ceil(total / perPage));
}

// Pages are the numbered pages, with the way to the one before and after;
// nothing when there is one.
function Pages({
  page,
  last,
  onPage,
}: {
  page: number;
  last: number;
  onPage: (n: number) => void;
}) {
  const { t } = useI18n();
  // an arrow that ends disabled (the first page, the last) would drop the
  // focus: it goes to the page's number
  function go(n: number, from: HTMLElement) {
    onPage(n);
    if (n === 1 || n === last)
      requestAnimationFrame(() => {
        if (
          document.activeElement === from ||
          document.activeElement === document.body
        )
          from
            .closest(".pages")
            ?.querySelector<HTMLElement>('[aria-current="page"]')
            ?.focus();
      });
  }
  if (last < 2) return null;
  return (
    <nav className="pages" aria-label={t("pages")}>
      <button
        aria-label={t("previousPage")}
        disabled={page === 1}
        onClick={(e) => go(page - 1, e.currentTarget)}
      >
        <ChevronLeftIcon size={16} />
      </button>
      {numbers(page, last).map((n, i) =>
        n === 0 ? (
          <span key={"gap" + i} className="pages-gap" aria-hidden="true">
            …
          </span>
        ) : (
          <button
            key={n}
            aria-current={n === page ? "page" : undefined}
            onClick={() => onPage(n)}
          >
            {n}
          </button>
        ),
      )}
      <button
        aria-label={t("nextPage")}
        disabled={page === last}
        onClick={(e) => go(page + 1, e.currentTarget)}
      >
        <ChevronRightIcon size={16} />
      </button>
    </nav>
  );
}

// numbers are the pages shown: all up to 7, else the first, the last and
// the ones beside the current, 0 for a gap.
export function numbers(page: number, last: number): number[] {
  if (last <= 7) return Array.from({ length: last }, (_, i) => i + 1);
  const from = Math.max(2, Math.min(page - 1, last - 4));
  const to = Math.min(last - 1, Math.max(page + 1, 5));
  const out = [1];
  if (from > 2) out.push(0);
  for (let n = from; n <= to; n++) out.push(n);
  if (to < last - 1) out.push(0);
  out.push(last);
  return out;
}

// when is a chat's date: the time today, the day this year, else the
// day and the year.
export function when(iso: string, language: string, now = new Date()) {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  if (d.toDateString() === now.toDateString())
    return d.toLocaleTimeString(language, {
      hour: "2-digit",
      minute: "2-digit",
    });
  return d.toLocaleDateString(language, {
    day: "numeric",
    month: "short",
    ...(d.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }),
  });
}
