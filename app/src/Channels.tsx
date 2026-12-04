import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import { useI18n } from "./i18n";
import type { Obj, Profile } from "./types";
import { ListInput } from "./ui";
import { agentTitle } from "./state";
import { useErrorNote } from "./notify";
import { SelectField } from "./AgentPicker";
type Channel = {
  owners: string[];
  members: string[];
  token_set?: boolean;
  running?: boolean;
  company_group?: string;
  member_phones?: string[];
};
interface ChannelsData extends Obj {
  telegram: Channel;
  slack: Channel;
  member_profile?: string;
  public_profile?: string;
}
// Channels: the chat apps; profiles are the agents App already has.
export function Channels({ profiles }: { profiles: Profile[] }) {
  const { t } = useI18n();
  const [data, setData] = useState<ChannelsData>();
  const [, setError] = useErrorNote();
  const [tokens, setTokens] = useState<Record<string, string>>({});
  function load() {
    api<ChannelsData>("/v1/settings/channels")
      .then(setData)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  async function save() {
    if (!data) return;
    setError("");
    try {
      for (const [name, value] of Object.entries(tokens)) {
        if (value)
          await api(`/v1/settings/secrets/${enc(name)}`, "PUT", { value });
      }
      setTokens({});
      const clean = {
        ...data,
        telegram: { ...data.telegram },
        slack: { ...data.slack },
      };
      for (const k of ["telegram", "slack"] as const) {
        delete clean[k].token_set;
        delete clean[k].running;
      }
      await api("/v1/settings/channels", "PUT", clean); // "saved": api says it
      load();
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      {data && (
        <>
          {(["telegram", "slack"] as const).map((kind) => (
            <section className="surface stack" key={kind}>
              <h2>{kind === "telegram" ? "Telegram" : "Slack"}</h2>
              <p>
                {t(data[kind].token_set ? "keySet" : "keyMissing")} ·{" "}
                {t(data[kind].running ? "running" : "off")}
              </p>
              {(["owners", "members"] as const).map((field) => (
                <label key={field}>
                  {t(field)}
                  <ListInput
                    lines
                    value={data[kind][field]}
                    onChange={(list) => {
                      setData({
                        ...data,
                        [kind]: { ...data[kind], [field]: list },
                      });
                    }}
                  />
                </label>
              ))}
              {(kind === "telegram"
                ? ["RINGIL_TELEGRAM_TOKEN"]
                : ["SLACK_BOT_TOKEN", "SLACK_APP_TOKEN"]
              ).map((name) => (
                <label key={name}>
                  {name}
                  <input
                    type="password"
                    autoComplete="off"
                    value={tokens[name] ?? ""}
                    onChange={(e) =>
                      setTokens({ ...tokens, [name]: e.target.value })
                    }
                  />
                </label>
              ))}
            </section>
          ))}
          <section className="surface stack">
            {(["member_profile", "public_profile"] as const).map((field) => (
              <div className="select-label" key={field}>
                {t(field === "member_profile" ? "memberAgent" : "publicAgent")}
                <SelectField
                  name={t(
                    field === "member_profile" ? "memberAgent" : "publicAgent",
                  )}
                  value={data[field] ?? ""}
                  options={[
                    { value: "", title: t("unassigned") },
                    ...profiles
                      .filter((p) => p.name !== "default")
                      .map((p) => ({ value: p.name, title: agentTitle(p, t) })),
                  ]}
                  onChange={(v) => setData({ ...data, [field]: v })}
                />
              </div>
            ))}
          </section>
          <div className="actions">
            <button className="primary">{t("save")}</button>
          </div>
          <p className="muted">{t("restartHelp")}</p>
        </>
      )}
    </form>
  );
}
