import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Obj, Profile, Run } from "./types";
import { useI18n, tOr } from "./i18n";
import {
  Copy,
  ErrorBox,
  Markdown,
  useOpened,
  useConfirm,
  usePolling,
  AddButton,
} from "./ui";
import { agentTitle, newItem, type PathSetter } from "./state";
import { notify, useErrorNote } from "./notify";
import { SelectField } from "./AgentPicker";
import { TrashIcon } from "./icons";
interface Trigger extends Obj {
  name: string;
  kind: string;
  when?: string;
  prompt?: string;
  profile?: string;
  paused?: boolean;
  running?: boolean;
  next?: string;
  status?: { last_run?: string; last_error?: string; last_text?: string };
  has_secret?: boolean;
}
function schedule(value: string) {
  let m = value
    .toLowerCase()
    .trim()
    .match(
      /^(?:every weekday at|ogni giorno feriale alle) (\d{1,2})(?::(\d{2}))?$/,
    );
  if (m) return `${m[2] ?? 0} ${m[1]} * * 1-5`;
  m = value
    .toLowerCase()
    .trim()
    .match(/^(?:every day at|ogni giorno alle) (\d{1,2})(?::(\d{2}))?$/);
  if (m) return `${m[2] ?? 0} ${m[1]} * * *`;
  m = value
    .toLowerCase()
    .trim()
    .match(/^(?:every|ogni) (\d+) (?:minutes|minuti)$/);
  if (m) return `@every ${m[1]}m`;
  return value.trim();
}
// Automations: the list, with the form of the one the address names
// ([name], or [~new] for a new one).
export function Automations({
  path,
  onPath,
  profiles,
  onChat,
}: {
  path: string[];
  onPath: PathSetter;
  profiles: Profile[];
  onChat: (id: string) => void;
}) {
  const { t } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const [items, setItems] = useState<Trigger[]>([]);
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState("");
  const [body, setBody] = useState<Obj>({
    kind: "time",
    profile: "default",
    prompt: "",
    when: "",
    time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  });
  const [, setError] = useErrorNote();
  const [secret, setSecret] = useState<{
    secret: string;
    url?: string;
    path?: string;
    signature_header?: string;
  } | null>(null);
  const [advanced, setAdvanced] = useState("");
  // runsOther: the advanced JSON names a workflow or a skill, which the
  // run follows instead of a prompt.
  const runsOther = (() => {
    try {
      const x = JSON.parse(advanced || "{}") as Obj;
      return Boolean(x.workflow || x.skill);
    } catch {
      return false;
    }
  })();
  const [lastRun, setLastRun] = useState<Run>();
  useEffect(() => {
    if (!lastRun || !["running", "waiting"].includes(lastRun.state)) return;
    const timer = setInterval(
      () =>
        api<Run>(`/v1/runs/${enc(lastRun.id)}`)
          .then(setLastRun)
          .catch((e) => setError(message(e))),
      3000,
    );
    return () => clearInterval(timer);
  }, [lastRun?.id, lastRun?.state]);
  const [loaded, setLoaded] = useState(false);
  function reload() {
    api<Trigger[]>("/v1/triggers")
      .then((x) => {
        setItems(x ?? []);
        setLoaded(true);
      })
      .catch((e) => setError(message(e)));
  }
  useOpened(
    path[0] ?? "",
    items,
    loaded,
    (i) => i.name,
    edit,
    () => setEditing(false),
    () => onPath([], { replace: true }), // one no longer there
  );
  useEffect(reload, []);
  usePolling(reload, 8000, []);
  async function action(name: string, action: string) {
    try {
      await api(
        `/v1/triggers/${enc(name)}${action ? "/" + action : ""}`,
        action ? "POST" : "DELETE",
      );
      if (!action) notify("success", t("removed"));
      reload();
    } catch (e) {
      setError(message(e));
    }
  }
  function edit(item?: Trigger) {
    setEditing(true);
    setName(item?.name ?? "");
    if (item) {
      const { name, paused, running, next, status, has_secret, ...rest } = item;
      const {
        kind,
        when,
        prompt,
        profile,
        time_zone,
        tool,
        path,
        chat,
        ...extra
      } = rest;
      setBody({ kind, when, prompt, profile, time_zone, tool, path, chat });
      setAdvanced(JSON.stringify(extra, null, 2));
    } else {
      setBody({
        kind: "time",
        when: "",
        prompt: "",
        profile: "default",
        time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      });
      setAdvanced("{}");
    }
  }
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        {/* the title is what is open: the automation, a new one, or the list */}
        <h1>
          {path[0] === newItem
            ? t("newAutomation")
            : path[0] || t("automations")}
        </h1>
        {path.length === 0 && <AddButton onClick={() => onPath([newItem])} />}
      </div>
      {secret && (
        <section className="approval">
          <p>{t("secretOnce")}</p>
          {(secret.url || secret.path) && (
            <p className="muted">
              <code>{secret.url || secret.path}</code>
              {secret.signature_header ? ` · ${secret.signature_header}` : ""}
            </p>
          )}
          <pre>{secret.secret}</pre>
          <Copy text={secret.secret} />
          <button onClick={() => setSecret(null)}>{t("close")}</button>
        </section>
      )}
      {editing && (
        <form
          className="surface stack"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            // PUT makes or replaces: a new one never takes a name in use.
            if (path[0] === newItem && items.some((i) => i.name === name)) {
              setError(t("nameTaken"));
              return;
            }
            try {
              const extra = JSON.parse(advanced) as Obj;
              const sent: Obj = {
                ...extra,
                ...body,
                ...(body.when ? { when: schedule(String(body.when)) } : {}),
              };
              for (const k of ["when", "time_zone", "tool", "path", "chat"])
                if (!String(sent[k] ?? "").trim()) delete sent[k];
              // A workflow's steps name their agents: it takes no profile.
              // With a workflow or a skill the prompt may be left empty.
              if (extra.workflow) delete sent.profile;
              if (!String(sent.prompt ?? "").trim()) delete sent.prompt;
              api<{
                secret?: string;
                url?: string;
                path?: string;
                signature_header?: string;
              }>(`/v1/triggers/${enc(name)}`, "PUT", sent)
                .then((r) => {
                  notify("success", t("saved"));
                  if (r?.secret)
                    setSecret({
                      secret: r.secret,
                      url: r.url,
                      path: r.path,
                      signature_header: r.signature_header,
                    });
                  onPath([]);
                  reload();
                })
                .catch((e) => setError(message(e)));
            } catch (e) {
              setError(message(e));
            }
          }}
        >
          <label>
            {t("name")}
            <input
              required
              pattern="[A-Za-z0-9_-]{1,48}"
              title={t("nameRule")}
              readOnly={path[0] !== newItem} // a rename would make a copy
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <div className="select-label">
            {t("kind")}
            <SelectField
              name={t("kind")}
              value={String(body.kind ?? "time")}
              options={(
                ["time", "tool", "file", "message", "webhook"] as const
              ).map((k) => ({ value: k, title: t(k) }))}
              onChange={(k) => {
                const next: Obj = { ...body, kind: k };
                if (k === "webhook" || k === "message") delete next.when;
                if (k !== "file") delete next.path;
                if (k !== "tool") delete next.tool;
                if (k !== "message") delete next.chat;
                setBody(next);
              }}
            />
          </div>
          {!["message", "webhook"].includes(String(body.kind)) && (
            <>
              <label>
                {t("schedule")}
                <input
                  value={String(body.when ?? "")}
                  onChange={(e) => setBody({ ...body, when: e.target.value })}
                />
              </label>
              <p className="muted">{t("scheduleHelp")}</p>
              <label>
                {t("timezone")}
                <input
                  value={String(body.time_zone ?? "")}
                  onChange={(e) =>
                    setBody({ ...body, time_zone: e.target.value })
                  }
                />
              </label>
            </>
          )}
          {["file", "tool", "message"].includes(String(body.kind)) && (
            <label>
              {t(
                body.kind === "file"
                  ? "path"
                  : body.kind === "tool"
                    ? "tools"
                    : "channels",
              )}
              <input
                required
                value={String(
                  body[
                    body.kind === "file"
                      ? "path"
                      : body.kind === "tool"
                        ? "tool"
                        : "chat"
                  ] ?? "",
                )}
                onChange={(e) =>
                  setBody({
                    ...body,
                    [body.kind === "file"
                      ? "path"
                      : body.kind === "tool"
                        ? "tool"
                        : "chat"]: e.target.value,
                  })
                }
              />
            </label>
          )}
          <div className="select-label">
            {t("agent")}
            <SelectField
              name={t("agent")}
              value={String(body.profile ?? "default")}
              options={profiles.map((p) => ({
                value: p.name,
                title: agentTitle(p, t),
              }))}
              onChange={(v) => setBody({ ...body, profile: v })}
            />
          </div>
          <label>
            {t("prompt")}
            <textarea
              required={!runsOther}
              value={String(body.prompt ?? "")}
              onChange={(e) => setBody({ ...body, prompt: e.target.value })}
            />
          </label>
          <details>
            <summary>{t("jsonHelp")}</summary>
            <label>
              {t("jsonHelp")}
              <textarea
                className="json"
                value={advanced}
                onChange={(e) => setAdvanced(e.target.value)}
              />
            </label>
          </details>
          <div className="actions">
            <button className="primary">{t("save")}</button>
            <button type="button" onClick={() => onPath([])}>
              {t("cancel")}
            </button>
          </div>
        </form>
      )}
      {items.map((item) => (
        <section className="surface" key={item.name}>
          <h2>{item.name}</h2>
          <p>{item.prompt}</p>
          <p className="muted">
            {item.kind} · {item.when}
          </p>
          {item.next && (
            <p>
              {t("next")}: {new Date(item.next).toLocaleString()}
            </p>
          )}
          {item.status?.last_error && (
            <ErrorBox error={item.status.last_error} />
          )}
          <p>{item.status?.last_text}</p>
          <div className="actions">
            <button onClick={() => onPath([item.name])}>{t("edit")}</button>
            <button
              disabled={item.running}
              onClick={() => action(item.name, "run")}
            >
              {t("runNow")}
            </button>
            <button
              onClick={() =>
                action(item.name, item.paused ? "resume" : "pause")
              }
            >
              {t(item.paused ? "resume" : "pause")}
            </button>
            <button
              className="danger-button"
              onClick={async () => {
                if (await ask(t("deleteConfirm"))) void action(item.name, "");
              }}
            >
              <TrashIcon size={16} />
              {t("delete")}
            </button>
            {item.status?.last_run && (
              <button
                onClick={() =>
                  api<Run>(`/v1/runs/${enc(item.status!.last_run!)}`)
                    .then((r) => {
                      if (r.conversation) onChat(r.conversation);
                      else setLastRun(r);
                    })
                    .catch((e) => setError(message(e)))
                }
              >
                {t("lastRun")}
              </button>
            )}
          </div>
        </section>
      ))}
      {lastRun && (
        <section className="surface" aria-label={t("lastRun")}>
          <div className="page-header">
            <h2>{t("lastRun")}</h2>
            <button onClick={() => setLastRun(undefined)}>{t("close")}</button>
          </div>
          <p>{tOr(t, lastRun.state)}</p>
          <ErrorBox error={lastRun.error?.message ?? ""} />
          {lastRun.text && <Markdown text={lastRun.text} />}
        </section>
      )}
      {!items.length && !editing && <p className="muted">{t("empty")}</p>}
    </>
  );
}
