import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { Conversation, Project } from "./types";
import {
  CardMenu,
  ConversationMenu,
  TitleEdit,
  useMenuPlace,
  type CardMenuItem,
  menuArrows,
} from "./ConversationMenu";
import { CreateIcon, creates } from "./create";
import { useI18n, type Key } from "./i18n";
import { settingsTabs, type SettingsTab } from "./Settings";
import { sidebarScreens, type Page, type Screen } from "./state";
import { IconPill } from "./ui";
import { altKeys } from "./keys";
import { mac } from "./desktop";
import { excerpt, shortTitle } from "./titles";
import { api, enc, message, response } from "./api";
import {
  PlacePicker,
  pickWorkspace,
  recentPlaces,
  useFolderDialog,
} from "./PlacePicker";
import {
  GlobeIcon,
  MessageIcon,
  PaletteIcon,
  PlugIcon,
  WorkflowIcon,
  FolderIcon,
  FolderBoxIcon,
  GalleryIcon,
  FileIcon,
  FolderOpenIcon,
  BotIcon,
  ImageIcon,
  DraftingCompassIcon,
  CloudIcon,
  SettingsIcon,
  LogoIcon,
  PanelIcon,
  MoreIcon,
  PinIcon,
  BackIcon,
  ModelsIcon,
  WalletIcon,
  ChannelsIcon,
  ComposioIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronDownIcon,
  SearchIcon,
  PlusIcon,
  EyeOffIcon,
  SquarePenIcon,
} from "./icons";
import { shortcutText } from "./AppMenu";
// FrameControls are the ones at the top left, over the sidebar: they stay
// where they are when the sidebar is closed (the app's menu, the sidebar,
// the browser's back and forward, the history).
export function FrameControls({
  collapsed,
  onToggle,
  canBack,
  canForward,
  menu,
  mode,
  onMode,
  onToggleHover,
  onLeave,
  onEnter,
}: {
  collapsed: boolean;
  onToggle: () => void;
  // the pointer on the toggle, or off it: the closed sidebar shows over
  // the page while it rests there (App.tsx)
  onToggleHover?: (on: boolean) => void;
  // the pointer leaving the bar: the sidebar shown over the page goes,
  // unless it went into it
  onLeave?: (e: React.MouseEvent) => void;
  // the pointer back on the bar: the sidebar shown over the page stays
  onEnter?: () => void;
  canBack: boolean;
  canForward: boolean;
  // menu: the hamburger (AppMenu), where the mark was: the mark stays on
  // the home screen (07/12)
  menu: ReactNode;
  // mode: the chat's or the creator's, as Claude's chat and code beside
  // its arrows (the creator's opens the column wide)
  mode: Mode;
  onMode: (mode: Mode) => void;
}) {
  const { t } = useI18n();
  return (
    // the app's own bar (a landmark: every control of the page is in one)
    <header
      className="frame-controls"
      onMouseLeave={onLeave}
      onMouseEnter={onEnter}
    >
      {menu}
      <button
        className="frame-button frame-toggle"
        aria-label={t(collapsed ? "expand" : "collapse")}
        // closed, resting on it shows the sidebar: no note over it
        data-tip={
          onToggleHover ? undefined : t(collapsed ? "expand" : "collapse")
        }
        data-tip-keys={altKeys("sidebar", mac)}
        aria-expanded={!collapsed}
        onClick={onToggle}
        onMouseEnter={() => onToggleHover?.(true)}
        onMouseLeave={() => onToggleHover?.(false)}
      >
        <PanelIcon size={20} />
      </button>
      <button
        className="frame-button"
        aria-label={t("goBack")}
        data-tip={t("back")}
        data-tip-keys={altKeys("back", mac)}
        disabled={!canBack}
        onClick={() => window.history.back()}
      >
        <ChevronLeftIcon size={16} />
      </button>
      <button
        className="frame-button frame-forward"
        aria-label={t("goForward")}
        data-tip={t("forward")}
        data-tip-keys={altKeys("forward", mac)}
        disabled={!canForward}
        onClick={() => window.history.forward()}
      >
        <ChevronRightIcon size={16} />
      </button>
      <span className="frame-mode">
        <IconPill
          label={t("mode")}
          value={mode}
          options={[
            {
              value: "chat",
              label: t("modeChat"),
              keys: altKeys("chat", mac),
              icon: <MessageIcon size={14} />,
            },
            {
              value: "creator",
              label: t("modeCreator"),
              keys: altKeys("creator", mac),
              icon: <PaletteIcon size={14} />,
            },
          ]}
          onChange={(v) => onMode(v as Mode)}
        />
      </span>
    </header>
  );
}

// Sync is where the work made here is: synced to the account's cloud
// (always, as it is made), catching up after a time offline (only then),
// a sync that failed (a true error: the changes only here), or offline
// with no error (no account yet, as now).
export type Sync = "synced" | "syncing" | "failed" | "offline";
const syncWords: Record<Sync, Key> = {
  synced: "syncSynced",
  syncing: "syncSyncing",
  failed: "syncFailed",
  offline: "syncOffline",
};

// screenIcons: an icon for each screen, the sidebar's and the menu's: one
// missing does not compile.
export const screenIcons: Record<Screen, ReactNode> = {
  connections: <PlugIcon size={16} />,
  extensions: <ComposioIcon size={16} />,
  automations: <BotIcon size={16} />,
  workflows: <WorkflowIcon size={16} />,
  projects: <FolderBoxIcon size={16} />,
  artifacts: <DraftingCompassIcon size={16} />,
  gallery: <GalleryIcon size={16} />,
};

// adds: the screens whose row has a + for a new one, and its words.
const adds: Partial<Record<Screen, Key>> = {
  projects: "newProject",
  automations: "newAutomation",
};

// Mode is the app's: the chat, or the creator's.
export type Mode = "chat" | "creator";
// useCloseMenus closes any open conversation menu when clicking outside it:
// in an artifact's page too, whose clicks are its frame's, never the app's
// (13/12: the title's menu stayed open)
export function useCloseMenus() {
  useEffect(() => {
    const closeAll = (but?: Node) =>
      document
        .querySelectorAll<HTMLDetailsElement>(".conversation-menu[open]")
        .forEach((d) => {
          if (!but || !d.contains(but)) d.open = false;
        });
    const close = (e: MouseEvent) => closeAll(e.target as Node);
    // the window's focus gone into a frame: a click in it
    const framed = () =>
      setTimeout(() => {
        if (document.activeElement instanceof HTMLIFrameElement) closeAll();
      });
    document.addEventListener("click", close);
    window.addEventListener("blur", framed);
    return () => {
      document.removeEventListener("click", close);
      window.removeEventListener("blur", framed);
    };
  }, []);
}
// latest: the chats the app keeps at hand besides the pinned (the open
// one's line, the titles)
export const latest = 12;

// Sidebar is the app's own (a new chat, the screens, one list of the
// places and the chats in none, Settings at the foot) or, in Settings, its
// sections with Back. It is not there at all when closed.
export function Sidebar({
  screen,
  onGo,
  settingsTab,
  onSettingsTab,
  onBack,
  onSettings,
  sync = "offline",
  conversations,
  naming,
  conversation,
  place,
  onOpenChat,
  onSearch,
  onAdd,
  onCreate,
  projects,
  workspaces,
  onPlace,
  nativeUpload = false,
  onDelete,
  onChanged,
  onError,
}: {
  screen: Page;
  onGo: (page: Page, inside?: string[]) => void;
  settingsTab: SettingsTab;
  onSettingsTab: (tab: SettingsTab) => void;
  onBack: () => void;
  onSettings: () => void;
  // sync: where the work made here is (the footer's cloud): offline
  // until there is an account
  sync?: Sync;
  conversations: Conversation[];
  // naming: the chat whose title is being written (its message's for
  // now): a quiet place of a title, not the message
  naming?: string;
  conversation: string;
  // place is the open conversation's project or workspace (even when
  // older than the latest conversations loaded)
  place?: string;
  onOpenChat: (id?: string, project?: string) => void;
  // onSearch opens the app's search: by the keyboard (Enter or Space on
  // the entry) the focus comes back to it on close, as from Ctrl+K
  onSearch: (byKey: boolean) => void;
  // onAdd makes a new one of a screen from its + (a dialog over the page
  // the person is on, or the screen's form)
  // (byKey: from the keyboard, Enter or Space on the +)
  onAdd: (screen: Screen, byKey: boolean) => void;
  // onCreate starts a work of a kind from the Artifacts' + (16/12,
  // Antonio): each kind its own editor, made one at a time; until its
  // editor is, a new session with that Create chosen
  onCreate: (kind: string) => void;
  // projects and workspaces: when they change, the list is read again
  projects: Project[];
  workspaces: Project[];
  // onPlace starts a new chat in a place picked from the title's folder+,
  // a workspace just made with it (16/12)
  onPlace: (id: string, made?: Project) => void;
  // nativeUpload: the desktop window, whose folder dialog the menu offers
  nativeUpload?: boolean;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const canPick = useFolderDialog();
  const places = [...projects, ...workspaces];
  // renaming: the conversation whose title is a field in its row
  const [renaming, setRenaming] = useState("");
  // opened: the places whose chats show, kept; the open chat's is opened
  const [opened, setOpened] = useState<string[]>(() => keptList(openedKey));
  const togglePlace = (id: string) =>
    setOpened((o) => {
      const next = o.includes(id) ? o.filter((x) => x !== id) : [...o, id];
      keepList(openedKey, next);
      return next;
    });
  // pages: how many of sideShown the list shows (Show more, 16/12)
  const [pages, setPages] = useState(1);
  // shut: the list folded under its title, kept
  const [shut, setShut] = useState(() => keptList(shutKey).length > 0);
  const side = useSideList(pages, [conversations, projects, workspaces]);
  const listFocus = useMoreFocus<HTMLElement>(
    side.items.length,
    ":scope > .place, :scope > .conversation-row",
  );
  // the open chat's place opens, its row in sight there (16/12)
  const here =
    place || conversations.find((c) => c.id === conversation)?.project;
  useEffect(() => {
    if (here && !opened.includes(here)) togglePlace(here);
  }, [here]);
  // placeChats: each opened place's last chats, read when it opens and
  // when the app's list changes
  const [placeChats, placeMore] = usePlaceChats(
    opened.filter((id) => side.items.some((it) => it.place?.id === id)),
    conversations,
  );
  // hide takes a line off the sidebar, until it is worked on again
  const hide = (path: string) =>
    api(path, "PATCH", { hidden: true })
      .then(onChanged)
      .catch((e) => onError(message(e)));
  // scrolled: the list has gone under the controls at the top, and a line
  // says so (white on white, it would not show); at rest, none (07/12)
  const [scrolled, setScrolled] = useState(false);
  const onScroll = (e: React.UIEvent<HTMLElement>) =>
    setScrolled(e.currentTarget.scrollTop > 0);
  // the other list (the settings', the app's) starts at its top
  const inSettings = screen === "settings";
  useEffect(() => setScrolled(false), [inSettings]);
  // An icon for each settings section: one missing does not compile.
  const settingsIcons: Record<SettingsTab, ReactNode> = {
    providers: <ModelsIcon size={16} />,
    webSearch: <GlobeIcon size={16} />,
    limits: <WalletIcon size={16} />,
    ringil: <LogoIcon size={16} />,
    channels: <ChannelsIcon size={16} />,
    composio: <ComposioIcon size={16} />,
    general: <SettingsIcon size={16} />,
  };
  if (screen === "settings")
    return (
      <aside className={"sidebar" + (scrolled ? " scrolled" : "")}>
        <nav aria-label={t("settings")} onScroll={onScroll}>
          <NavItem
            label={t("back")}
            icon={<BackIcon size={16} />}
            current={false}
            onClick={onBack}
          />
          {settingsTabs.map((k) => (
            <NavItem
              key={k}
              label={t(k)}
              icon={settingsIcons[k]}
              current={settingsTab === k}
              onClick={() => onSettingsTab(k)}
            />
          ))}
        </nav>
      </aside>
    );
  const inChat = (id: string) => conversation === id && screen === "newChat";
  // chatRow is a chat's row, under its place or (loose) on the list
  const chatRow = (c: Conversation, loose = false) => (
    <div
      key={c.id}
      data-conversation={c.id}
      data-tip-at
      className={"conversation-row " + (inChat(c.id) ? "selected" : "")}
      onContextMenu={openMenu}
    >
      {renaming === c.id ? (
        <TitleEdit
          conversation={c}
          onDone={(changed) => {
            setRenaming("");
            if (changed) onChanged();
            // back to the row, as the menu's choices do
            requestAnimationFrame(() =>
              document
                .querySelector<HTMLElement>(
                  `[data-conversation="${CSS.escape(c.id)}"] > button`,
                )
                ?.focus(),
            );
          }}
          onError={onError}
        />
      ) : (
        <button
          // the title whole, only when the row cuts it (16/12)
          data-tip={
            naming === c.id ? shortTitle(c.title ?? "") : c.title || c.id
          }
          data-tip-cut
          data-tip-side="right"
          aria-current={inChat(c.id) ? "page" : undefined}
          onClick={() => onOpenChat(c.id, c.project)}
        >
          {loose && <MessageIcon size={16} />}
          <RowTitle conversation={c} naming={naming === c.id} />
          {c.pinned && (
            <span className="pin">
              <PinIcon size={14} />
            </span>
          )}
        </button>
      )}
      {(c.has_work || c.has_media) && (
        <span className="made" aria-hidden="true">
          {c.has_work ? <FileIcon size={14} /> : <ImageIcon size={14} />}
        </span>
      )}
      <ConversationMenu
        conversation={c}
        label={t("conversationMenu")}
        summary={<MoreIcon size={16} />}
        onRename={() => setRenaming(c.id)}
        onHide={
          loose ? () => hide(`/v1/conversations/${enc(c.id)}`) : undefined
        }
        onDelete={onDelete}
        onChanged={onChanged}
        onError={onError}
      />
    </div>
  );
  return (
    <aside className={"sidebar" + (scrolled ? " scrolled" : "")}>
      {/* one scroll for the screens and the chats: never a scrollbar at
          half the sidebar's height (05/12) */}
      <div className="sidebar-scroll" onScroll={onScroll}>
        <nav aria-label="Ringil">
          <NavItem
            label={t("newChat")}
            icon={<SquarePenIcon size={16} />}
            current={screen === "newChat" && !conversation}
            keys={shortcutText("N", false)}
            onClick={() => onOpenChat()}
          />
          <NavItem
            label={t("search")}
            icon={<SearchIcon size={16} />}
            keys={shortcutText("K", false)}
            current={false}
            onClick={(e) => onSearch(e.detail === 0)}
          />
          {sidebarScreens.map((s) => (
            <NavItem
              key={s}
              label={t(s)}
              icon={screenIcons[s]}
              current={screen === s}
              onClick={() => onGo(s)}
              add={
                s === "artifacts"
                  ? {
                      label: t("createWithCanvas"),
                      items: creates.map((c) => ({
                        icon: <CreateIcon c={c}>{c.icon(16)}</CreateIcon>,
                        label: t(c.label),
                        onClick: () => onCreate(c.kind),
                      })),
                    }
                  : adds[s] && {
                      label: t(adds[s]),
                      keys:
                        s === "projects" ? shortcutText("P", true) : undefined,
                      onClick: (e) => onAdd(s, e.detail === 0),
                    }
              }
            />
          ))}
        </nav>
        <section
          ref={listFocus.box}
          className="recents side-list"
          aria-label={t("workspaces")}
        >
          <div className="side-head">
            <button
              className="side-title"
              aria-expanded={!shut}
              onClick={() => {
                setShut(!shut);
                keepList(shutKey, shut ? [] : ["shut"]);
              }}
            >
              {t("workspaces")}
              <ChevronDownIcon size={14} />
            </button>
            <PlacePicker
              compact
              value=""
              scratch={false}
              recent={recentPlaces(conversations, places, 3)}
              places={places}
              onChange={(id) => onPlace(id)}
              onFolder={
                canPick && nativeUpload
                  ? () =>
                      void pickWorkspace()
                        .then((made) => made && onPlace(made.id, made))
                        .catch((e) => onError(message(e)))
                  : undefined
              }
            />
          </div>
          {!shut &&
            side.items.map((it) =>
              it.place ? (
                <PlaceRow
                  key={it.place.id}
                  place={it.place}
                  open={opened.includes(it.place.id)}
                  onToggle={() => togglePlace(it.place!.id)}
                  chats={placeChats[it.place.id]}
                  row={(c) => chatRow(c)}
                  onMore={() => placeMore(it.place!.id)}
                  onNew={() => onOpenChat("", it.place!.id)}
                  onPin={() =>
                    api(`/v1/projects/${enc(it.place!.id)}`, "PATCH", {
                      pinned: !it.place!.pinned,
                    })
                      .then(onChanged)
                      .catch((e) => onError(message(e)))
                  }
                  onHide={() => hide(`/v1/projects/${enc(it.place!.id)}`)}
                />
              ) : (
                it.chat && chatRow(it.chat, true)
              ),
            )}
          {!shut && side.items.length < side.total && (
            <button
              className="view-all"
              onClick={() => {
                listFocus.asked();
                setPages(pages + 1);
              }}
            >
              {t("showMore")}
            </button>
          )}
        </section>
      </div>
      <footer>
        <NavItem
          label={t("settings")}
          icon={<SettingsIcon size={16} />}
          current={false}
          onClick={onSettings}
        />
        {/* the account and its cloud, beside the settings (16/12,
            Antonio): the library, the chats and the memory go from the
            PC to the phone through it; its mark says whether the changes
            made here are there too (icons.tsx CloudIcon) */}
        <button
          className="frame-button"
          aria-label={t(syncWords[sync])}
          data-tip={t(syncWords[sync])}
          onClick={onSettings}
        >
          <CloudIcon size={16} state={sync} />
        </button>
      </footer>
    </aside>
  );
}
// NavItem is an entry of the sidebar, its own or the settings': the icon,
// the label, and the current one marked for the eye and for screen readers.
function NavItem({
  label,
  icon,
  keys,
  current,
  onClick,
  add,
}: {
  label: string;
  icon: ReactNode;
  // keys: its shortcut, at the row's right under the pointer (16/12)
  keys?: string;
  current: boolean;
  onClick: (e: React.MouseEvent) => void;
  // add: a + at the row's right to make a new one, shown as the chats'
  // menu is (on hover, on focus); with items, a menu of what to make
  add?:
    | {
        label: string;
        keys?: string; // its shortcut, in its tooltip
        onClick: (e: React.MouseEvent) => void;
      }
    | { label: string; items: CardMenuItem[] };
}) {
  if (add)
    return (
      <div className={"nav-row " + (current ? "selected" : "")}>
        <NavItem
          label={label}
          icon={icon}
          keys={keys}
          current={current}
          onClick={onClick}
        />
        {"items" in add ? (
          <CardMenu
            label={add.label}
            items={add.items}
            icon={<PlusIcon size={16} />}
            className="row-add-menu"
            tipSide="above"
            beside
          />
        ) : (
          <button
            type="button"
            className="row-add"
            aria-label={add.label}
            data-tip={add.label}
            data-tip-keys={add.keys}
            // above: the sidebar is read downward, it covers what was read
            data-tip-side="above"
            onClick={add.onClick}
          >
            <PlusIcon size={16} />
          </button>
        )}
      </div>
    );
  return (
    <button
      className={"nav-item " + (current ? "selected" : "")}
      aria-current={current ? "page" : undefined}
      aria-keyshortcuts={keys
        ?.replace("Ctrl", "Control")
        .replace("⇧", "Shift+")
        .replace("⌘", "Meta+")}
      onClick={onClick}
    >
      {icon}
      <span>{label}</span>
      {keys && (
        <span className="nav-keys" aria-hidden="true">
          {keys}
        </span>
      )}
    </button>
  );
}

// openedKey keeps the places whose chats show.
const openedKey = "ringil.openPlaces";
// shutKey keeps the list folded under its title (16/12).
const shutKey = "ringil.sideShut";
// placeChatsShown: the chats a place shows first, its last; Show more
// adds sideShown, in the sidebar (16/12, Antonio: never another page).
export const placeChatsShown = 5;
// sideShown: the lines the sidebar shows, and Show more adds (16/12,
// Antonio: ten).
export const sideShown = 10;

// keptList is a list kept under key, none where there is none.
function keptList(key: string): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string") : [];
  } catch {
    return [];
  }
}
function keepList(key: string, list: string[]) {
  try {
    localStorage.setItem(key, JSON.stringify(list));
  } catch {
    // no storage: kept for this view only
  }
}

// SideItem is a line of the sidebar's list, as the server gives it: a
// project or a workspace, or a chat in neither.
export type SideItem = { place?: Project; chat?: Conversation };

// useSideList reads the sidebar's list (GET /v1/sidebar: the pinned, then
// the last worked on), pages of sideShown, again when version changes.
function useSideList(pages: number, version: unknown[]) {
  const [side, setSide] = useState<{ items: SideItem[]; total: number }>({
    items: [],
    total: 0,
  });
  useEffect(() => {
    const stop = new AbortController();
    // a page at a time, as the server pages them (its limit is 200)
    const page = (n: number) =>
      response(`/v1/sidebar?offset=${n * sideShown}&limit=${sideShown}`, {
        signal: stop.signal,
      }).then(async (r) => ({
        items: ((await r.json()) ?? []) as SideItem[],
        total: Number(r.headers.get("X-Total-Count") ?? 0),
      }));
    Promise.all(Array.from({ length: pages }, (_, n) => page(n)))
      .then((all) =>
        setSide({
          items: all.flatMap((p) => p.items),
          total: all[all.length - 1].total,
        }),
      )
      .catch(() => {}); // aborted, or the server away: the list as it was
    return () => stop.abort();
  }, [pages, ...version]);
  return side;
}

// openMenu opens a row's menu where it was right-clicked: its own, as the
// ⋯ does (16/12, Antonio).
function openMenu(e: React.MouseEvent<HTMLElement>) {
  const menu = e.currentTarget.querySelector<HTMLDetailsElement>(
    ":scope > .conversation-menu",
  );
  if (!menu) return;
  e.preventDefault();
  menu.open = true;
  // the focus in it, once drawn: its Escape, its arrows (audit 16/12)
  requestAnimationFrame(() =>
    requestAnimationFrame(() =>
      menu.querySelector<HTMLElement>(".menu button")?.focus(),
    ),
  );
}

// usePlaceChats reads each opened place's last chats (and whether it has
// more), again when the app's list changes (a chat moved, renamed, made);
// more(id) shows more of a place's, as the list's Show more.
function usePlaceChats(
  opened: string[],
  version: unknown,
): [
  Record<string, { list: Conversation[]; more: boolean }>,
  (id: string) => void,
] {
  const [chats, setChats] = useState<
    Record<string, { list: Conversation[]; more: boolean }>
  >({});
  // shown: how many of a place's chats show, once more were asked
  const shown = useRef<Record<string, number>>({});
  const read = (id: string, signal?: AbortSignal) =>
    response(
      `/v1/conversations?project=${enc(id)}&limit=${shown.current[id] ?? placeChatsShown}`,
      { signal },
    )
      .then(async (r) => {
        const list = ((await r.json()) ?? []) as Conversation[];
        const total = Number(r.headers.get("X-Total-Count") ?? 0);
        setChats((c) => ({ ...c, [id]: { list, more: total > list.length } }));
      })
      .catch(() => {});
  // more reads that place again, alone, with sideShown more
  const more = (id: string) => {
    shown.current[id] = (shown.current[id] ?? placeChatsShown) + sideShown;
    void read(id);
  };
  useEffect(() => {
    const stop = new AbortController();
    for (const id of opened) void read(id, stop.signal);
    return () => stop.abort();
  }, [opened.join(","), version]);
  return [chats, more];
}

// useMoreFocus keeps the keyboard's place through a Show more: the button
// gone (all shown), the focus goes to the first line it brought, never
// lost to the page (audit 16/12). lines finds a list's lines in it.
function useMoreFocus<T extends HTMLElement>(count: number, lines: string) {
  const box = useRef<T>(null);
  const before = useRef(-1);
  useLayoutEffect(() => {
    const at = before.current;
    if (at < 0 || count <= at) return;
    before.current = -1;
    if (document.activeElement && document.activeElement !== document.body)
      return;
    box.current
      ?.querySelectorAll<HTMLElement>(lines)
      [at]?.querySelector<HTMLElement>("button, a")
      ?.focus();
  }, [count]);
  return { box, asked: () => (before.current = count) };
}

// PlaceRow is a project or a workspace in the sidebar: its icon and name;
// under the pointer, as Cursor's, the icon turns the chevron that opens its
// last chats, and a + at the right starts a new session in it (16/12,
// Antonio). Open, its folder opens and its + stays; the chevron shows
// only under the pointer or the keyboard's focus.
function PlaceRow({
  place,
  open,
  onToggle,
  chats,
  row,
  onMore,
  onNew,
  onPin,
  onHide,
}: {
  place: Project;
  open: boolean;
  onToggle: () => void;
  chats?: { list: Conversation[]; more: boolean };
  row: (c: Conversation) => ReactNode;
  onMore: () => void;
  onNew: () => void;
  onPin: () => void;
  onHide: () => void;
}) {
  const { t } = useI18n();
  const focus = useMoreFocus<HTMLDivElement>(
    chats?.list.length ?? 0,
    ":scope > .conversation-row",
  );
  return (
    <div className="place">
      <div
        className={"place-head" + (open ? " open" : "")}
        onContextMenu={openMenu}
      >
        <button
          className="nav-item side-place"
          aria-expanded={open}
          onClick={onToggle}
        >
          <span className="place-icon">
            {/* a project's box when closed, a folder of one's own's
                folder; open, both open (16/12, Antonio) */}
            {open ? (
              <FolderOpenIcon size={16} />
            ) : place.workspace ? (
              <FolderIcon size={16} />
            ) : (
              <FolderBoxIcon size={16} />
            )}
            <ChevronRightIcon size={16} />
          </span>
          <span className="row-title">{place.name}</span>
          {place.pinned && (
            <span className="pin">
              <PinIcon size={14} />
            </span>
          )}
        </button>
        <button
          className="place-new"
          aria-label={t("newChat")}
          data-tip={t("newChat")}
          onClick={onNew}
        >
          <PlusIcon size={16} />
        </button>
        <PlaceMenu place={place} onPin={onPin} onHide={onHide} />
      </div>
      {open && chats && (
        <div className="place-chats" ref={focus.box}>
          {chats.list.map(row)}
          {chats.more && (
            <button
              className="view-all"
              onClick={() => {
                focus.asked();
                onMore();
              }}
            >
              {t("showMore")}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

// PlaceMenu is a place's menu, opened by a right click on its row (16/12,
// Antonio): pin it, or take it off the sidebar until worked on again. Its
// summary, unseen, is where it opens from: the row's right.
function PlaceMenu({
  place,
  onPin,
  onHide,
}: {
  place: Project;
  onPin: () => void;
  onHide: () => void;
}) {
  const { t } = useI18n();
  const details = useRef<HTMLDetailsElement>(null);
  const [open, setOpen] = useState(false);
  const close = () => {
    if (details.current) details.current.open = false;
  };
  const at = useMenuPlace(details, open, close);
  const choose = (fn: () => void) => () => {
    close();
    fn();
  };
  return (
    <details
      ref={details}
      className="conversation-menu place-menu"
      onToggle={(e) => setOpen(e.currentTarget.open)}
      onKeyDown={(e) => {
        menuArrows(e);
        if (e.key !== "Escape" || !e.currentTarget.open) return;
        e.stopPropagation();
        close();
      }}
    >
      <summary tabIndex={-1} aria-label={t("moreOptions")} />
      {open && (
        <div className="menu placed" style={at}>
          <button onClick={choose(onPin)}>
            <PinIcon size={16} />
            {t(place.pinned ? "unpin" : "pin")}
          </button>
          <button onClick={choose(onHide)}>
            <EyeOffIcon size={16} />
            {t("removeFromSidebar")}
          </button>
        </div>
      )}
    </details>
  );
}

// RowTitle is a chat's title in its row: while it is being written (11/12),
// its message's first ten words, quiet, not the message.
export function RowTitle({
  conversation: c,
  naming,
}: {
  conversation: Conversation;
  naming: boolean;
}) {
  return (
    <span className="row-title" data-cut>
      {naming ? (
        <span className="title-excerpt">{excerpt(c.title ?? "")}</span>
      ) : (
        c.title || c.id
      )}
    </span>
  );
}
