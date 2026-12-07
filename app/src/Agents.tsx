import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Profile, Provider } from "./types";
import { modelNamed } from "./AgentPicker";
import { useI18n } from "./i18n";
import { useOpened, useConfirm, AddButton, BackButton } from "./ui";
import { AgentForm } from "./AgentForm";
import { agentTitle, agentID, newItem, type PathSetter } from "./state";
import { BotIcon, InfoIcon, ProviderLogo } from "./icons";
import { useErrorNote } from "./notify";
// Agents lists the user's agents, the main one first; one opened is edited
// in place (AgentForm). Which one is open is the
// address's: path [id], or [~new] for a new one.
export function Agents({
  path,
  onPath,
  onRefresh,
}: {
  path: string[];
  onPath: PathSetter;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const [items, setItems] = useState<Profile[]>([]);
  // open is the agent being edited: null for none, {} for a new one.
  const [open, setOpen] = useState<Profile | null>(null);
  const [, setError] = useErrorNote();
  const [loaded, setLoaded] = useState(false);
  const [providers, setProviders] = useState<Provider[]>([]);
  function reload() {
    api<Profile[]>("/v1/settings/profiles")
      .then((p) => {
        setItems(p ?? []);
        setLoaded(true);
      })
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  useEffect(() => {
    api<{ providers: Provider[] }>("/v1/settings/providers")
      .then((x) => setProviders(x.providers ?? []))
      .catch(() => {}); // the robot, without logos
  }, []);
  // startOf is the model an agent's chats start with: its own start, else
  // the first of its models, else the main agent's
  const mainModels = items.find((p) => p.main)?.models ?? [];
  const startOf = (p: Profile) =>
    p.model ||
    (p.models?.length && !p.main ? p.models[0] : mainModels[0]) ||
    "";
  useOpened(
    path[0] ?? "",
    items,
    loaded,
    (p) => p.name,
    (p) => edit(p ?? ({} as Profile)),
    () => setOpen(null),
    () => onPath([], { replace: true }), // an agent no longer there
  );
  function edit(p: Profile | null) {
    setOpen(p);
    setError("");
  }
  function done() {
    onPath([]);
    reload();
    onRefresh();
  }
  if (open) {
    return (
      <div className="agent-page">
        {confirmDialog}
        <div className="page-header">
          <div className="title-head page-title">
            <BackButton onClick={() => onPath([])} />
            <h1>{open.name ? agentTitle(open, t) : t("newAgent")}</h1>
          </div>
        </div>
        <AgentForm
          key={open.name || newItem}
          agent={open}
          idFor={(title) =>
            open.name ||
            agentID(
              title,
              items.map((p) => p.name),
            )
          }
          mainModels={items.find((p) => p.main)?.models ?? []}
          onSaved={done}
          onCancel={() => onPath([])}
          onError={setError}
          onDelete={
            open.name && !open.main
              ? () =>
                  remove(
                    `/v1/settings/profiles/${enc(open.name)}`,
                    done,
                    setError,
                  )
              : undefined
          }
        />
      </div>
    );
  }
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        <h1>{t("agents")}</h1>
        <AddButton onClick={() => onPath([newItem])} />
      </div>
      <div className="card-list">
        {items.map((p) => (
          <button
            key={p.name}
            className="item-card agent"
            onClick={() => onPath([p.name])}
            // Esc hides the tooltip until the pointer or the focus leaves
            onKeyDown={(e) => {
              if (e.key === "Escape") e.currentTarget.classList.add("tip-off");
            }}
            onBlur={(e) => e.currentTarget.classList.remove("tip-off")}
            onMouseLeave={(e) => e.currentTarget.classList.remove("tip-off")}
            aria-describedby={p.description ? `agent-${p.name}` : undefined}
          >
            {startOf(p) ? (
              <ProviderLogo
                name={logoOf(startOf(p), providers)}
                model={startOf(p)}
                size={20}
              />
            ) : (
              <BotIcon />
            )}
            <span className="item-card-text">
              <strong>{agentTitle(p, t)}</strong>
              {startOf(p) && (
                <span className="muted agent-model">
                  {titleOf(startOf(p), providers)}
                </span>
              )}
            </span>
            {p.description && (
              // aria-hidden: out of the card's name (read once, as its
              // description, through aria-describedby)
              <span className="item-card-info" aria-hidden="true">
                <InfoIcon />
                <span role="tooltip" id={`agent-${p.name}`}>
                  {p.description}
                </span>
              </span>
            )}
          </button>
        ))}
      </div>
    </>
  );
}

// logoOf is the provider of model (provider:model) whose logo it has, a
// native one; none, the generic mark.
function logoOf(model: string, providers: Provider[]) {
  const p = providers.find(
    (x) => x.name === modelNamed(model, providers).provider,
  );
  return p?.native ? p.name : undefined;
}

// titleOf is model's name as its provider's list gives it, else its id.
function titleOf(model: string, providers: Provider[]) {
  const { model: bare, title } = modelNamed(model, providers);
  return title || bare;
}
