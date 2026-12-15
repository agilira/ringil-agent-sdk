import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Settings } from "./types";
import { useI18n } from "./i18n";
import { RestartControl, useConfirm } from "./ui";
import { RemoteAgents } from "./RemoteAgents";
import { useErrorNote } from "./notify";
import { TrashIcon } from "./icons";
// Extensions: what, installed, changes Ringil and works in it (voice,
// Pexels, Hugo, a chat's channels...): none yet, the page waits for the
// first (16/12).
export function Extensions() {
  const { t } = useI18n();
  return (
    <div className="page-header">
      <h1>{t("extensions")}</h1>
    </div>
  );
}
// Connections (Plugins): the MCP servers and skills there are, to remove;
// the app adds none of its own choosing, only what we checked (07/12).
export function Connections() {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const [data, setData] = useState<Settings>();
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
      </section>
      <RemoteAgents />
    </>
  );
}
