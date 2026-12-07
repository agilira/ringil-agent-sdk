import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Obj, Profile, Provider } from "./types";
import { useI18n } from "./i18n";
import { ChevronRightIcon, ProviderLogo, TrashIcon } from "./icons";
import { InstructionsField } from "./InstructionsField";
import {
  modelNamed,
  modelRef,
  SelectField,
  thinkings,
  thinkingWord,
  writesText,
  type Choice,
} from "./AgentPicker";
import { InfoTip, Segmented, Switch } from "./ui";

// AgentForm edits one agent in place, in sections as a settings page: who
// it is (name, description), the model its chats start with, its
// instructions, and for an agent other than the main one its tools, a
// switch each, and its memory in plain words (04/12: no list typed by
// hand, no preview box). Memory and tools wait under Advanced, closed, its
// line saying what is in it: a new agent is a name, a model and its
// instructions, and Save is in sight (05/12).
export type Tool = { name: string; description?: string; memory?: boolean };

const memoryKinds = ["", "chat", "off"] as const;
type MemoryKind = (typeof memoryKinds)[number];
const memoryWord = {
  "": "memoryShared",
  chat: "memoryChat",
  off: "memoryOff",
} as const;
const memoryHelp = {
  "": "memorySharedHelp",
  chat: "memoryChatHelp",
  off: "memoryOffHelp",
} as const;

export function AgentForm({
  agent,
  idFor,
  mainModels,
  onSaved,
  onCancel,
  onDelete,
  onError,
}: {
  agent: Profile;
  // idFor is the name it is saved under: its own, or a new one's from
  // the title typed
  idFor: (title: string) => string;
  // mainModels: the models the main agent answers with, an agent without
  // its own list answers with them too
  mainModels: string[];
  onSaved: () => void;
  onCancel: () => void;
  onDelete?: () => void;
  onError: (why: string) => void;
}) {
  const { t } = useI18n();
  const main = agent.main === true;
  const [title, setTitle] = useState(
    agent.title ?? (main ? "" : (agent.name ?? "")),
  );
  const [description, setDescription] = useState(agent.description ?? "");
  const [instructions, setInstructions] = useState(agent.instructions ?? "");
  const [model, setModel] = useState(agent.model ?? "");
  const [thinking, setThinking] = useState(() =>
    (thinkings as readonly string[]).includes(agent.thinking ?? "")
      ? (agent.thinking ?? "")
      : "",
  );
  const [memory, setMemory] = useState<MemoryKind>(() => {
    const m = agent.memory ?? "";
    return (memoryKinds as readonly string[]).includes(m)
      ? (m as MemoryKind)
      : "";
  });
  // allowed: the tools it has; null, all of them
  const [allowed, setAllowed] = useState<string[] | null>(
    Array.isArray(agent.tools) ? agent.tools : null,
  );
  const [tools, setTools] = useState<Tool[]>([]);
  const [providers, setProviders] = useState<Provider[]>([]);
  const [busy, setBusy] = useState(false);
  // advanced: open from the start when this agent's memory or tools are
  // not the plain ones (its own choice is shown), else closed (05/12)
  const [advanced, setAdvanced] = useState(
    () => memory !== "" || allowed !== null,
  );
  useEffect(() => {
    api<{ providers: Provider[] }>("/v1/settings/providers")
      .then((p) => setProviders(p.providers ?? []))
      .catch(() => {}); // the names alone, without logos
    if (!main)
      api<Tool[]>("/v1/settings/tools")
        .then((l) => setTools(l ?? []))
        .catch((e) => onError(message(e)));
  }, [main]);
  const own = agent.models?.length && !main ? agent.models : mainModels;
  const models = own.map(modelRef).filter((m) => writesText(m, providers));
  // the tools shown: the memory's own only with a memory
  const shown = tools.filter((x) => !x.memory || memory !== "off");
  const isOn = (name: string) => allowed === null || allowed.includes(name);
  const onCount = shown.filter((x) => isOn(x.name)).length;
  function toggle(name: string) {
    const now = allowed ?? shown.map((x) => x.name);
    const next = now.includes(name)
      ? now.filter((n) => n !== name)
      : [...now, name];
    // every tool on is no list: the agent has all, those to come too
    setAllowed(shown.every((x) => next.includes(x.name)) ? null : next);
  }
  function toggleAll(on: boolean) {
    setAllowed(on ? null : []);
  }
  async function save() {
    setBusy(true);
    const {
      name,
      main: _m,
      models: _ms,
      model: _mo,
      ...rest
    } = agent as unknown as Obj;
    void name;
    void _m;
    void _ms;
    void _mo;
    const common = {
      title: title.trim(),
      description,
      instructions,
      // a start no longer among its models (a provider taken off) is
      // dropped, not sent back to be refused (audit 04/12)
      ...(model && models.includes(model) ? { model } : {}),
      ...(thinking ? { thinking } : {}),
    };
    const memoryTool = (n: string) =>
      tools.some((x) => x.name === n && x.memory);
    const body = main
      ? common
      : {
          ...pick(rest, ["max_turns"]),
          ...(agent.models?.length ? { models: agent.models } : {}),
          ...common,
          ...(allowed === null
            ? {}
            : {
                // a memory off takes its tools with it; one listed that is
                // not there now (a server away) stays listed
                tools: allowed.filter(
                  (n) => memory !== "off" || !memoryTool(n),
                ),
              }),
          ...(memory ? { memory } : {}),
        };
    try {
      await api(`/v1/settings/profiles/${enc(idFor(title))}`, "PUT", body);
      onSaved();
    } catch (e) {
      onError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const choices: Choice[] = models.map((m) => {
    const { provider, model: bare, title: named } = modelNamed(m, providers);
    const p = providers.find((x) => x.name === provider);
    return {
      value: m,
      title: named || bare,
      icon: (
        <ProviderLogo
          name={p?.native ? p.name : undefined}
          model={m}
          size={16}
        />
      ),
    };
  });
  const current =
    choices.find((c) => c.value === model) ?? choices[0] ?? undefined;
  return (
    <form
      className="agent-form"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      <section className="form-section">
        <label className="field">
          <span className="field-label">{t("name")}</span>
          <input
            required={!main}
            maxLength={64}
            placeholder={main ? t("mainAgent") : undefined}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>
        <label className="field">
          <span className="field-label">{t("description")}</span>
          <input
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </label>
      </section>
      <section className="form-section">
        {current && (
          <div className="field">
            <span className="field-label">{t("model")}</span>
            <SelectField
              name={t("model")}
              value={current.value}
              options={choices}
              onChange={setModel}
            />
          </div>
        )}
        <div className="field">
          <div className="section-head">
            <span className="field-label">{t("thinking")}</span>
            <InfoTip text={t("thinkingHelp")} />
          </div>
          <Segmented
            label={t("thinking")}
            value={thinking}
            options={thinkings.map((k) => ({
              value: k,
              label: t(thinkingWord[k]),
            }))}
            onChange={setThinking}
          />
        </div>
      </section>
      <section className="form-section">
        <InstructionsField
          id="agent-instructions"
          label={t("agentInstructions")}
          value={instructions}
          onChange={setInstructions}
          onError={onError}
        />
      </section>
      {main ? (
        <p className="muted form-note">{t("mainAgentSettings")}</p>
      ) : (
        <section className="form-section">
          <button
            type="button"
            className="advanced-toggle"
            aria-expanded={advanced}
            aria-controls="agent-advanced"
            onClick={() => setAdvanced(!advanced)}
          >
            <ChevronRightIcon size={16} />
            <span className="field-label">{t("advanced")}</span>
            {!advanced && (
              <span className="advanced-summary">
                {t("memory")}: {t(memoryWord[memory])}
                {shown.length > 0 &&
                  ` · ${t("agentTools")}: ${onCount}/${shown.length}`}
              </span>
            )}
          </button>
          {/* kept, hidden while closed: aria-controls names it */}
          <div className="advanced-body" id="agent-advanced" hidden={!advanced}>
            <div className="advanced-part">
              <div className="field">
                <span className="field-label">{t("memory")}</span>
                <Segmented
                  label={t("memory")}
                  value={memory}
                  options={memoryKinds.map((k) => ({
                    value: k,
                    label: t(memoryWord[k]),
                  }))}
                  onChange={(v) => setMemory(v as MemoryKind)}
                />
                <p className="field-help">{t(memoryHelp[memory])}</p>
              </div>
            </div>
            {shown.length > 0 && (
              <div className="advanced-part">
                <div className="section-head">
                  <span className="field-label" id="agent-tools">
                    {t("agentTools")}
                  </span>
                  <span className="section-count">
                    {onCount}/{shown.length}
                  </span>
                  <Switch
                    label={t("allTools")}
                    on={onCount === shown.length}
                    onChange={toggleAll}
                  />
                </div>
                <ul className="switch-list" aria-labelledby="agent-tools">
                  {shown.map((x) => (
                    <li key={x.name}>
                      <span className="switch-text">
                        <span className="switch-name">{x.name}</span>
                        {x.description && (
                          <span className="switch-description">
                            {x.description}
                          </span>
                        )}
                      </span>
                      <Switch
                        label={x.name}
                        on={isOn(x.name)}
                        onChange={() => toggle(x.name)}
                      />
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        </section>
      )}
      {/* all at the right: delete, cancel, save; the primary last, where
          the eye ends, the delete farthest from it (04/12) */}
      <div className="form-actions">
        {onDelete && (
          <button type="button" className="danger-button" onClick={onDelete}>
            <TrashIcon size={16} />
            {t("delete")}
          </button>
        )}
        <button type="button" className="outline-button" onClick={onCancel}>
          {t("cancel")}
        </button>
        <button className="primary" disabled={busy}>
          {t("save")}
        </button>
      </div>
    </form>
  );
}

// pick is o's keys named, those set.
function pick(o: Obj, keys: string[]): Obj {
  const out: Obj = {};
  for (const k of keys) if (o[k] !== undefined) out[k] = o[k];
  return out;
}
