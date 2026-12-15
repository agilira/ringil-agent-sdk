import { useEffect, useState, type ReactNode } from "react";
import type { Conversation, Project } from "./types";
import { ConversationMenu, TitleEdit } from "./ConversationMenu";
import { useI18n, type Key } from "./i18n";
import { settingsTabs, type SettingsTab } from "./Settings";
import { sidebarScreens, type Page, type Screen } from "./state";
import { IconPill } from "./ui";
import { altKeys } from "./keys";
import { mac } from "./desktop";
import { excerpt, shortTitle } from "./titles";
import {
  GlobeIcon,
  MessageIcon,
  PaletteIcon,
  PlugIcon,
  ClockIcon,
  WorkflowIcon,
  FolderIcon,
  BotIcon,
  ImageIcon,
  LayersIcon,
  SettingsIcon,
  PanelIcon,
  MoreIcon,
  PinIcon,
  BackIcon,
  ModelsIcon,
  WalletIcon,
  InstructionsIcon,
  ChannelsIcon,
  ComposioIcon,
  ArchiveIcon,
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  SearchIcon,
  PlusIcon,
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
  history,
  onHistory,
  mode,
  onMode,
}: {
  collapsed: boolean;
  onToggle: () => void;
  canBack: boolean;
  canForward: boolean;
  // menu: the hamburger (AppMenu), where the mark was: the mark stays on
  // the home screen (07/12)
  menu: ReactNode;
  // history: every chat is open; onHistory opens it (14/12: where the
  // Agents were, ours for the workflows, not the person's)
  history: boolean;
  onHistory: () => void;
  // mode: the chat's or the creator's, as Claude's chat and code beside
  // its arrows (the creator's opens the column wide)
  mode: Mode;
  onMode: (mode: Mode) => void;
}) {
  const { t } = useI18n();
  return (
    // the app's own bar (a landmark: every control of the page is in one)
    <header className="frame-controls">
      {menu}
      <button
        className="frame-button frame-toggle"
        aria-label={t(collapsed ? "expand" : "collapse")}
        data-tip={t(collapsed ? "expand" : "collapse")}
        data-tip-keys={altKeys("sidebar", mac)}
        aria-expanded={!collapsed}
        onClick={onToggle}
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
      <button
        className={"frame-button" + (history ? " selected" : "")}
        aria-label={t("chatHistory")}
        data-tip={t("chatHistory")}
        aria-current={history ? "page" : undefined}
        onClick={onHistory}
      >
        <ClockIcon size={16} />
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

// screenIcons: an icon for each screen, the sidebar's and the menu's: one
// missing does not compile.
export const screenIcons: Record<Screen, ReactNode> = {
  connections: <PlugIcon size={16} />,
  extensions: <ComposioIcon size={16} />,
  automations: <BotIcon size={16} />,
  workflows: <WorkflowIcon size={16} />,
  projects: <FolderIcon size={16} />,
  artifacts: <LayersIcon size={16} />,
  gallery: <ImageIcon size={16} />,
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
// latest: the chats the sidebar shows besides the pinned
export const latest = 12;

// Sidebar is the app's own (a new chat, the screens, the recent
// conversations with their menu, Settings at the foot) or, in Settings, its
// sections with Back. It is not there at all when closed.
export function Sidebar({
  screen,
  onGo,
  settingsTab,
  onSettingsTab,
  onBack,
  onSettings,
  conversations,
  naming,
  conversation,
  onOpenChat,
  onSearch,
  onAdd,
  more,
  onAll,
  projects,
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
  conversations: Conversation[];
  // naming: the chat whose title is being written (its message's for
  // now): a quiet place of a title, not the message
  naming?: string;
  conversation: string;
  onOpenChat: (id?: string, project?: string) => void;
  // onSearch opens the app's search: by the keyboard (Enter or Space on
  // the entry) the focus comes back to it on close, as from Ctrl+K
  onSearch: (byKey: boolean) => void;
  // onAdd makes a new one of a screen from its + (a dialog over the page
  // the person is on, or the screen's form)
  // (byKey: from the keyboard, Enter or Space on the +)
  onAdd: (screen: Screen, byKey: boolean) => void;
  // more: chats beyond these, that onAll opens
  more: boolean;
  onAll: () => void;
  // projects: where a conversation can move
  projects: Project[];
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  // renaming: the conversation whose title is a field in its row
  const [renaming, setRenaming] = useState("");
  const [recents, setRecents] = useState(true);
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
    instructions: <InstructionsIcon size={16} />,
    channels: <ChannelsIcon size={16} />,
    composio: <ComposioIcon size={16} />,
    state: <ArchiveIcon size={16} />,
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
                adds[s] && {
                  label: t(adds[s]),
                  keys: s === "projects" ? shortcutText("P", true) : undefined,
                  onClick: (e) => onAdd(s, e.detail === 0),
                }
              }
            />
          ))}
        </nav>
        <div className="recents">
          {conversations.length > 0 && (
            <h2>
              <button
                className="recents-toggle"
                aria-expanded={recents}
                onClick={() => setRecents((r) => !r)}
              >
                {t("recents")}
                <ChevronDownIcon size={12} />
              </button>
            </h2>
          )}
          {recents &&
            conversations.map((c) => (
              <div
                key={c.id}
                data-conversation={c.id}
                data-tip-at
                className={
                  "conversation-row " + (inChat(c.id) ? "selected" : "")
                }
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
                      naming === c.id
                        ? shortTitle(c.title ?? "")
                        : c.title || c.id
                    }
                    data-tip-cut
                    data-tip-side="right"
                    aria-current={inChat(c.id) ? "page" : undefined}
                    onClick={() => onOpenChat(c.id, c.project)}
                  >
                    <span className="row-title" data-cut>
                      {naming === c.id ? (
                        <span className="title-excerpt">
                          {excerpt(c.title ?? "")}
                        </span>
                      ) : (
                        c.title || c.id
                      )}
                    </span>
                    {c.pinned && (
                      <span className="pin">
                        <PinIcon size={14} />
                      </span>
                    )}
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
              </div>
            ))}
          {recents && more && (
            <button
              className={"view-all " + (screen === "chats" ? "selected" : "")}
              aria-current={screen === "chats" ? "page" : undefined}
              onClick={onAll}
            >
              {t("viewAll")}
            </button>
          )}
        </div>
      </div>
      <footer>
        <NavItem
          label={t("settings")}
          icon={<SettingsIcon size={16} />}
          current={false}
          onClick={onSettings}
        />
        {/* the Extensions, beside the settings (16/12: what, installed,
            changes Ringil: voice, Pexels, Hugo...; the Plugins, the
            services' connectors, in the top bar) */}
        <button
          className={
            "frame-button" + (screen === "extensions" ? " selected" : "")
          }
          aria-label={t("extensions")}
          data-tip={t("extensions")}
          aria-current={screen === "extensions" ? "page" : undefined}
          onClick={() => onGo("extensions")}
        >
          <ComposioIcon size={16} />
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
  // menu is (on hover, on focus)
  add?: {
    label: string;
    keys?: string; // its shortcut, in its tooltip
    onClick: (e: React.MouseEvent) => void;
  };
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
