import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Obj } from "./types";
import { useI18n } from "./i18n";
import { useConfirm, SwitchRow } from "./ui";
import { useErrorNote } from "./notify";
import { TrashIcon } from "./icons";
// RemoteAgents are the agents of other servers this one calls over A2A,
// and whether it offers its own agent there.
export function RemoteAgents() {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const [remote, setRemote] = useState<({ name: string; url: string } & Obj)[]>(
    [],
  );
  const [expose, setExpose] = useState(false);
  const [, setError] = useErrorNote();
  const [remoteName, setRemoteName] = useState("");
  const [remoteUrl, setRemoteUrl] = useState("");
  const [remoteHeaders, setRemoteHeaders] = useState("{}");
  const [remoteExtra, setRemoteExtra] = useState<Obj>({});
  const [remoteKey, setRemoteKey] = useState("");
  // editing is the name of the remote agent in the form, "" for a new one:
  // its name is not changed (PUT makes or replaces: a rename would copy).
  const [editing, setEditing] = useState("");
  function clear() {
    setEditing("");
    setRemoteName("");
    setRemoteUrl("");
    setRemoteHeaders("{}");
    setRemoteExtra({});
    setRemoteKey("");
  }
  async function saveRemote() {
    setError("");
    if (!editing && remote.some((a) => a.name === remoteName)) {
      setError(t("nameTaken"));
      return;
    }
    try {
      const headers = {
        ...(JSON.parse(remoteHeaders) as Record<string, string>),
      };
      if (remoteKey) {
        const secretName =
          "RINGIL_REMOTE_" +
          remoteName.toUpperCase().replace(/[^A-Z0-9_]/g, "_") +
          "_TOKEN";
        await api(`/v1/settings/secrets/${enc(secretName)}`, "PUT", {
          value: remoteKey,
        });
        headers.Authorization = "Bearer ${" + secretName + "}";
        setRemoteHeaders(JSON.stringify(headers, null, 2));
        setRemoteKey("");
      }
      await api(`/v1/settings/remote_agents/${enc(remoteName)}`, "PUT", {
        ...remoteExtra,
        url: remoteUrl,
        headers,
      });
      clear();
      reload();
    } catch (e) {
      setError(message(e));
    }
  }

  function reload() {
    api<{ agents: typeof remote; expose: boolean }>(
      "/v1/settings/remote_agents",
    )
      .then((r) => {
        setRemote(r.agents ?? []);
        setExpose(r.expose);
      })
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  return (
    <section className="surface">
      {confirmDialog}
      <h2>{t("remote")}</h2>
      {remote.map((a) => (
        <div className="list-row" key={a.name}>
          <p>
            {a.name}
            <br />
            <span className="muted">{a.url}</span>
          </p>
          <div className="actions">
            <button
              onClick={() => {
                const { name, url, headers, ...rest } = a;
                setEditing(name);
                setRemoteName(name);
                setRemoteUrl(url);
                setRemoteHeaders(JSON.stringify(headers ?? {}, null, 2));
                setRemoteExtra(rest);
                setRemoteKey("");
              }}
            >
              {t("edit")}
            </button>
            <button
              onClick={() =>
                api(`/v1/settings/remote_agents/${enc(a.name)}`, "PUT", {
                  ...a,
                  disabled: !a.disabled,
                })
                  .then(reload)
                  .catch((e) => setError(message(e)))
              }
            >
              {t(a.disabled ? "resume" : "pause")}
            </button>
            <button
              className="danger-button"
              onClick={() =>
                remove(
                  `/v1/settings/remote_agents/${enc(a.name)}`,
                  reload,
                  setError,
                )
              }
            >
              <TrashIcon size={16} />
              {t("delete")}
            </button>
          </div>
        </div>
      ))}
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault();
          void saveRemote();
        }}
      >
        <label>
          {t("name")}
          <input
            required
            readOnly={editing !== ""}
            value={remoteName}
            onChange={(e) => setRemoteName(e.target.value)}
          />
        </label>
        <label>
          {t("url")}
          <input
            type="url"
            required
            value={remoteUrl}
            onChange={(e) => setRemoteUrl(e.target.value)}
          />
        </label>
        <label>
          {t("key")}
          <input
            type="password"
            autoComplete="off"
            value={remoteKey}
            onChange={(e) => setRemoteKey(e.target.value)}
          />
        </label>
        <details>
          <summary>{t("headersHelp")}</summary>
          <label>
            {t("jsonHelp")}
            <textarea
              className="json"
              value={remoteHeaders}
              onChange={(e) => setRemoteHeaders(e.target.value)}
            />
          </label>
        </details>
        <div className="actions">
          <button className="primary">{t("save")}</button>
          {editing && (
            <button type="button" onClick={clear}>
              {t("cancel")}
            </button>
          )}
        </div>
      </form>
      <SwitchRow
        label={t("expose")}
        on={expose}
        onChange={(on) =>
          api("/v1/settings/a2a", "PUT", { expose: on })
            .then(reload)
            .catch((e) => setError(message(e)))
        }
      />
    </section>
  );
}
