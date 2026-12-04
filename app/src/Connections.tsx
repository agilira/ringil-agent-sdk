import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Settings } from "./types";
import { useI18n } from "./i18n";
import { RestartControl, useConfirm } from "./ui";
import { RemoteAgents } from "./RemoteAgents";
import { notify, useErrorNote } from "./notify";
import { TrashIcon } from "./icons";
export function Connections() {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const [data, setData] = useState<Settings>();
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [command, setCommand] = useState("");
  const [skill, setSkill] = useState("");
  const [, setError] = useErrorNote();
  function reload() {
    api<Settings>("/v1/settings")
      .then(setData)
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        <h1>{t("connections")}</h1>
        <RestartControl onRestart={reload} why={data?.restart} />
      </div>
      <section className="surface">
        <h2>{t("mcp")}</h2>
        {data?.mcp_servers?.map((s) => (
          <div className="list-row" key={s.name}>
            <div>
              <strong>{s.name}</strong>
              <p className="muted">
                {String(
                  s.url ?? (s.command as string[] | undefined)?.join(" ") ?? "",
                )}
              </p>
            </div>
            <button
              className="danger-button"
              onClick={() =>
                remove(
                  `/v1/settings/mcp_servers/${enc(s.name)}`,
                  reload,
                  setError,
                )
              }
            >
              <TrashIcon size={16} />
              {t("delete")}
            </button>
          </div>
        ))}
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            const trimmedUrl = url.trim();
            const args = command
              .split("\n")
              .map((s) => s.trim())
              .filter(Boolean);
            api<{ warning?: string; missing?: string[]; tools?: string[] }>(
              "/v1/settings/mcp_servers",
              "POST",
              {
                name,
                ...(trimmedUrl ? { url: trimmedUrl } : { command: args }),
              },
            )
              .then((r) => {
                // saved; what it still lacks is a note to read, not a success
                const more = [r.warning, ...(r.missing ?? [])]
                  .filter(Boolean)
                  .join(" · ");
                if (more) notify("info", more); // "saved": api says it
                setName("");
                setUrl("");
                setCommand("");
                reload();
              })
              .catch((e) => setError(message(e)));
          }}
        >
          <label>
            {t("name")}
            <input
              required
              pattern="[A-Za-z0-9_-]+"
              title={t("nameRule")}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label>
            {t("url")}
            <input
              type="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
            />
          </label>
          <label>
            {t("command")}
            <textarea
              required={!url.trim()}
              disabled={!!url.trim()}
              value={command}
              onChange={(e) => setCommand(e.target.value)}
            />
          </label>
          <button className="primary">{t("create")}</button>
        </form>
      </section>
      <section className="surface">
        <h2>{t("skills")}</h2>
        {data?.skills?.map((s) => (
          <div className="list-row" key={s.name}>
            <div>
              <strong>{s.name}</strong>
              <p>{s.description}</p>
            </div>
            <button
              className="danger-button"
              onClick={() =>
                remove(`/v1/settings/skills/${enc(s.name)}`, reload, setError)
              }
            >
              <TrashIcon size={16} />
              {t("delete")}
            </button>
          </div>
        ))}
        <form
          className="stack"
          onSubmit={(e) => {
            e.preventDefault();
            api("/v1/settings/skills", "POST", { url: skill })
              .then(() => {
                setSkill("");
                reload();
              })
              .catch((e) => setError(message(e)));
          }}
        >
          <label>
            {t("url")}
            <input
              type="url"
              required
              value={skill}
              onChange={(e) => setSkill(e.target.value)}
            />
          </label>
          <button className="primary">{t("install")}</button>
        </form>
      </section>
      <RemoteAgents />
    </>
  );
}
