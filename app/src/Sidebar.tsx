import { useEffect, useState, type ReactNode } from "react";
import { api, enc, message } from "./api";
import type { Conversation } from "./types";
import { useI18n } from "./i18n";
import { settingsTabs, type SettingsTab } from "./Settings";
import { screens, type Page, type Screen } from "./state";
import {
  Logo,
  NewChatIcon,
  PlugIcon,
  ClockIcon,
  WorkflowIcon,
  FolderIcon,
  BotIcon,
  LayersIcon,
  SettingsIcon,
  PanelIcon,
  MoreIcon,
  PinIcon,
  BackIcon,
  ModelsIcon,
  KeyIcon,
  WalletIcon,
  InstructionsIcon,
  MicIcon,
  MemoryIcon,
  ChannelsIcon,
  ComposioIcon,
  HooksIcon,
  ArchiveIcon,
  PaletteIcon,
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
} from "./icons";
// FrameControls are the four at the top left, over the sidebar: they stay
// where they are when the sidebar is closed (the mark, which goes home, the
// sidebar, the browser's back and forward).
export function FrameControls({
  collapsed,
  onToggle,
  canBack,
  canForward,
  onHome,
}: {
  collapsed: boolean;
  onToggle: () => void;
  canBack: boolean;
  canForward: boolean;
  onHome: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="frame-controls">
      <button
        className="frame-button frame-mark"
        aria-label={t("home")}
        title={t("home")}
        onClick={onHome}
      >
        <Logo size={16} />
      </button>
      <button
        className="frame-button frame-toggle"
        aria-label={t(collapsed ? "expand" : "collapse")}
        title={t(collapsed ? "expand" : "collapse")}
        aria-expanded={!collapsed}
        onClick={onToggle}
      >
        <PanelIcon size={20} />
      </button>
      <button
        className="frame-button"
        aria-label={t("goBack")}
        title={t("goBack")}
        disabled={!canBack}
        onClick={() => window.history.back()}
      >
        <ChevronLeftIcon size={16} />
      </button>
      <button
        className="frame-button"
        aria-label={t("goForward")}
        title={t("goForward")}
        disabled={!canForward}
        onClick={() => window.history.forward()}
      >
        <ChevronRightIcon size={16} />
      </button>
    </div>
  );
}
// useCloseMenus closes any open conversation menu when clicking outside it.
export function useCloseMenus() {
  useEffect(() => {
    const close = (e: MouseEvent) =>
      document
        .querySelectorAll<HTMLDetailsElement>(".conversation-menu[open]")
        .forEach((d) => {
          if (!d.contains(e.target as Node)) d.open = false;
        });
    document.addEventListener("click", close);
    return () => document.removeEventListener("click", close);
  }, []);
}
// ConversationMenu is a conversation's menu (rename or move, pin, delete),
// the same in the sidebar's row and in the bar above the chat: only what
// opens it changes.
export function ConversationMenu({
  conversation,
  summary,
  label,
  onEdit,
  onDelete,
  onChanged,
  onError,
}: {
  conversation: Conversation;
  summary: ReactNode;
  // label names a summary without words (an icon); one with words is
  // named by them.
  label?: string;
  onEdit: (c: Conversation) => void;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const c = conversation;
  return (
    <details
      className="conversation-menu"
      onClick={(e) => {
        // a choice made closes the menu
        if ((e.target as Element).closest(".menu button"))
          e.currentTarget.open = false;
      }}
      onKeyDown={(e) => {
        if (e.key !== "Escape") return;
        e.currentTarget.open = false;
        e.currentTarget.querySelector("summary")?.focus();
      }}
    >
      <summary aria-label={label} title={label}>
        {summary}
      </summary>
      <div className="menu">
        <button onClick={() => onEdit(c)}>
          {t("rename")} / {t("moveProject")}
        </button>
        <button
          onClick={() =>
            api(`/v1/conversations/${enc(c.id)}`, "PATCH", {
              pinned: !c.pinned,
            })
              .then(onChanged)
              .catch((e) => onError(message(e)))
          }
        >
          {t(c.pinned ? "unpin" : "pin")}
        </button>
        <button onClick={() => onDelete(c.id)}>{t("delete")}</button>
      </div>
    </details>
  );
}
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
  conversation,
  onOpenChat,
  onEdit,
  onDelete,
  onChanged,
  onError,
  themePill,
}: {
  screen: Page;
  onGo: (page: Page) => void;
  settingsTab: SettingsTab;
  onSettingsTab: (tab: SettingsTab) => void;
  onBack: () => void;
  onSettings: () => void;
  conversations: Conversation[];
  conversation: string;
  onOpenChat: (id?: string, project?: string) => void;
  onEdit: (c: Conversation) => void;
  onDelete: (id: string) => void;
  onChanged: () => void;
  onError: (why: string) => void;
  // themePill is the theme's, at the foot beside Settings.
  themePill: ReactNode;
}) {
  const { t } = useI18n();
  const [recents, setRecents] = useState(true);
  // An icon for each screen and each settings section: one missing does
  // not compile.
  const icons: Record<Screen, ReactNode> = {
    connections: <PlugIcon size={16} />,
    automations: <ClockIcon size={16} />,
    workflows: <WorkflowIcon size={16} />,
    projects: <FolderIcon size={16} />,
    artifacts: <LayersIcon size={16} />,
    agents: <BotIcon size={16} />,
  };
  const settingsIcons: Record<SettingsTab, ReactNode> = {
    models: <ModelsIcon size={16} />,
    keys: <KeyIcon size={16} />,
    limits: <WalletIcon size={16} />,
    instructions: <InstructionsIcon size={16} />,
    folders: <FolderIcon size={16} />,
    voice: <MicIcon size={16} />,
    memory: <MemoryIcon size={16} />,
    channels: <ChannelsIcon size={16} />,
    composio: <ComposioIcon size={16} />,
    hooks: <HooksIcon size={16} />,
    state: <ArchiveIcon size={16} />,
    appearance: <PaletteIcon size={16} />,
  };
  if (screen === "settings")
    return (
      <aside className="sidebar">
        <nav aria-label={t("settings")}>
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
        <footer>{themePill}</footer>
      </aside>
    );
  const inChat = (id: string) => conversation === id && screen === "newChat";
  return (
    <aside className="sidebar">
      <nav aria-label="Ringil">
        <NavItem
          label={t("newChat")}
          icon={<NewChatIcon size={16} />}
          current={screen === "newChat" && !conversation}
          onClick={() => onOpenChat()}
        />
        {screens.map((s) => (
          <NavItem
            key={s}
            label={t(s)}
            icon={icons[s]}
            current={screen === s}
            onClick={() => onGo(s)}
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
              className={"conversation-row " + (inChat(c.id) ? "selected" : "")}
            >
              <button
                title={c.title || c.id}
                aria-current={inChat(c.id) ? "page" : undefined}
                onClick={() => onOpenChat(c.id, c.project)}
              >
                <span className="row-title">{c.title || c.id}</span>
                {c.pinned && (
                  <span className="pin">
                    <PinIcon size={14} />
                  </span>
                )}
              </button>
              <ConversationMenu
                conversation={c}
                label={t("conversationMenu")}
                summary={<MoreIcon size={16} />}
                onEdit={onEdit}
                onDelete={onDelete}
                onChanged={onChanged}
                onError={onError}
              />
            </div>
          ))}
      </div>
      <footer>
        <NavItem
          label={t("settings")}
          icon={<SettingsIcon size={16} />}
          current={false}
          onClick={onSettings}
        />
        {/* beside the settings: the theme, changed seldom */}
        {themePill}
      </footer>
    </aside>
  );
}
// NavItem is an entry of the sidebar, its own or the settings': the icon,
// the label, and the current one marked for the eye and for screen readers.
function NavItem({
  label,
  icon,
  current,
  onClick,
}: {
  label: string;
  icon: ReactNode;
  current: boolean;
  onClick: () => void;
}) {
  return (
    <button
      className={"nav-item " + (current ? "selected" : "")}
      aria-current={current ? "page" : undefined}
      onClick={onClick}
    >
      {icon}
      <span>{label}</span>
    </button>
  );
}
