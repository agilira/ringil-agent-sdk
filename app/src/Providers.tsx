import { useEffect, useRef, useState } from "react";
import { api, ApiError, enc, message } from "./api";
import {
  capIcons,
  ChevronRightIcon,
  GripIcon,
  ProviderLogo,
  XIcon,
} from "./icons";
import { useI18n, type Key } from "./i18n";
import type {
  Capability,
  Catalog,
  KeyCheck,
  Provider,
  ProviderModel,
} from "./types";
import { newItem, type PathSetter } from "./state";
import { Heading, ProviderForm } from "./ProviderForm";
import { useErrorNote } from "./notify";
import { BackButton, Notice } from "./ui";

// capKey is a capability's name for the tooltip and screen readers.
export const capKey = (c: Capability) => `cap_${c}` as Key;

// CapIcons are capabilities in a row, in the catalog's order; with
// toggle, each is a button that turns it on or off, but facts: those are
// said, never switched (a known model's senses).
export function CapIcons({
  caps,
  all,
  can,
  facts,
  toggle,
}: {
  caps: Capability[];
  all?: Capability[];
  // can: those that may be turned on; none said, all
  can?: Capability[];
  facts?: Capability[];
  toggle?: (c: Capability) => void;
}) {
  const { t } = useI18n();
  const shown = all ?? order(caps);
  return (
    <span className="caps" role={toggle ? "group" : "list"}>
      {shown.map((c) => {
        const Icon = capIcons[c];
        const on = caps.includes(c);
        return toggle && !facts?.includes(c) ? (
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
            role={toggle ? "img" : "listitem"}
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

// senses are what a model takes in or does by itself (sees, hears, reads
// PDFs, searches the web), not what it is used for. The catalog adds to
// them, read live, never takes one away (cmd/ringil withSenses).
export const senses: Capability[] = [
  "images",
  "video",
  "audio",
  "pdf",
  "web_search",
];

// vouched are the senses the engine's catalog knows live a model has (the
// settings' can): facts, never switched, never written to the file.
export const vouched = (can: Capability[]) =>
  can.filter((c) => senses.includes(c));

// shownCaps are a chosen model's capabilities as shown: as chosen, and
// the senses the catalog vouches for.
export const shownCaps = (caps: Capability[], can: Capability[]) =>
  order([...caps, ...vouched(can).filter((c) => !caps.includes(c))]);

// savedCaps are what is kept of a chosen model: what was chosen, but the
// senses the catalog vouches for (it says them, live); all as chosen when
// that would leave nothing, so a model is never dropped from the file.
export function savedCaps(caps: Capability[], can: Capability[]) {
  const kept = caps.filter((c) => !vouched(can).includes(c));
  return kept.length ? kept : caps;
}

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
  onNames,
}: {
  // path names the provider open in its form (newItem: a new one)
  path: string[];
  onPath: PathSetter;
  // heading is the page's title, where an open form puts its own
  heading?: HTMLElement | null;
  // onNames gets the names people read, by id, for the breadcrumb
  onNames?: (names: Record<string, string>) => void;
}) {
  const { t } = useI18n();
  const [list, setList] = useState<Provider[]>([]);
  const [rows, setRows] = useState<Entry[]>([]);
  const [catalog, setCatalog] = useState<Catalog>();
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useErrorNote();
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
  // a form opened starts clean: an earlier action's error is not its own
  useEffect(() => setError(""), [open, setError]);
  useEffect(() => {
    onNames?.(
      Object.fromEntries(
        list.map((p) => [
          p.name,
          catalog?.natives.find((n) => n.name === p.name)?.title ||
            p.title ||
            p.name,
        ]),
      ),
    );
  }, [list, catalog, onNames]);
  // an open form waits for the catalog and the list (it starts from the
  // provider it opens); meanwhile, or if they fail, the page keeps its
  // title and the way back
  if (open !== null && (!catalog || !loaded))
    return (
      <div className="stack">
        <Heading slot={heading}>
          <BackButton onClick={() => setOpen(null)} />
          <h1>{t("providers")}</h1>
        </Heading>
        {error ? (
          <Notice>{error}</Notice>
        ) : (
          <p className="muted">{t("loading")}</p>
        )}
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
        {/* another page: its name and an arrow, not "Edit" (03/12) */}
        <button
          className="primary icon-text"
          disabled={!catalog}
          onClick={() => setOpen("")}
        >
          {t("manageProviders")}
          <ChevronRightIcon size={16} />
        </button>
      </div>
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
  // the label replaces the button's content: the dot's word goes in it
  const said = rowSaid(p);
  return (
    <button
      className="provider-open"
      onClick={onOpen}
      // its name is what it shows (its dot says its state), then what it
      // does, for screen readers only: a name that starts elsewhere is not the
      // one a voice user says (WCAG 2.5.3, axe 05/12)
    >
      <span className="provider-name">
        <ProviderLogo name={p.native ? p.name : undefined} />
        {p.title || p.name}
      </span>
      <span className="model-cell">
        <span className="model-id">{model?.id ?? t("noModels")}</span>
        <StateDot said={said} />
      </span>
      <CapIcons caps={model?.caps ?? []} all={allCaps} />
      <span className="sr-only"> · {t("editProvider")}</span>
    </button>
  );
}

// Reach is whether a server on this machine answers.
export type Reach = "up" | "down";

// Said is a dot's state: green, it works; red, it cannot answer; grey, a
// key kept but not tried yet; light, no key.
type Said = { cls: "ok" | "bad" | "unchecked" | "none"; label: Key };

// dotSaid is what a provider's dot says (03/12): a server on this machine
// by whether it answers, a key by its last answer. missingBad: a key
// missing is red (the list's rows: that model cannot answer), else light.
export function dotSaid(
  k: { set: boolean; check?: KeyCheck; local?: boolean; reach?: Reach },
  missingBad = false,
): Said | null {
  if (k.local)
    return k.reach === "up"
      ? { cls: "ok", label: "serverUp" }
      : k.reach === "down"
        ? { cls: "bad", label: "serverDown" }
        : null;
  if (!k.set) return { cls: missingBad ? "bad" : "none", label: "keyMissing" };
  if (k.check === "ok") return { cls: "ok", label: "verified" };
  if (k.check === "refused") return { cls: "bad", label: "keyRefused" };
  return { cls: "unchecked", label: "keyUnchecked" };
}

// StateDot is a provider at a glance: green, red, grey, light (03/12:
// dots everywhere, clearer than keys).
export function StateDot({ said }: { said: Said | null }) {
  const { t } = useI18n();
  if (!said) return null;
  return (
    <span
      className={`key-dot ${said.cls}`}
      role="img"
      aria-label={t(said.label)}
      title={t(said.label)}
    />
  );
}

// rowSaid is a list row's dot: its provider's server or key.
export const rowSaid = (p: Provider) =>
  dotSaid(
    { set: p.key_set, check: p.key_check, local: p.no_key, reach: p.reach },
    true,
  );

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
