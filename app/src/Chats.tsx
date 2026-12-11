import { useEffect, useRef, useState } from "react";
import { api, message, response } from "./api";
import { ConversationMenu, TitleEdit } from "./ConversationMenu";
import { useI18n } from "./i18n";
import { Ago } from "./Turns";
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  MoreIcon,
  PinIcon,
  SquarePenIcon,
  TrashIcon,
} from "./icons";
import { Pages, SwitchRow, pageCount, perPage, useConfirm } from "./ui";
import {
  ListTools,
  SelectionBar,
  orders,
  useKept,
  type SelectAction,
} from "./ListTools";
import type { Conversation, Project } from "./types";

// Chats is every chat, beyond the sidebar's latest: read a page at a time
// (the server's pages, sorted there), each with its date and its menu;
// the archived ones apart. Its header as every list's (11/12): the lens,
// the order, the selection and + New session; choosing, the selection's
// bar takes the header's place. version is the app's list: when it
// changes (a chat renamed, moved, deleted, a new one) the page is read
// again.
export function Chats({
  version,
  projects,
  onOpen,
  onNew,
  onSearch,
  onDelete,
  onGone,
  onChanged,
  onError,
}: {
  version: unknown;
  projects: Project[];
  onOpen: (c: Conversation) => void;
  onNew: () => void;
  onSearch: () => void;
  onDelete: (id: string) => void;
  // onGone: these were deleted at once (the open one leaves the chat)
  onGone: (ids: string[]) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const [order, setOrder] = useKept(
    "ringil.chatsSort",
    orders.map((o) => o.value),
    "changed",
  );
  const [page, setPage] = useState(1);
  const [list, setList] = useState<Conversation[] | null>(null);
  const [total, setTotal] = useState(0);
  const [archivedCount, setArchivedCount] = useState(0);
  const [archived, setArchived] = useState(false);
  const showArchived = archived && archivedCount > 0;
  const [renaming, setRenaming] = useState("");
  // choosing: the selection's bar is up; chosen: the ids chosen; all:
  // every one of the list (beyond the page, as Gmail's)
  const [choosing, setChoosing] = useState(false);
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [all, setAll] = useState(false);
  const [confirmDialog, ask] = useConfirm();
  // busy: a change to the chosen is being made (one click, one change)
  const [busy, setBusy] = useState(false);
  // the bar gone, the keyboard goes on from the page's title (its tools
  // come back in its place)
  function endChoosing() {
    setChoosing(false);
    setChosen(new Set());
    setAll(false);
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(".page-header h1")?.focus(),
    );
  }
  // a list of another order, page or kind: nothing of it stays chosen
  function turn(next: () => void) {
    next();
    setChosen(new Set());
    setAll(false);
  }
  // the archive emptied while shown: back to the list, nothing chosen
  useEffect(() => {
    if (archivedCount > 0 || !archived) return;
    setArchived(false);
    setChosen(new Set());
    setAll(false);
  }, [archivedCount, archived]);
  // shownTotal: the count the selection of all was made on; allNow: all
  // as the fetch finds it
  const shownTotal = useRef(0);
  const allNow = useRef(all);
  allNow.current = all;
  useEffect(() => {
    const stop = new AbortController();
    const path =
      `/v1/conversations?sort=${order}&offset=${(page - 1) * perPage}` +
      `&limit=${perPage}` +
      (showArchived ? "&archived=true" : "");
    response(path, { signal: stop.signal })
      .then(async (r) => {
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        const got = ((await r.json()) ?? []) as Conversation[];
        setArchivedCount(Number(r.headers.get("X-Archived-Count") ?? 0));
        // a page emptied (its last chat deleted): the last one there is
        if (!got.length && page > 1) return setPage(pageCount(n));
        setTotal(n);
        setList(got);
        // the list read again (a chat moved, one more): what is chosen is
        // only what shows; all of another count is no longer all
        // (all of the same count: every one of the page, one come up too)
        const here = new Set(got.map((c) => c.id));
        const still = allNow.current && shownTotal.current === n;
        setChosen((was) =>
          still ? here : new Set([...was].filter((id) => here.has(id))),
        );
        if (!still) setAll(false);
        shownTotal.current = n;
      })
      .catch((e) => {
        if (!stop.signal.aborted) onError(message(e));
      });
    return () => stop.abort();
  }, [order, page, showArchived, version]);
  const shown = list ?? [];
  const dateOf = (c: Conversation) =>
    order === "created" ? (c.created ?? c.updated) : c.updated;
  const pageChosen = shown.filter((c) => chosen.has(c.id)).length;
  const count = all ? total : chosen.size;
  function choose(id: string) {
    setAll(false);
    setChosen((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }
  function choosePage(on: boolean) {
    setAll(false);
    setChosen(on ? new Set(shown.map((c) => c.id)) : new Set());
  }
  // act does action to the chosen at once (the server's batch), asked
  // first for a delete; what could not be done is said
  async function act(action: string) {
    if (busy) return;
    if (
      action === "delete" &&
      !(await ask(t("deleteChosenConfirm").replace("{n}", String(count))))
    )
      return;
    setBusy(true);
    const body = all
      ? { action, all: { archived: showArchived } }
      : { action, ids: [...chosen] };
    try {
      const done = await api<{
        ids: string[];
        failed: { id: string }[];
      }>("/v1/conversations/batch", "POST", body);
      if (action === "delete") onGone(done.ids);
      if (done.failed.length)
        onError(t("someNotDone").replace("{n}", String(done.failed.length)));
      endChoosing();
      onChanged();
    } catch (e) {
      // not made: what is chosen stays, to try again
      onError(message(e));
    } finally {
      setBusy(false);
    }
  }
  // pin: the chosen are all pinned already, the action unpins them
  const allPinned =
    !all &&
    chosen.size > 0 &&
    shown.every((c) => !chosen.has(c.id) || c.pinned);
  const actions: SelectAction[] = showArchived
    ? [
        {
          key: "unarchive",
          label: t("restore"),
          icon: <ArchiveRestoreIcon size={18} />,
          onClick: () => void act("unarchive"),
        },
      ]
    : [
        {
          key: "pin",
          label: t(allPinned ? "unpin" : "pin"),
          icon: <PinIcon size={18} />,
          onClick: () => void act(allPinned ? "unpin" : "pin"),
        },
        {
          key: "archive",
          label: t("archive"),
          icon: <ArchiveIcon size={18} />,
          onClick: () => void act("archive"),
        },
      ];
  actions.push({
    key: "delete",
    label: t("delete"),
    icon: <TrashIcon size={18} />,
    onClick: () => void act("delete"),
    danger: true,
  });
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        <h1 tabIndex={-1}>{t("chats")}</h1>
        {!choosing && (
          <ListTools
            searchLabel={t("searchChats")}
            onSearch={onSearch}
            order={order}
            onOrder={(o) =>
              turn(() => {
                setOrder(o);
                setPage(1);
              })
            }
            onSelect={() => {
              setRenaming("");
              setChoosing(true);
            }}
          >
            {/* a grey icon as the list's others (11/12): the sidebar's
                New session is there anyway, the page needs no blue */}
            <button
              type="button"
              className="icon-button"
              aria-label={t("newChat")}
              title={t("newChat")}
              onClick={onNew}
            >
              <SquarePenIcon size={18} />
            </button>
          </ListTools>
        )}
      </div>
      {choosing && (
        <SelectionBar
          count={count}
          pageCount={shown.length}
          pageChosen={pageChosen}
          total={total}
          all={all}
          actions={actions}
          onPage={choosePage}
          onAll={(on) => {
            setAll(on);
            if (!on) setChosen(new Set());
          }}
          onDone={endChoosing}
          busy={busy}
        />
      )}
      {archivedCount > 0 && (
        <SwitchRow
          label={t("archivedChats")}
          on={showArchived}
          onChange={(on) =>
            turn(() => {
              setArchived(on);
              setPage(1);
            })
          }
        />
      )}
      {list && !list.length && <p className="muted">{t("empty")}</p>}
      <ul className={"chats-list" + (choosing ? " choosing" : "")}>
        {shown.map((c) => (
          <li
            key={c.id}
            data-conversation={c.id}
            className={
              "conversation-row chats-row" +
              (choosing && chosen.has(c.id) ? " chosen" : "")
            }
          >
            {choosing && (
              <input
                type="checkbox"
                className="row-check"
                aria-label={c.title || c.id}
                checked={all || chosen.has(c.id)}
                onChange={() => choose(c.id)}
              />
            )}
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
              <button
                title={c.title || c.id}
                tabIndex={choosing ? -1 : undefined}
                onClick={() => (choosing ? choose(c.id) : onOpen(c))}
              >
                {c.pinned && !choosing && (
                  <span className="pin">
                    <PinIcon size={14} />
                  </span>
                )}
                <span className="row-title">{c.title || c.id}</span>
                {/* how long ago, as every list of the app (11/12): of the
                    date the list is sorted by, made else changed */}
                <span className="chats-date">
                  <Ago at={dateOf(c)} />
                </span>
              </button>
            )}
            {!choosing && (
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
            )}
          </li>
        ))}
      </ul>
      <Pages
        page={page}
        last={pageCount(total)}
        onPage={(n) => turn(() => setPage(n))}
      />
    </>
  );
}
