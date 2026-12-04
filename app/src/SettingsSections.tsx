import { useEffect, useState } from "react";
import { api, ApiError, message } from "./api";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { Notice, DeleteButton } from "./ui";
// The settings sections with state of their own.
export function Composio() {
  const { t } = useI18n();
  const [key, setKey] = useState("");
  const [set, setSet] = useState(false);
  const [, setError] = useErrorNote();
  useEffect(() => {
    api<{ key_set: boolean }>("/v1/settings/composio")
      .then((x) => setSet(x.key_set))
      .catch((e) => setError(message(e)));
  }, []);
  return (
    <form
      className="surface stack"
      onSubmit={(e) => {
        e.preventDefault();
        api("/v1/settings/composio", "PUT", { key })
          .then(() => {
            setKey("");
            setSet(true);
          })
          .catch((e) => setError(message(e)));
      }}
    >
      <p>{t(set ? "keySet" : "keyMissing")}</p>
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
      <div className="actions">
        <DeleteButton
          onClick={() =>
            api("/v1/settings/composio", "DELETE")
              .then(() => setSet(false))
              .catch((e) => setError(message(e)))
          }
        />
        <button className="primary">{t("save")}</button>
      </div>
    </form>
  );
}

// workdir is the folder the chats work in, as the server tells it.
type Workdir = {
  dir: string;
  default?: string;
  set?: string;
  pick?: boolean;
  missing?: string;
  fixed?: "container" | "flag";
};

// Folders is where the agent leaves the chats' files: the folder in use,
// the system's own dialog to choose another (or its path, where the
// system has none) and back to the default. A change is taken at
// Ringil's next start; the files made stay where they are.
export function Folders({ onChanged }: { onChanged?: () => void }) {
  const { t } = useI18n();
  const [w, setW] = useState<Workdir>();
  const [typed, setTyped] = useState("");
  const [typing, setTyping] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useErrorNote();
  function load() {
    api<Workdir>("/v1/settings/workdir")
      .then(setW)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  async function keep(dir: string) {
    setError("");
    if (w && dir === w.dir && !w.set) return; // the folder in use already
    try {
      await api("/v1/settings/workdir", "PUT", { dir });
      setTyped("");
      setTyping(false);
      load();
      onChanged?.(); // the restart it needs
    } catch (e) {
      setError(message(e));
    }
  }
  async function pick() {
    setBusy(true);
    setError("");
    try {
      const { dir } = await api<{ dir: string }>(
        "/v1/settings/workdir/pick",
        "POST",
      );
      if (dir) await keep(dir);
    } catch (e) {
      if (e instanceof ApiError && e.code === "SETTINGS_NO_DIALOG") {
        setTyping(true);
      }
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  if (!w) return error ? <Notice>{error}</Notice> : null;
  // what the next start takes: the folder set, else the default
  const next = w.set || w.default || w.dir;
  return (
    <div className="surface stack folders">
      <div>
        <h2>{t("workdirTitle")}</h2>
        <p className="muted">{t("workdirHelp")}</p>
      </div>
      <p className="folder-path" title={w.dir}>
        {w.dir}
      </p>
      {w.missing && (
        <Notice kind="warn">
          {t("workdirMissing")} <span className="folder-path">{w.missing}</span>
          {". "}
          {t("workdirMissingHelp")}
        </Notice>
      )}
      {!w.fixed && !w.missing && next !== w.dir && (
        <p className="muted">
          {t("workdirNext")} <span className="folder-path">{next}</span>
        </p>
      )}
      {w.fixed ? (
        <p className="muted">
          {t(
            w.fixed === "container"
              ? "workdirFixedContainer"
              : "workdirFixedFlag",
          )}
        </p>
      ) : (
        <>
          <div className="actions">
            {w.pick && (
              <button className="primary" disabled={busy} onClick={pick}>
                {t(busy ? "workdirChoosing" : "workdirChoose")}
              </button>
            )}
            {w.set && (
              <button disabled={busy} onClick={() => keep("")}>
                {t("workdirDefault")}
              </button>
            )}
            {w.pick && !typing && (
              <button className="quiet" onClick={() => setTyping(true)}>
                {t("workdirType")}
              </button>
            )}
          </div>
          {/* the path written: where the system has no dialog, or when its
              dialog cannot open here */}
          {(!w.pick || typing) && (
            <form
              className="actions"
              onSubmit={(e) => {
                e.preventDefault();
                if (typed.trim()) void keep(typed.trim());
              }}
            >
              <label className="grow">
                {t("workdirPath")}
                <input
                  value={typed}
                  placeholder={w.default}
                  onChange={(e) => setTyped(e.target.value)}
                />
              </label>
              <button type="submit">{t("save")}</button>
            </form>
          )}
        </>
      )}
    </div>
  );
}
