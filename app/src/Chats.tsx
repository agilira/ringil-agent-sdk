import { useEffect, useRef, useState } from "react";
import { enc, message, response } from "./api";
import { ConversationMenu, TitleEdit } from "./ConversationMenu";
import { useI18n } from "./i18n";
import { MoreIcon } from "./icons";
import { Pages, pageCount, perPage } from "./ui";
import type { Conversation, Project } from "./types";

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
        if (!got.length && page > 1) return setPage(pageCount(n));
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
      <Pages page={page} last={pageCount(total)} onPage={setPage} />
    </>
  );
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
