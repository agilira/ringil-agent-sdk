import { Budget } from "./Budget";
import { InstructionsField } from "./InstructionsField";
import { waitForServer, restarted } from "./restart";
import { Channels } from "./Channels";
import { Composio, Folders } from "./SettingsSections";
import { Providers } from "./Providers";
import { SearchProviders } from "./SearchProviders";
import { useEffect, useState } from "react";
import { api, ApiError, enc, message, response, settingsChanged } from "./api";
import type { Settings as SettingsData, Profile } from "./types";
import type { PathSetter } from "./state";
import { useI18n, type Key, type Language } from "./i18n";
import { JsonEditor, useConfirm, RestartControl, Notice } from "./ui";
import { useErrorNote, notify } from "./notify";
import { SelectField } from "./AgentPicker";
import { ChartIcon, ChevronRightIcon, TrashIcon } from "./icons";
// The settings sections, in the order the sidebar lists them.
export const settingsTabs = [
  "providers",
  "webSearch",
  "limits",
  "instructions",
  "folders",
  "channels",
  "composio",
  "hooks",
  "state",
  "general",
] as const satisfies readonly Key[];
export type SettingsTab = (typeof settingsTabs)[number];
// restartTabs are the sections whose changes a restart takes (the folder,
// the chat apps); elsewhere the restart shows when something waits for it.
const restartTabs: SettingsTab[] = ["channels"]; // the folders: their Save restarts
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
  const [confirmDialog, ask] = useConfirm();
  const [data, setData] = useState<SettingsData>();
  const [, setError] = useErrorNote();
  // heading: the page title's place, for a screen that has its own
  const [heading, setHeading] = useState<HTMLDivElement | null>(null);
  const [instructions, setInstructions] = useState("");
  const [restarting, setRestarting] = useState(false);
  const [restarts, setRestarts] = useState(0);
  // a restart from anywhere (the bell too), or a setting saved: read again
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
  const [memories, setMemories] = useState<
    { id: string; content: string; created: string }[]
  >([]);
  const [query, setQuery] = useState("");
  // memoriesRead: the list asked was answered; memoryOff: the memory is
  // off here (--no-memory), and its section is not shown
  const [memoriesRead, setMemoriesRead] = useState(false);
  const [memoryOff, setMemoryOff] = useState(false);
  function reload() {
    api<SettingsData>("/v1/settings")
      .then((s) => {
        setData(s);
      })
      .catch((e) => setError(message(e)));
  }
  function search() {
    api<typeof memories>(`/v1/memories?q=${enc(query)}`)
      .then((m) => {
        setMemories(m ?? []);
        setMemoriesRead(true);
      })
      .catch((e) => {
        if (e instanceof ApiError && e.status === 409) setMemoryOff(true);
        else setError(message(e));
      });
  }
  useEffect(reload, []);
  useEffect(() => {
    setError("");
    if (tab === "instructions")
      api<{ text: string }>("/v1/settings/instructions")
        .then((x) => setInstructions(x.text))
        .catch((e) => setError(message(e)));
    if (tab === "general") search();
  }, [tab]);
  // save says whether it saved: what follows a save (a field emptied) is
  // done only then.
  async function save(path: string, body: unknown): Promise<boolean> {
    setError("");
    try {
      await api(path, "PUT", body); // "saved": api says it
      onRefresh();
      return true;
    } catch (e) {
      setError(message(e));
      return false;
    }
  }
  async function exportState() {
    try {
      const r = await response("/v1/state/export");
      const url = URL.createObjectURL(await r.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = "ringil-state.tar.gz";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      setError(message(e));
    }
  }
  async function importState(file: File) {
    if (!(await ask(t("importConfirm"), t("import"), true))) return;
    setRestarting(true);
    try {
      await response("/v1/state/import", {
        method: "POST",
        headers: { "Content-Type": "application/gzip" },
        body: file,
      });
      await waitForServer(t("serverTimeout"));
      const result = await api<{ ok: boolean; error?: string }>(
        "/v1/state/import",
      );
      if (!result.ok) throw new Error(result.error || t("error"));
      notify("success", t("saved"));
    } catch (e) {
      setError(message(e));
    } finally {
      setRestarting(false);
    }
  }
  return (
    <>
      {confirmDialog}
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
            {/* what the app remembers of the person: theirs to see and to
                remove (07/12); the lens finds them too */}
            {!memoryOff && (
              <section className="surface stack">
                <h2 className="section-title">{t("memories")}</h2>
                <p className="muted">{t("memoriesHelp")}</p>
                <form
                  className="search-memories"
                  onSubmit={(e) => {
                    e.preventDefault();
                    search();
                  }}
                >
                  <input
                    value={query}
                    aria-label={t("search")}
                    placeholder={t("search")}
                    onChange={(e) => setQuery(e.target.value)}
                  />
                  <button>{t("search")}</button>
                </form>
                {memoriesRead && memories.length === 0 && (
                  <p className="muted">{t("noMemories")}</p>
                )}
                {memories.map((m) => (
                  <div className="list-row" key={m.id}>
                    <p>{m.content}</p>
                    <button
                      className="danger-button"
                      type="button"
                      onClick={() =>
                        api(`/v1/memories/${enc(m.id)}`, "DELETE")
                          .then(() => {
                            notify("success", t("removed"));
                            search();
                          })
                          .catch((e) => setError(message(e)))
                      }
                    >
                      <TrashIcon size={16} />
                      {t("forget")}
                    </button>
                  </div>
                ))}
              </section>
            )}
            {/* out of the way, there when wanted: a browser reached from
              another computer (Docker, a server) ends its session here */}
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
        ) : tab === "instructions" ? (
          <form
            className="surface stack"
            onSubmit={(e) => {
              e.preventDefault();
              void save("/v1/settings/instructions", { text: instructions });
            }}
          >
            <InstructionsField
              id="global-instructions"
              label={t("instructions")}
              rows={12}
              value={instructions}
              onChange={setInstructions}
              onError={setError}
              help={t("instructionsHelp")}
            />
            <div className="actions">
              <button className="primary">{t("save")}</button>
            </div>
          </form>
        ) : tab === "channels" ? (
          <Channels profiles={profiles} />
        ) : tab === "hooks" ? (
          <JsonEditor
            path="/v1/settings/hooks"
            title={t("hooks")}
            heading={false}
          />
        ) : tab === "folders" ? (
          <Folders key={restarts} />
        ) : tab === "composio" ? (
          <Composio />
        ) : tab === "state" ? (
          <div className="surface stack">
            <button onClick={exportState}>{t("export")}</button>
            <label>
              {t("import")}
              <input
                type="file"
                accept=".gz,.tgz"
                onChange={(e) => {
                  if (e.target.files?.[0]) void importState(e.target.files[0]);
                  e.target.value = "";
                }}
              />
            </label>
          </div>
        ) : null}
      </section>
    </>
  );
}
