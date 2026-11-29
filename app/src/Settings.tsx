import { waitForServer } from "./restart";
import { Channels } from "./Channels";
import { Composio, Folders, Voice } from "./SettingsSections";
import { useEffect, useState } from "react";
import { api, enc, message, response } from "./api";
import type { Settings as SettingsData, Profile } from "./types";
import { useI18n, type Key, type Language } from "./i18n";
import { ErrorBox, JsonEditor, useConfirm, RestartControl } from "./ui";
// The settings sections, in the order the sidebar lists them.
export const settingsTabs = [
  "models",
  "keys",
  "limits",
  "instructions",
  "folders",
  "voice",
  "memory",
  "channels",
  "composio",
  "hooks",
  "state",
  "appearance",
] as const satisfies readonly Key[];
export type SettingsTab = (typeof settingsTabs)[number];
export function Settings({
  tab,
  profiles,
  language,
  theme,
  onLanguage,
  onTheme,
  onRefresh,
}: {
  tab: SettingsTab;
  profiles: Profile[];
  language: Language;
  theme: string;
  onLanguage: (l: Language) => void;
  onTheme: (s: string) => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const [automatic, setAutomatic] = useState<boolean>();
  useEffect(() => {
    api<{ needed: boolean }>("/v1/signin")
      .then((x) => setAutomatic(!x.needed))
      .catch(() => setAutomatic(false));
  }, []);
  const [data, setData] = useState<SettingsData>();
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [models, setModels] = useState("");
  const [max, setMax] = useState(0);
  const [workflow, setWorkflow] = useState(0);
  const [instructions, setInstructions] = useState("");
  const [provider, setProvider] = useState("");
  const [key, setKey] = useState("");
  const [restarting, setRestarting] = useState(false);
  const [restarts, setRestarts] = useState(0);
  const [memories, setMemories] = useState<
    { id: string; content: string; created: string }[]
  >([]);
  const [query, setQuery] = useState("");
  const [memory, setMemory] = useState("");
  function reload() {
    api<SettingsData>("/v1/settings")
      .then((s) => {
        setData(s);
        setModels((s.models ?? []).join("\n"));
        setMax(s.max_cost ?? 0);
        setWorkflow(s.workflow_cost ?? 0);
        setProvider((p) => p || s.providers[0]?.name || "");
      })
      .catch((e) => setError(message(e)));
  }
  function search() {
    api<typeof memories>(`/v1/memories?q=${enc(query)}`)
      .then((m) => setMemories(m ?? []))
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  useEffect(() => {
    setSaved(false);
    setError("");
    if (tab === "instructions")
      api<{ text: string }>("/v1/settings/instructions")
        .then((x) => setInstructions(x.text))
        .catch((e) => setError(message(e)));
    if (tab === "memory") search();
  }, [tab]);
  // save says whether it saved: what follows a save (a field emptied) is
  // done only then.
  async function save(path: string, body: unknown): Promise<boolean> {
    setError("");
    setSaved(false);
    try {
      await api(path, "PUT", body);
      setSaved(true);
      onRefresh();
      reload();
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
    if (!(await ask(t("importConfirm"), t("import")))) return;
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
      reload();
      onRefresh();
      setSaved(true);
    } catch (e) {
      setError(message(e));
    } finally {
      setRestarting(false);
    }
  }
  const p = data?.providers.find((p) => p.name === provider);
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        <h1>{t(tab)}</h1>
        {/* on one's own computer there is no sign-in, so nothing to sign
            out of: only in a container */}
        {automatic === false && (
          <button
            onClick={() =>
              api("/v1/signout", "POST")
                .then(() => window.dispatchEvent(new Event("signedout")))
                .catch((e) => setError(message(e)))
            }
          >
            {t("signout")}
          </button>
        )}
      </div>
      <ErrorBox error={error} />
      <p role="status">
        {restarting ? t("restarting") : saved ? t("saved") : ""}
      </p>
      <section aria-label={t(tab)}>
        {tab === "appearance" ? (
          <div className="surface stack">
            <label>
              {t("language")}
              <select
                value={language}
                onChange={(e) => onLanguage(e.target.value as Language)}
              >
                <option value="en">English</option>
                <option value="it">Italiano</option>
              </select>
            </label>
            <label>
              {t("theme")}
              <select value={theme} onChange={(e) => onTheme(e.target.value)}>
                {(["light", "dark", "system"] as const).map((k) => (
                  <option value={k} key={k}>
                    {t(k)}
                  </option>
                ))}
              </select>
            </label>
          </div>
        ) : tab === "models" ? (
          <form
            className="surface stack"
            onSubmit={(e) => {
              e.preventDefault();
              void save("/v1/settings/models", {
                models: models
                  .split("\n")
                  .map((s) => s.trim())
                  .filter(Boolean),
              });
            }}
          >
            <p>{t("modelsHelp")}</p>
            <label>
              {t("models")}
              <textarea
                value={models}
                onChange={(e) => setModels(e.target.value)}
              />
            </label>
            <button className="primary">{t("save")}</button>
          </form>
        ) : tab === "keys" ? (
          <form
            className="surface stack"
            onSubmit={(e) => {
              e.preventDefault();
              if (p?.key_env)
                void save(`/v1/settings/secrets/${enc(p.key_env)}`, {
                  value: key,
                }).then((ok) => ok && setKey(""));
            }}
          >
            <label>
              {t("provider")}
              <select
                value={provider}
                onChange={(e) => setProvider(e.target.value)}
              >
                {data?.providers.map((p) => (
                  <option key={p.name}>{p.name}</option>
                ))}
              </select>
            </label>
            <p>{t(p?.key_set ? "keySet" : "keyMissing")}</p>
            {provider === "chatgpt" ? (
              <p>{t("chatgptTerminal")}</p>
            ) : (
              p?.key_env && (
                <>
                  <label>
                    {t("key")}
                    <input
                      type="password"
                      autoComplete="off"
                      required
                      value={key}
                      onChange={(e) => setKey(e.target.value)}
                    />
                  </label>
                  <button className="primary">{t("save")}</button>
                  <button
                    type="button"
                    onClick={() =>
                      api(`/v1/settings/secrets/${enc(p.key_env!)}`, "DELETE")
                        .then(reload)
                        .catch((e) => setError(message(e)))
                    }
                  >
                    {t("delete")}
                  </button>
                </>
              )
            )}
          </form>
        ) : tab === "limits" ? (
          <form
            className="surface stack"
            onSubmit={(e) => {
              e.preventDefault();
              void save("/v1/settings/limits", {
                max_cost: max,
                workflow_cost: workflow,
              });
            }}
          >
            <label>
              {t("maxCost")}
              <input
                type="number"
                min="0"
                step="0.01"
                value={max}
                onChange={(e) => setMax(Number(e.target.value))}
              />
            </label>
            <label>
              {t("workflowCost")}
              <input
                type="number"
                min="0"
                step="0.01"
                value={workflow}
                onChange={(e) => setWorkflow(Number(e.target.value))}
              />
            </label>
            <button className="primary">{t("save")}</button>
          </form>
        ) : tab === "instructions" ? (
          <form
            className="surface stack"
            onSubmit={(e) => {
              e.preventDefault();
              void save("/v1/settings/instructions", { text: instructions });
            }}
          >
            <label>
              {t("instructions")}
              <textarea
                rows={12}
                value={instructions}
                onChange={(e) => setInstructions(e.target.value)}
              />
            </label>
            <button className="primary">{t("save")}</button>
          </form>
        ) : tab === "voice" ? (
          <Voice data={data} save={save} />
        ) : tab === "memory" ? (
          <>
            <form
              className="surface stack"
              onSubmit={(e) => {
                e.preventDefault();
                search();
              }}
            >
              <label>
                {t("search")}
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
              </label>
              <button className="primary">{t("search")}</button>
            </form>
            <form
              className="surface stack"
              onSubmit={(e) => {
                e.preventDefault();
                api("/v1/memories", "POST", { content: memory })
                  .then(() => {
                    setMemory("");
                    search();
                  })
                  .catch((e) => setError(message(e)));
              }}
            >
              <label>
                {t("content")}
                <textarea
                  required
                  value={memory}
                  onChange={(e) => setMemory(e.target.value)}
                />
              </label>
              <button className="primary">{t("create")}</button>
              {memories.map((m) => (
                <div className="list-row" key={m.id}>
                  <p>{m.content}</p>
                  <button
                    type="button"
                    onClick={() =>
                      api(`/v1/memories/${enc(m.id)}`, "DELETE")
                        .then(search)
                        .catch((e) => setError(message(e)))
                    }
                  >
                    {t("forget")}
                  </button>
                </div>
              ))}
            </form>
            <JsonEditor path="/v1/settings/memory" title={t("memoryStore")} />
          </>
        ) : tab === "channels" ? (
          <Channels profiles={profiles} />
        ) : tab === "hooks" ? (
          <JsonEditor
            path="/v1/settings/hooks"
            title={t("hooks")}
            heading={false}
          />
        ) : tab === "folders" ? (
          <Folders key={restarts} onChanged={reload} />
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
      <div className="surface">
        <p>
          {data?.restart
            ? `${t("restartHelp")} (${data.restart})`
            : t("restartHelp")}
        </p>
        <RestartControl
          onRestart={() => {
            setRestarts((n) => n + 1);
            onRefresh();
            reload();
          }}
        />
      </div>
    </>
  );
}
