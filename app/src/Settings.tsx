import { Budget } from "./Budget";
import { restarted } from "./restart";
import { Channels } from "./Channels";
import { Composio, NewSessions } from "./SettingsSections";
import { YourRingil } from "./YourRingil";
import { Providers } from "./Providers";
import { SearchProviders } from "./SearchProviders";
import { useEffect, useState } from "react";
import { api, message, settingsChanged } from "./api";
import type { Settings as SettingsData, Profile } from "./types";
import type { PathSetter } from "./state";
import { useI18n, type Key, type Language } from "./i18n";
import { RestartControl, Notice } from "./ui";
import { useErrorNote } from "./notify";
import { SelectField } from "./AgentPicker";
import { inWindow } from "./desktop";
import { ChartIcon, ChevronRightIcon } from "./icons";
// The settings sections, in the order the sidebar lists them.
export const settingsTabs = [
  "providers",
  "webSearch",
  "limits",
  "ringil",
  "channels",
  "composio",
  "general",
] as const satisfies readonly Key[];
export type SettingsTab = (typeof settingsTabs)[number];
// restartTabs are the sections whose changes a restart takes (the chat
// apps); elsewhere the restart shows when something waits for it.
const restartTabs: SettingsTab[] = ["channels"];
export function Settings({
  tab,
  path,
  onPath,
  profiles,
  language,
  onLanguage,
  font,
  onFont,
  wideChat,
  onWideChat,
  onRefresh,
  onNames,
}: {
  tab: SettingsTab;
  // onNames gets a section's names people read, by id, for the breadcrumb
  onNames?: (names: Record<string, string>) => void;
  // path is what is open in the section (a provider), onPath opens another
  path: string[];
  onPath: PathSetter;
  profiles: Profile[];
  language: Language;
  onLanguage: (l: Language) => void;
  // font: the one the person reads in ("" the app's own)
  font: string;
  onFont: (font: string) => void;
  // wideChat: the chat's column wide when the app opens
  wideChat: boolean;
  onWideChat: (wide: boolean) => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const [data, setData] = useState<SettingsData>();
  const [, setError] = useErrorNote();
  // heading: the page title's place, for a screen that has its own
  const [heading, setHeading] = useState<HTMLDivElement | null>(null);
  const [restarting, setRestarting] = useState(false);
  const [restarts, setRestarts] = useState(0);
  // a restart from anywhere, or a setting saved: read again
  useEffect(() => {
    const again = () => {
      setRestarts((n) => n + 1);
      reload();
    };
    window.addEventListener(restarted, again);
    window.addEventListener(settingsChanged, reload);
    return () => {
      window.removeEventListener(restarted, again);
      window.removeEventListener(settingsChanged, reload);
    };
  }, []);
  function reload() {
    api<SettingsData>("/v1/settings")
      .then(setData)
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  useEffect(() => {
    setError("");
  }, [tab]);
  return (
    <>
      <div className="page-header">
        {/* an open provider's screen puts its own title here */}
        <div className="page-title" ref={setHeading}>
          {!(
            (tab === "providers" || tab === "webSearch" || tab === "limits") &&
            path.length > 0
          ) && <h1>{t(tab)}</h1>}
        </div>
        <span className="page-actions">
          {(restartTabs.includes(tab) || data?.restart) && (
            <RestartControl why={data?.restart} />
          )}
          {/* the budget's way to every month's spend (no sign-out here:
              the app on this machine has no login to leave, 05/12) */}
          {tab === "limits" && path.length === 0 && (
            <button
              className="primary icon-text"
              onClick={() => onPath(["spend"])}
            >
              <ChartIcon size={16} />
              {t("viewSpend")}
              <ChevronRightIcon size={16} />
            </button>
          )}
        </span>
      </div>
      {restarting && <Notice kind="info">{t("restarting")}</Notice>}
      <section aria-label={t(tab)}>
        {tab === "general" ? (
          <>
            <div className="surface stack">
              <div className="select-label">
                {t("language")}
                <SelectField
                  name={t("language")}
                  value={language}
                  options={[
                    { value: "en", title: "English" },
                    { value: "it", title: "Italiano" },
                  ]}
                  onChange={(v) => onLanguage(v as Language)}
                />
              </div>
              <div className="select-label">
                {t("font")}
                <SelectField
                  name={t("font")}
                  value={font}
                  options={[
                    { value: "system", title: t("fontSystem") },
                    { value: "", title: t("fontDefault") + " (Google Sans)" },
                    { value: "atkinson", title: "Atkinson Hyperlegible Next" },
                    { value: "opendyslexic", title: "OpenDyslexic" },
                  ]}
                  onChange={onFont}
                />
              </div>
              <div className="select-label">
                {t("chatWidth")}
                <SelectField
                  name={t("chatWidth")}
                  value={wideChat ? "wide" : "normal"}
                  options={[
                    { value: "normal", title: t("chatNormal") },
                    { value: "wide", title: t("chatWide") },
                  ]}
                  onChange={(v) => onWideChat(v === "wide")}
                />
              </div>
            </div>
            <NewSessions onSaved={onRefresh} />
            {/* out of the way, there when wanted: a browser reached from
              another computer (Docker, a server) ends its session here;
              the app's own window has none to end */}
            {!inWindow && (
              <section className="surface stack">
                <h2 className="section-title">{t("session")}</h2>
                <div className="setting-row">
                  <p className="muted">{t("signOutHelp")}</p>
                  <button
                    type="button"
                    onClick={() =>
                      api("/v1/signout", "POST")
                        .then(() =>
                          window.dispatchEvent(
                            new CustomEvent("signedout", { detail: "out" }),
                          ),
                        )
                        .catch((e) => setError(message(e)))
                    }
                  >
                    {t("signout")}
                  </button>
                </div>
              </section>
            )}
          </>
        ) : tab === "providers" ? (
          <Providers
            path={path}
            onPath={onPath}
            heading={heading}
            onNames={onNames}
          />
        ) : tab === "webSearch" ? (
          <SearchProviders
            path={path}
            onPath={onPath}
            heading={heading}
            onNames={onNames}
          />
        ) : tab === "limits" ? (
          <Budget
            path={path}
            onPath={onPath}
            heading={heading}
            onNames={onNames}
            onError={setError}
          />
        ) : tab === "ringil" ? (
          <YourRingil
            memoryOff={!!data?.memory_off}
            restarts={restarts}
            onChanged={() => {
              reload();
              onRefresh();
            }}
            onRestarting={setRestarting}
            onError={setError}
          />
        ) : tab === "channels" ? (
          <Channels profiles={profiles} />
        ) : tab === "composio" ? (
          <Composio />
        ) : null}
      </section>
    </>
  );
}
