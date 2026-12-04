import { useEffect, useRef, useState } from "react";
import { api, ApiError, enc, message } from "./api";
import {
  CheckIcon,
  ChevronRightIcon,
  GripIcon,
  KeyOffIcon,
  PlusIcon,
  ProviderLogo,
  RefreshIcon,
  TrashIcon,
  XIcon,
} from "./icons";
import { useI18n } from "./i18n";
import { newItem, type PathSetter } from "./state";
import { useConfirm } from "./ui";
import { BackButton, Heading, maskKey } from "./ProviderForm";
import {
  dotSaid,
  StateDot,
  keyRefused,
  RemoveButton,
  secretPath,
} from "./Providers";
import type { KeyCheck } from "./types";
import { useErrorNote } from "./notify";

// SearchNative is a search provider ringil knows, with its key's state.
export type SearchNative = {
  name: string;
  title: string;
  key: string;
  key_set: boolean;
  key_hint?: string;
  key_check?: KeyCheck;
  // always: it searches for every model, those that search by themselves too
  always?: boolean;
};
type SearchSettings = { natives: SearchNative[]; list: string[] };

// SearchProviders is the web search's list, in order, as the models'
// (Providers): the first with a key searches, the next stand in when it
// does not answer. The same rows,
// handles and form as the models'; path names the one open in its form
// (newItem: the choice of one to add).
export function SearchProviders({
  path,
  onPath,
  heading,
}: {
  path: string[];
  onPath: PathSetter;
  heading?: HTMLElement | null;
}) {
  const { t } = useI18n();
  const [data, setData] = useState<SearchSettings>();
  const [, setError] = useErrorNote();
  const [dragged, setDragged] = useState<string | null>(null);
  const [armed, setArmed] = useState<string | null>(null);
  const [rows, setRows] = useState<string[]>([]);
  const dropped = useRef(false);
  const handles = useRef(new Map<string, HTMLElement>());
  const open = path[0] ?? null;
  function load() {
    api<SearchSettings>("/v1/settings/search")
      .then((d) => {
        setData(d);
        setRows(d.list);
      })
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  const native = (name: string) => data?.natives.find((n) => n.name === name);
  // putList puts the list in order; "" when done, else why not (the form
  // open says it, as the page's own box is not shown then)
  async function putList(next: string[], focus?: string): Promise<string> {
    const before = data?.list ?? [];
    setError("");
    setRows(next);
    try {
      await api("/v1/settings/search", "PUT", { order: next });
      // one taken off the list loses its mark, as on the server
      setData(
        (d) =>
          d && {
            ...d,
            list: next,
            natives: d.natives.map((x) =>
              next.includes(x.name) ? x : { ...x, always: false },
            ),
          },
      );
      if (focus) handles.current.get(focus)?.focus();
      return "";
    } catch (e) {
      setRows(before);
      setError(message(e));
      return message(e);
    }
  }
  function move(name: string, by: number) {
    const i = rows.indexOf(name);
    const j = i + by;
    if (i < 0 || j < 0 || j >= rows.length) return;
    const next = [...rows];
    [next[i], next[j]] = [next[j], next[i]];
    void putList(next, name);
  }
  function over(target: string) {
    if (!dragged || dragged === target) return;
    const next = [...rows];
    next.splice(
      next.indexOf(target),
      0,
      ...next.splice(next.indexOf(dragged), 1),
    );
    setRows(next);
  }
  // the whole window takes the drop while a row is dragged, as the models'
  useEffect(() => {
    if (!dragged) return;
    const overIt = (e: DragEvent) => {
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    };
    const dropIt = (e: DragEvent) => {
      e.preventDefault();
      dropped.current = true;
    };
    window.addEventListener("dragover", overIt);
    window.addEventListener("drop", dropIt);
    return () => {
      window.removeEventListener("dragover", overIt);
      window.removeEventListener("drop", dropIt);
    };
  }, [dragged]);
  function endDrag() {
    setDragged(null);
    setArmed(null);
    if (dropped.current && rows.join() !== data?.list.join())
      void putList(rows);
    else setRows(data?.list ?? []);
  }
  if (open === newItem && data)
    return (
      <SearchPick
        data={data}
        heading={heading}
        onBack={() => onPath([])}
        onOpen={(n) => onPath([n])}
        onAdd={(n) => void putList([...data.list.filter((x) => x !== n), n])}
      />
    );
  const opened = open ? native(open) : undefined;
  if (opened && data)
    return (
      <SearchForm
        key={opened.name}
        n={opened}
        inList={data.list.includes(opened.name)}
        heading={heading}
        onAlways={(always) =>
          setData(
            (d) =>
              d && {
                ...d,
                natives: d.natives.map((x) =>
                  x.name === opened.name ? { ...x, always } : x,
                ),
              },
          )
        }
        onAdd={() =>
          putList([...data.list.filter((x) => x !== opened.name), opened.name])
        }
        onRemove={async () => {
          const why = await putList(data.list.filter((x) => x !== opened.name));
          if (!why) onPath([]);
          return why;
        }}
        onBack={() => {
          onPath([]);
          load();
        }}
      />
    );
  return (
    <div className="providers">
      <div className="providers-bar">
        <p className="muted">{t("searchProvidersHelp")}</p>
        <button
          className="primary icon-text"
          disabled={!data}
          onClick={() => onPath([newItem])}
        >
          {t("manageSearchProviders")}
          <ChevronRightIcon size={16} />
        </button>
      </div>
      {data && rows.length === 0 && (
        <p className="muted">{t("noSearchProviders")}</p>
      )}
      <ol className="provider-list" aria-label={t("webSearch")}>
        {rows.map((name) => {
          const n = native(name);
          if (!n) return null;
          const said = dotSaid({ set: n.key_set, check: n.key_check }, true);
          return (
            <li
              key={name}
              className={`provider-row${dragged === name ? " dragging" : ""}`}
              draggable={armed === name}
              onDragStart={(e) => {
                dropped.current = false;
                setDragged(name);
                e.dataTransfer.effectAllowed = "move";
                e.dataTransfer.setData("text/plain", name);
              }}
              onDragEnter={() => over(name)}
              onDragEnd={endDrag}
            >
              <span
                ref={(b) => {
                  if (b) handles.current.set(name, b);
                  else handles.current.delete(name);
                }}
                role="button"
                tabIndex={0}
                className="icon-button grip"
                aria-label={`${n.title}: ${t("dragToOrder")}`}
                title={t("dragToOrder")}
                onPointerDown={() => setArmed(name)}
                onPointerUp={() => setArmed(null)}
                onKeyDown={(e) => {
                  if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                    e.preventDefault();
                    move(name, e.key === "ArrowUp" ? -1 : 1);
                  }
                }}
              >
                <GripIcon size={16} />
              </span>
              <button
                className="provider-open"
                onClick={() => onPath([name])}
                aria-label={`${t("editProvider")}: ${n.title}${said ? ` · ${t(said.label)}` : ""}`}
              >
                <span className="provider-name model-cell">
                  <ProviderLogo name={n.name} />
                  {n.title}
                  <StateDot said={said} />
                </span>
              </button>
              <RemoveButton
                label={`${t("removeFromList")}: ${n.title}`}
                onRemove={() => void putList(rows.filter((x) => x !== name))}
              />
            </li>
          );
        })}
      </ol>
    </div>
  );
}

// SearchPick is the choice of a search provider, as the models' Pick: one
// in the list opens its form, another opens it to add; one with a key
// not in the list is added with its + at once (03/12).
function SearchPick({
  data,
  heading,
  onBack,
  onOpen,
  onAdd,
}: {
  data: SearchSettings;
  heading?: HTMLElement | null;
  onBack: () => void;
  onOpen: (name: string) => void;
  onAdd: (name: string) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="stack provider-pick">
      <Heading slot={heading}>
        <BackButton onClick={onBack} />
        <h1>{t("manageSearchProviders")}</h1>
      </Heading>
      <div className="card-list">
        {data.natives.map((n) => (
          <div key={n.name} className="pick-tile wide-side">
            <button className="item-card" onClick={() => onOpen(n.name)}>
              <span className="item-card-text">
                <strong className="with-logo">
                  <ProviderLogo name={n.name} />
                  {n.title}
                </strong>
              </span>
            </button>
            <span className="pick-side">
              {n.key_set && !data.list.includes(n.name) && (
                <button
                  type="button"
                  className="icon-text pick-add"
                  aria-label={`${t("addToList")}: ${n.title}`}
                  onClick={() => onAdd(n.name)}
                >
                  <PlusIcon size={14} />
                  {t("addToList")}
                </button>
              )}
              <StateDot
                said={dotSaid({ set: n.key_set, check: n.key_check })}
              />
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

// SearchForm is a search provider's key, tried with Verify, as a model
// provider's; Save keeps the key and puts it in the list.
function SearchForm({
  n,
  inList,
  heading,
  onAlways,
  onAdd,
  onRemove,
  onBack,
}: {
  n: SearchNative;
  inList: boolean;
  heading?: HTMLElement | null;
  onAlways: (always: boolean) => void;
  // onAdd, onRemove: "" when done, else why not
  onAdd: () => Promise<string>;
  onRemove: () => Promise<string>;
  onBack: () => void;
}) {
  const { t } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const [key, setKey] = useState("");
  const [hint, setHint] = useState(n.key_hint ?? (n.key_set ? "••••••••" : ""));
  const [state, setState] = useState<"" | "busy" | "ok" | "refused">("");
  const [, setError] = useErrorNote();
  const [alwaysBusy, setAlwaysBusy] = useState(false);
  // verifyReq: only the last verify started says how it went
  const verifyReq = useRef(0);
  async function keepKey() {
    if (!key) return;
    await api(secretPath(n.key), "PUT", { value: key });
    setHint(maskKey(key));
    setKey("");
  }
  // verify tries the key typed, kept first, else the one kept
  async function verify() {
    const req = ++verifyReq.current;
    setState("busy");
    setError("");
    try {
      await keepKey();
      await api(`/v1/settings/search/${enc(n.name)}/verify`, "POST");
      if (req === verifyReq.current) setState("ok");
    } catch (e) {
      if (req !== verifyReq.current) return;
      setState(keyRefused(e) ? "refused" : "");
      if (!keyRefused(e)) setError(message(e));
    }
  }
  // save keeps the key, puts the provider in the list, and tries it
  async function save() {
    if (state === "busy") return;
    setError("");
    try {
      await keepKey();
    } catch (e) {
      return setError(message(e));
    }
    if (!inList) {
      const why = await onAdd();
      if (why) return setError(why);
    }
    await verify();
  }
  // setAlways: it searches for every model, or only for those that do
  // not search by themselves
  // (saved but not in force yet is still saved: the box keeps the tick)
  async function setAlways(always: boolean) {
    setError("");
    setAlwaysBusy(true);
    try {
      await api(`/v1/settings/search/${enc(n.name)}`, "PUT", { always });
      onAlways(always);
    } catch (e) {
      if (e instanceof ApiError && e.code === "SETTINGS_NOT_APPLIED")
        onAlways(always);
      setError(message(e));
    } finally {
      setAlwaysBusy(false);
    }
  }
  async function forgetKey() {
    if (!(await ask(t("deleteKeyConfirm"), t("delete")))) return;
    verifyReq.current++;
    try {
      await api(secretPath(n.key), "DELETE");
      setHint("");
      setState("");
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <form
      className="provider-form stack"
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      {confirmDialog}
      <Heading slot={heading}>
        <BackButton onClick={onBack} />
        <h1 className="with-logo">
          <ProviderLogo name={n.name} size={22} />
          {n.title}
        </h1>
        {inList && (
          <button
            type="button"
            className="icon-button"
            aria-label={t("removeFromList")}
            title={t("removeFromList")}
            onClick={() => void onRemove().then(setError)}
          >
            <TrashIcon size={18} />
          </button>
        )}
      </Heading>
      <div className="actions key-row">
        <label className="grow">
          {t("key")}
          <input
            type="password"
            autoComplete="off"
            className={hint ? "key-kept" : ""}
            value={key}
            placeholder={hint}
            onChange={(e) => setKey(e.target.value)}
          />
        </label>
        {(key || !inList) && (
          <button
            type="submit"
            className="primary"
            disabled={state === "busy" || (!key && !hint)}
          >
            {t("save")}
          </button>
        )}
        <button
          type="button"
          disabled={state === "busy" || (!hint && !key)}
          onClick={() => void verify()}
        >
          <RefreshIcon size={16} />{" "}
          {t(state === "busy" ? "verifying" : "verify")}
        </button>
        {state === "ok" ? (
          <span
            className="verify-ok"
            role="img"
            aria-label={t("verified")}
            title={t("verified")}
          >
            <CheckIcon size={18} />
          </span>
        ) : state === "refused" ? (
          <span
            className="verify-no"
            role="img"
            aria-label={t("keyRefused")}
            title={t("keyRefused")}
          >
            <XIcon size={18} />
          </span>
        ) : null}
        {hint && (
          <button
            type="button"
            className="icon-button"
            aria-label={t("deleteKey")}
            title={t("deleteKey")}
            onClick={() => void forgetKey()}
          >
            <KeyOffIcon size={18} />
          </button>
        )}
      </div>
      {inList && hint && (
        <label>
          <input
            type="checkbox"
            checked={!!n.always}
            disabled={alwaysBusy}
            onChange={(e) => void setAlways(e.target.checked)}
          />
          {t("useAlways")}
        </label>
      )}
    </form>
  );
}
