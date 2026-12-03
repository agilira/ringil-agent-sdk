import { useEffect, useRef, useState } from "react";
import { api, ApiError, enc, message } from "./api";
import {
  BackIcon,
  capIcons,
  GripIcon,
  KeyIcon,
  SquarePenIcon,
  ProviderLogo,
  XIcon,
} from "./icons";
import { useI18n, type Key } from "./i18n";
import type { Capability, Catalog, Provider, ProviderModel } from "./types";
import { newItem, type PathSetter } from "./state";
import { ErrorBox } from "./ui";
import { Heading, ProviderForm } from "./ProviderForm";

// capKey is a capability's name for the tooltip and screen readers.
export const capKey = (c: Capability) => `cap_${c}` as Key;

// CapIcons are capabilities in a row, in the catalog's order; with
// toggle, each is a button that turns it on or off.
export function CapIcons({
  caps,
  all,
  can,
  toggle,
}: {
  caps: Capability[];
  all?: Capability[];
  // can: those that may be turned on; none said, all
  can?: Capability[];
  toggle?: (c: Capability) => void;
}) {
  const { t } = useI18n();
  const shown = all ?? order(caps);
  return (
    <span className="caps" role={toggle ? "group" : "list"}>
      {shown.map((c) => {
        const Icon = capIcons[c];
        const on = caps.includes(c);
        return toggle ? (
          <button
            key={c}
            type="button"
            className={`cap${on ? " on" : ""}`}
            aria-pressed={on}
            disabled={!on && !!can && !can.includes(c)}
            aria-label={t(capKey(c))}
            title={t(capKey(c))}
            onClick={() => toggle(c)}
          >
            <Icon size={15} />
          </button>
        ) : (
          <span
            key={c}
            role="listitem"
            className={`cap${on ? " on" : ""}`}
            aria-hidden={!on}
            aria-label={t(capKey(c))}
            title={t(capKey(c))}
          >
            <Icon size={15} />
          </span>
        );
      })}
    </span>
  );
}

export const allCaps = Object.keys(capIcons) as Capability[];
export const order = (caps: Capability[]) =>
  allCaps.filter((c) => caps.includes(c));

// Entry is a model of the list, with its provider: the rows of the page.
type Entry = { ref: string; provider: Provider; model: ProviderModel };

// Providers is the models' list, in its order (the rule: for each
// capability the first model that has it answers, the next stand in,
// whatever their provider: Ollama first for embeddings, NVIDIA's after
// it), like the Artifacts page: empty at first, add at the top right. A
// row opens its provider's form; its handle drags it, or moves it with
// the arrows. A provider with no model yet has a row of its own.
export function Providers({
  path,
  onPath,
  heading,
}: {
  // path names the provider open in its form (newItem: a new one)
  path: string[];
  onPath: PathSetter;
  // heading is the page's title, where an open form puts its own
  heading?: HTMLElement | null;
}) {
  const { t } = useI18n();
  const [list, setList] = useState<Provider[]>([]);
  const [rows, setRows] = useState<Entry[]>([]);
  const [catalog, setCatalog] = useState<Catalog>();
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  // the form: a provider of the list, or "" for a new one; the address
  // says which
  const open = path.length === 0 ? null : path[0] === newItem ? "" : path[0];
  const setOpen = (name: string | null) =>
    onPath(name === null ? [] : [name || newItem]);
  // an address naming a provider no longer there goes back to the list
  useEffect(() => {
    if (loaded && open && !list.some((p) => p.name === open))
      onPath([], { replace: true });
  }, [loaded, open, list]);
  // dragged: the row being dragged; armed: the row whose handle is held,
  // the only one that may be dragged (a drag from the rest is a click)
  const [dragged, setDragged] = useState<string | null>(null);
  const [armed, setArmed] = useState<string | null>(null);
  // saved: the order the server has, to put again only when it changed
  const saved = useRef<string[]>([]);
  const droppedRef = useRef(false);
  const handles = useRef(new Map<string, HTMLElement>());
  function load() {
    api<{ providers: Provider[]; order: string[] }>("/v1/settings/providers")
      .then((x) => {
        const ps = x.providers ?? [];
        setList(ps);
        const es = entries(ps, x.order ?? []);
        setRows(es);
        saved.current = es.map((r) => r.ref);
        setLoaded(true);
      })
      .catch((e) => setError(message(e)));
  }
  function loadCatalog() {
    api<Catalog>("/v1/catalog")
      .then(setCatalog)
      .catch((e) => setError(message(e)));
  }
  useEffect(() => {
    load();
    loadCatalog();
  }, []);
  async function reorder(next: Entry[], focus?: string) {
    const refs = next.map((r) => r.ref);
    if (refs.join("\n") === saved.current.join("\n")) return;
    const before = saved.current;
    setRows(next);
    try {
      await api("/v1/settings/providers", "PUT", { order: refs });
      saved.current = refs;
      if (focus) handles.current.get(focus)?.focus();
    } catch (e) {
      setRows(entries(list, before));
      setError(message(e));
    }
  }
  function move(ref: string, by: number) {
    const i = rows.findIndex((r) => r.ref === ref);
    const j = i + by;
    if (i < 0 || j < 0 || j >= rows.length) return;
    const next = [...rows];
    [next[i], next[j]] = [next[j], next[i]];
    void reorder(next, ref);
  }
  // over: while dragging, the rows make room as it passes over them
  function over(target: string) {
    if (!dragged || dragged === target) return;
    const from = rows.findIndex((r) => r.ref === dragged);
    const to = rows.findIndex((r) => r.ref === target);
    if (from < 0 || to < 0) return;
    const next = [...rows];
    next.splice(to, 0, ...next.splice(from, 1));
    setRows(next);
  }
  // While a row is dragged the whole window takes its drop: taken to the
  // top, it was let go over the bar above the list, and went back (02/12).
  // Esc, or a drop outside the window, still puts it back.
  useEffect(() => {
    if (!dragged) return;
    const overIt = (e: DragEvent) => {
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    };
    const dropIt = (e: DragEvent) => {
      e.preventDefault();
      droppedRef.current = true;
    };
    window.addEventListener("dragover", overIt);
    window.addEventListener("drop", dropIt);
    return () => {
      window.removeEventListener("dragover", overIt);
      window.removeEventListener("drop", dropIt);
    };
  }, [dragged]);
  // endDrag keeps the new place when dropped, else puts it back
  function endDrag(dropped: boolean) {
    setDragged(null);
    setArmed(null);
    if (dropped) void reorder(rows);
    else setRows(entries(list, saved.current));
  }
  // remove takes a model out of the list, or a provider with none
  async function remove(path: string) {
    try {
      await api(path, "DELETE");
      load();
    } catch (e) {
      setError(message(e));
    }
  }
  // an open form waits for the catalog and the list (it starts from the
  // provider it opens); meanwhile, or if they fail, the page keeps its
  // title and the way back
  if (open !== null && (!catalog || !loaded))
    return (
      <div className="stack">
        <Heading slot={heading}>
          <button
            type="button"
            className="icon-button"
            aria-label={t("back")}
            title={t("back")}
            onClick={() => setOpen(null)}
          >
            <BackIcon size={18} />
          </button>
          <h1>{t("providers")}</h1>
        </Heading>
        <ErrorBox error={error} />
        {!error && <p className="muted">{t("loading")}</p>}
      </div>
    );
  if (open !== null && catalog && loaded)
    return (
      <ProviderForm
        key={open}
        catalog={catalog}
        provider={list.find((p) => p.name === open)}
        list={list}
        onOpen={(n) => onPath([n])}
        onForgot={loadCatalog}
        heading={heading}
        onDone={() => {
          setOpen(null);
          load();
          loadCatalog();
        }}
      />
    );
  const empty = list.filter((p) => !p.models.some((m) => !m.only_chosen));
  return (
    <div className="providers">
      <div className="providers-bar">
        <p className="muted">{t("providersHelp")}</p>
        {/* a word with the icon: the pen alone did not say it (02/12) */}
        <button
          className="primary icon-text"
          title={t("manageProviders")}
          disabled={!catalog}
          onClick={() => setOpen("")}
        >
          <SquarePenIcon size={16} />
          {t("edit")}
        </button>
      </div>
      <ErrorBox error={error} />
      {loaded && list.length === 0 && (
        <p className="muted">{t("noProviders")}</p>
      )}
      <ol className="provider-list" aria-label={t("providers")}>
        {rows.map((r) => (
          <li
            key={r.ref}
            className={`provider-row${dragged === r.ref ? " dragging" : ""}`}
            draggable={armed === r.ref}
            onDragStart={(e) => {
              droppedRef.current = false;
              setDragged(r.ref);
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("text/plain", r.ref);
            }}
            onDragEnter={() => over(r.ref)}
            onDragEnd={() => endDrag(droppedRef.current)}
          >
            <span
              ref={(b) => {
                if (b) handles.current.set(r.ref, b);
                else handles.current.delete(r.ref);
              }}
              role="button"
              tabIndex={0}
              className="icon-button grip"
              aria-label={`${r.model.id}: ${t("dragToOrder")}`}
              title={t("dragToOrder")}
              onPointerDown={() => setArmed(r.ref)}
              onPointerUp={() => setArmed(null)}
              onKeyDown={(e) => {
                if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                  e.preventDefault();
                  move(r.ref, e.key === "ArrowUp" ? -1 : 1);
                }
              }}
            >
              <GripIcon size={16} />
            </span>
            <ProviderButton
              p={r.provider}
              model={r.model}
              onOpen={() => setOpen(r.provider.name)}
            />
            <RemoveButton
              label={`${t("removeFromList")}: ${r.model.id}`}
              onRemove={() =>
                remove(
                  `/v1/settings/providers/${enc(r.provider.name)}/models/${r.model.id
                    .split("/")
                    .map(enc)
                    .join("/")}`,
                )
              }
            />
          </li>
        ))}
        {empty.map((p) => (
          <li key={p.name} className="provider-row">
            <span className="grip-space" />
            <ProviderButton p={p} onOpen={() => setOpen(p.name)} />
            <RemoveButton
              label={`${t("removeProvider")}: ${p.title || p.name}`}
              onRemove={() => remove(`/v1/settings/providers/${enc(p.name)}`)}
            />
          </li>
        ))}
      </ol>
    </div>
  );
}

// ProviderButton is a row's body: the provider, the model and what it is
// used for; it opens the provider's form.
function ProviderButton({
  p,
  model,
  onOpen,
}: {
  p: Provider;
  model?: ProviderModel;
  onOpen: () => void;
}) {
  const { t } = useI18n();
  return (
    <button
      className="provider-open"
      onClick={onOpen}
      aria-label={`${t("editProvider")}: ${p.title || p.name}${model ? ` · ${model.id}` : ""}`}
    >
      <span className="provider-name">
        <ProviderLogo name={p.native ? p.name : undefined} />
        {p.title || p.name}
      </span>
      <span className="model-id">{model?.id ?? t("noModels")}</span>
      <CapIcons caps={model?.caps ?? []} all={allCaps} />
      {!p.key_set && (
        <span
          className="key-missing"
          role="img"
          aria-label={t("keyMissing")}
          title={t("keyMissing")}
        >
          <KeyIcon size={15} />
        </span>
      )}
    </button>
  );
}

// RemoveButton is the x at a row's end.
export function RemoveButton({
  label,
  onRemove,
}: {
  label: string;
  onRemove: () => void;
}) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className="icon-button row-remove"
      aria-label={label}
      title={t("remove")}
      onClick={onRemove}
    >
      <XIcon size={15} />
    </button>
  );
}

// entries are the models in order: as the server gives it.
function entries(ps: Provider[], order: string[]): Entry[] {
  const out: Entry[] = [];
  for (const ref of order) {
    const i = ref.indexOf(":");
    const p = ps.find((x) => x.name === ref.slice(0, i));
    const model = p?.models.find((m) => m.id === ref.slice(i + 1));
    if (p && model) out.push({ ref, provider: p, model });
  }
  return out;
}

// keyPermission: the key is good but lacks the permission to list the
// models (a scoped ElevenLabs key): that permission's name, else "".
export const keyPermission = (e: unknown) =>
  e instanceof ApiError && e.code === "PROVIDER_KEY_PERMISSION"
    ? (/permission (\w+)/.exec(e.message)?.[1] ?? "")
    : "";

// keyRefused: the provider said no to the key.
export const keyRefused = (e: unknown) =>
  e instanceof ApiError && e.code === "PROVIDER_KEY_REFUSED";

export const secretPath = (name: string) => `/v1/settings/secrets/${enc(name)}`;
