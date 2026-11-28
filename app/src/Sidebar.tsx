import { useEffect, type ReactNode } from "react";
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
} from "./icons";
// Sidebar is the app's own (the screens, a new chat, the conversations
// with their menu, Settings) or, in Settings, its sections with Back.
export function Sidebar({
  collapsed,
  onToggle,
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
}: {
  collapsed: boolean;
  onToggle: () => void;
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
}) {
  const { t } = useI18n();
  // An icon for each screen and each settings section: one missing does
  // not compile.
  const icons: Record<Screen, ReactNode> = {
    connections: <PlugIcon />,
    automations: <ClockIcon />,
    workflows: <WorkflowIcon />,
    projects: <FolderIcon />,
    artifacts: <LayersIcon />,
    agents: <BotIcon />,
  };
  const settingsIcons: Record<SettingsTab, ReactNode> = {
    models: <ModelsIcon />,
    keys: <KeyIcon />,
    limits: <WalletIcon />,
    instructions: <InstructionsIcon />,
    voice: <MicIcon />,
    memory: <MemoryIcon />,
    channels: <ChannelsIcon />,
    composio: <ComposioIcon />,
    hooks: <HooksIcon />,
    state: <ArchiveIcon />,
    appearance: <PaletteIcon />,
  };
  // A conversation's menu closes when one clicks elsewhere.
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
  return (
    <aside className="sidebar">
      <header>
        <span className="brand">
          <Logo size={22} />
          <span className="wordmark nav-label">Ringil Agent</span>
        </span>
        <button
          className="quiet icon-button"
          aria-label={t(collapsed ? "expand" : "collapse")}
          title={t(collapsed ? "expand" : "collapse")}
          aria-expanded={!collapsed}
          onClick={onToggle}
        >
          <PanelIcon />
        </button>
      </header>
      {screen === "settings" ? (
        <>
          <button
            className="new-chat"
            aria-label={t("back")}
            title={t("back")}
            onClick={onBack}
          >
            <BackIcon />
            <span className="nav-label">{t("back")}</span>
          </button>
          <nav aria-label={t("settings")}>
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
        </>
      ) : (
        <>
          <button
            className="new-chat"
            aria-label={t("newChat")}
            onClick={() => onOpenChat()}
            title={t("newChat")}
          >
            <NewChatIcon />
            <span className="nav-label">{t("newChat")}</span>
          </button>
          <nav aria-label="Ringil">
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
          <div className="conversation-list">
            <h2 className="nav-label">{t("conversations")}</h2>
            {conversations.map((c) => (
              <div
                key={c.id}
                className={
                  "conversation-row " +
                  (conversation === c.id && screen === "newChat"
                    ? "selected"
                    : "")
                }
              >
                <button
                  aria-label={c.title || c.id}
                  title={c.title || c.id}
                  aria-current={
                    conversation === c.id && screen === "newChat"
                      ? "page"
                      : undefined
                  }
                  onClick={() => onOpenChat(c.id, c.project)}
                >
                  <span className="nav-label">{c.title || c.id}</span>
                  {c.pinned && (
                    <span className="pin nav-label">
                      <PinIcon size={14} />
                    </span>
                  )}
                </button>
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
                  <summary aria-label={t("edit")} title={t("edit")}>
                    <MoreIcon size={16} />
                  </summary>
                  <div className="menu">
                    <button
                      onClick={() => {
                        onEdit(c);
                      }}
                    >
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
                    <button onClick={() => onDelete(c.id)}>
                      {t("delete")}
                    </button>
                  </div>
                </details>
              </div>
            ))}
          </div>
          <button
            className="settings-nav"
            aria-label={t("settings")}
            title={t("settings")}
            onClick={() => {
              onSettings();
            }}
          >
            <SettingsIcon />
            <span className="nav-label">{t("settings")}</span>
          </button>
        </>
      )}
    </aside>
  );
}
// NavItem is an entry of the sidebar, its own or the settings': the icon,
// the label (only the icon, with a tooltip, when folded), and the current
// one marked for the eye and for screen readers.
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
      aria-label={label}
      title={label}
      className={current ? "selected" : ""}
      aria-current={current ? "page" : undefined}
      onClick={onClick}
    >
      {icon}
      <span className="nav-label">{label}</span>
    </button>
  );
}
