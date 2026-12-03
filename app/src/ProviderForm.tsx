import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { api, enc, message } from "./api";
import {
  ChevronLeftIcon,
  CheckIcon,
  KeyOffIcon,
  RefreshIcon,
  TrashIcon,
  XIcon,
  PlusIcon,
  ProviderLogo,
} from "./icons";
import { useI18n, type Key } from "./i18n";
import type {
  Capability,
  Catalog,
  CustomProvider,
  Native,
  Provider,
  ProviderModel,
  Verified,
} from "./types";
import { ErrorBox, useConfirm } from "./ui";
import {
  allCaps,
  CapIcons,
  dotSaid,
  StateDot,
  keyPermission,
  keyRefused,
  order,
  secretPath,
} from "./Providers";

// Row is a model in the form: use, it is chosen, and caps are what it is
// used for; not chosen, caps are what it can do. can is what the catalog
// knows it can do (none: it does not know it, and any may be turned on).
// Those chosen come first, in their order (for a capability two have, the
// first answers), then the others listed.
type Row = {
  id: string;
  // title is the provider's own name for it ("Nano Banana Pro")
  title?: string;
  use: boolean;
  caps: Capability[];
  can: Capability[];
};
const inUse = (r: Row) => r.use;

const providerName = /^[a-z0-9][a-z0-9_-]{0,63}$/;
// shownUnused bounds the models not in use listed at once: a search
// finds the others.
const shownUnused = 40;

// ProviderForm adds a provider, or changes one: a native (its address
// and key's name are known) or an OpenAI-compatible one (name, endpoint,
// key). Verify asks the provider for its models; each has the
// capabilities' icons: turned on, what the model is used for (glm for
// text, gemma for images). Where two do the same, the first answers.
export function ProviderForm({
  catalog,
  provider,
  list,
  onOpen,
  onForgot,
  onDone,
  heading,
}: {
  catalog: Catalog;
  provider?: Provider;
  // list are the providers already in the list: the add list opens them
  list: Provider[];
  onOpen?: (name: string) => void;
  // onForgot: a remembered provider was forgotten (the catalog is old)
  onForgot?: (name: string) => void;
  onDone: () => void;
  // heading is the page's title, where the screen's own goes (Heading)
  heading?: HTMLElement | null;
}) {
  const taken = list.map((p) => p.name);
  const { t } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const nativeOf = (name: string) =>
    catalog.natives.find((n) => n.name === name);
  const [picked, setPicked] = useState<Native | "compatible" | null>(
    provider ? (nativeOf(provider.name) ?? "compatible") : null,
  );
  const native = picked && picked !== "compatible" ? picked : undefined;
  const [name, setName] = useState(provider?.name ?? "");
  // title is the name people read ("RouterHub"); name, its id, follows it
  // for a new one of one's own
  const [title, setTitle] = useState(provider?.title || provider?.name || "");
  // fixed: the id is set (a provider of the list, or one remembered)
  const [fixed, setFixed] = useState(!!provider);
  // ownKey is the key's name a remembered provider had
  const [ownKey, setOwnKey] = useState("");
  const [base, setBase] = useState(provider?.base ?? "");
  const [key, setKey] = useState("");
  const [voice, setVoice] = useState(provider?.voice ?? "");
  // params: the parts of a native's address one gives (Azure's resource)
  const [params, setParams] = useState<Record<string, string>>(
    provider?.params ?? {},
  );
  const [rows, setRows] = useState<Row[]>(
    (provider?.models ?? []).map((m) => ({
      id: m.id,
      caps: m.caps,
      use: true,
      can: m.can ?? [],
    })),
  );
  const [search, setSearch] = useState("");
  // listed are the models' ids as the provider lists them
  const [listed, setListed] = useState<string[]>([]);
  const [added, setAdded] = useState("");
  const [state, setState] = useState<"" | "busy" | "ok" | "saved" | "refused">(
    "",
  );
  // byHand: its models are the user's names (Azure's deployments)
  const [byHand, setByHand] = useState(false);
  // hint shows which key is kept: its first and last four characters
  const [hint, setHint] = useState(provider?.key_hint ?? "");
  const [error, setError] = useState("");
  const verifyReq = useRef(0);
  // the key's secret: a native's own (or the one its entry names), else
  // NAME_API_KEY
  const keyName =
    provider?.key ||
    native?.key ||
    ownKey ||
    (native ? "" : `${name.toUpperCase().replace(/-/g, "_")}_API_KEY`);
  const needsKey = !native?.signin && !native?.local;
  // signedIn: a subscription's sign-in is there (ChatGPT)
  const [signedIn, setSignedIn] = useState(!!provider?.key_set);
  useEffect(() => {
    if (provider) void verify();
  }, []);
  // choose starts a new provider from nothing: what another one picked
  // before (and left with back) does not carry over
  function choose(p: Native | "compatible", own?: CustomProvider) {
    verifyReq.current++;
    setPicked(p);
    setError("");
    setName(own?.name ?? (p === "compatible" ? "" : p.name));
    setTitle(own?.title || own?.name || "");
    setFixed(!!own);
    setOwnKey(own?.key ?? "");
    setBase(own?.base ?? "");
    setKey("");
    setVoice("");
    setParams({});
    setRows([]);
    setListed([]);
    setSearch("");
    setState("");
    setHint("");
    if (p !== "compatible") setHint(p.key_hint ?? "");
    // its key is there already, or it needs none: its models at once
    if (
      p !== "compatible" &&
      !p.params?.length &&
      (p.signin || p.local || p.key_hint)
    )
      void verify(p.name);
    if (own) void verify(own.name, own.base, own.key);
  }
  function nameError() {
    if (!providerName.test(name) || (!provider && taken.includes(name)))
      return t("providerName");
    if (!native && nativeOf(name) && !provider) return t("providerName");
    return "";
  }
  async function keepKey() {
    if (key && keyName) {
      await api(secretPath(keyName), "PUT", { value: key });
      setHint(maskKey(key));
      setKey("");
    }
  }
  async function forgetKey() {
    if (!keyName || !(await ask(t("deleteKeyConfirm"), t("delete")))) return;
    try {
      await api(secretPath(keyName), "DELETE");
      setHint("");
      setState("");
    } catch (e) {
      setError(message(e));
    }
  }
  // verify asks for the models of as, at the address and with the key's
  // name given (a remembered provider, before its state is set)
  async function verify(as = name, at = base, keyAs = keyName) {
    const req = ++verifyReq.current;
    setState("busy");
    setError("");
    try {
      await keepKey();
      if (req !== verifyReq.current) return;
      // a native's address and key are its own; a name of one's own
      // never is a native's
      const body = nativeOf(as)
        ? nativeOf(as)?.params?.length && !provider?.base
          ? { params }
          : {}
        : {
            base: at,
            ...(keyAs && (key || provider?.key || ownKey || keyAs !== keyName)
              ? { key: keyAs }
              : {}),
          };
      const v = await api<Verified>(
        `/v1/settings/providers/${enc(as)}/verify`,
        "POST",
        body,
      );
      if (req !== verifyReq.current) return;
      setRows((r) => merged(r, v));
      if (v.key_hint) setHint(v.key_hint);
      setListed(v.models.map((m) => m.id));
      setState(v.saved ? "saved" : "ok");
      setByHand(!!v.by_hand);
      if (nativeOf(as)?.signin) setSignedIn(true);
    } catch (e) {
      if (req !== verifyReq.current) return;
      // a subscription not signed in yet: the button says it, not an error
      if (nativeOf(as)?.signin) {
        setSignedIn(false);
        setState("");
      } else if (keyRefused(e)) setState("refused");
      else if (keyPermission(e)) {
        setState("");
        setError(t("keyPermission").replace("{perm}", keyPermission(e)));
      } else {
        setState("");
        setError(message(e));
      }
    }
  }
  // addModel puts the name typed among the models in use.
  function addModel() {
    const id = added.trim();
    if (id && !rows.some((r) => r.id === id))
      setRows((rs) => [
        ...rs.filter(inUse),
        { id, use: true, caps: ["text"], can: [] },
        ...rs.filter((r) => !inUse(r)),
      ]);
    setAdded("");
  }
  async function save(e: FormEvent) {
    e.preventDefault();
    const bad = native ? "" : nameError();
    if (bad) {
      setError(bad);
      return;
    }
    setError("");
    try {
      await keepKey();
      const own = !native;
      const hasKey =
        own && keyName && (key || provider?.key || ownKey || state === "ok");
      await api(`/v1/settings/providers/${enc(name)}`, "PUT", {
        ...(own ? { base, ...(title ? { title } : {}) } : {}),
        ...(!own && provider?.base ? { base: provider.base } : {}),
        ...(asked.length ? { params } : {}),
        ...(hasKey
          ? { key: keyName }
          : provider?.key
            ? { key: provider.key }
            : {}),
        ...(speaks ? { voice } : {}),
        models: used
          .filter((r) => r.caps.length > 0)
          .map((r) => ({ id: r.id, caps: r.caps })),
      });
      onDone();
    } catch (err) {
      setError(message(err));
    }
  }
  async function remove() {
    if (!(await ask(t("removeProviderConfirm"), t("removeProvider")))) return;
    try {
      await api(`/v1/settings/providers/${enc(name)}`, "DELETE");
      onDone();
    } catch (e) {
      setError(message(e));
    }
  }
  const used = rows.filter(inUse);
  // asked: the parts of its address, unless ringil.yaml gives it another
  // address of its own
  const asked = provider?.base ? [] : (native?.params ?? []);
  const paramsGiven = asked.every((p) => !!params[p]?.trim());
  const speaks = used.some((r) => r.caps.includes("speech"));
  // the whole list, as the provider gives it: what each model offers
  const all = rows
    .filter((r) => r.id.toLowerCase().includes(search.toLowerCase()))
    .sort((a, b) => rank(listed, a.id) - rank(listed, b.id))
    .slice(0, shownUnused);
  const onCaps = (id: string, c: Capability) =>
    setRows((rs) => toggled(rs, id, c));
  const onUse = (id: string) => setRows((rs) => chosen(rs, id));
  if (!picked)
    return (
      <Pick
        catalog={catalog}
        list={list}
        onPick={choose}
        onOpen={(n) => onOpen?.(n)}
        onForget={async (n) => {
          try {
            await api(`/v1/catalog/custom/${enc(n)}`, "DELETE");
            onForgot?.(n);
          } catch (e) {
            setError(message(e));
          }
        }}
        onBack={onDone}
        heading={heading}
      />
    );
  return (
    <form className="provider-form stack" onSubmit={save}>
      {confirmDialog}
      <Heading slot={heading}>
        <BackButton
          onClick={
            provider
              ? onDone
              : () => {
                  verifyReq.current++;
                  setPicked(null);
                }
          }
        />
        <h1 className="with-logo">
          <ProviderLogo name={native?.name} size={22} />
          {native?.title || title || name || t("compatible")}
        </h1>
        {provider && (
          <button
            type="button"
            className="icon-button"
            aria-label={t("removeProvider")}
            title={t("removeProvider")}
            onClick={remove}
          >
            <TrashIcon size={18} />
          </button>
        )}
      </Heading>
      {!native && (
        <>
          <label>
            {t("providerName")}
            <input
              required
              value={title}
              placeholder={t("providerNameExample")}
              onChange={(e) => {
                setTitle(e.target.value);
                if (!fixed) setName(slug(e.target.value));
              }}
            />
            {name && <span className="muted provider-id">{name}</span>}
          </label>
          <label>
            {t("endpoint")}
            <input
              required
              type="url"
              placeholder="https://llm.example.com/v1"
              value={base}
              onChange={(e) => setBase(e.target.value)}
            />
          </label>
        </>
      )}
      {asked.map((p) => (
        <label key={p}>
          {t(`param_${p}` as Key)}
          <input
            required
            value={params[p] ?? ""}
            placeholder={paramExample[p]}
            onChange={(e) =>
              setParams({ ...params, [p]: e.target.value.trim() })
            }
          />
        </label>
      ))}
      {native?.signin ? (
        <SignInRow
          signedIn={signedIn}
          verifying={state === "busy"}
          onVerify={() => void verify()}
          onChange={(now) => {
            setSignedIn(now);
            if (now) void verify(name);
            else setRows((rs) => rs.filter(inUse));
          }}
        />
      ) : native?.local ? (
        <p className="muted">{t("localHelp")}</p>
      ) : null}
      {!native?.signin && (
        <>
          <div className="actions key-row">
            {needsKey && (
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
            )}
            {needsKey && key && (
              <button
                type="button"
                className="primary"
                disabled={!paramsGiven}
                onClick={() => void verify()}
              >
                {t("save")}
              </button>
            )}
            <button
              type="button"
              disabled={state === "busy" || (!native && !base) || !paramsGiven}
              onClick={() => void verify()}
            >
              <RefreshIcon size={16} />{" "}
              {t(state === "busy" ? "verifying" : "verify")}
            </button>
            {state === "ok" || state === "saved" ? (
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
            {needsKey && hint && (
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
        </>
      )}
      <p role="status" className="muted">
        {state === "saved"
          ? t("verifiedSaved")
          : state === "refused"
            ? t("keyRefused")
            : state === "ok" && byHand
              ? t(
                  native?.name === "azure"
                    ? "addDeployments"
                    : "addModelsByHand",
                )
              : ""}
      </p>
      <ErrorBox error={error} />
      <ModelRows
        title={t("providerModels")}
        rows={used}
        onUse={onUse}
        onCaps={onCaps}
      />
      <div className="actions">
        <label className="grow">
          {t("searchModels")}
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
        <label className="grow">
          {t("addModel")}
          <span className="add-model">
            <input
              value={added}
              placeholder="model-id"
              onChange={(e) => setAdded(e.target.value)}
              onKeyDown={(e) => {
                if (e.key !== "Enter") return;
                e.preventDefault();
                addModel();
              }}
            />
            <button
              type="button"
              className="icon-button"
              aria-label={t("addModel")}
              title={t("addModel")}
              disabled={!added.trim()}
              onClick={addModel}
            >
              <PlusIcon size={18} />
            </button>
          </span>
        </label>
      </div>
      <ModelRows rows={all} onUse={onUse} />
      {speaks && (
        <label>
          {t("voice")}
          <input value={voice} onChange={(e) => setVoice(e.target.value)} />
        </label>
      )}
      <button className="primary">{t("save")}</button>
    </form>
  );
}

// Pick is the first step of a new provider: one the app knows, or one of
// one's own that speaks OpenAI's API.
function Pick({
  catalog,
  list,
  onPick,
  onOpen,
  onForget,
  onBack,
  heading,
}: {
  catalog: Catalog;
  list: Provider[];
  onPick: (p: Native | "compatible", own?: CustomProvider) => void;
  onOpen: (name: string) => void;
  onForget: (name: string) => void;
  onBack: () => void;
  heading?: HTMLElement | null;
}) {
  const { t } = useI18n();
  const [search, setSearch] = useState("");
  const q = search.trim().toLowerCase();
  const found = (name: string, title: string) =>
    !q || title.toLowerCase().includes(q) || name.toLowerCase().includes(q);
  const inList = (name: string) => list.some((p) => p.name === name);
  // one's own: those remembered, and those of the list made before
  const own: CustomProvider[] = [
    ...catalog.custom,
    ...list
      .filter(
        (p) => !p.native && !catalog.custom.some((c) => c.name === p.name),
      )
      .map((p) => ({
        name: p.name,
        title: p.title,
        base: p.base ?? "",
        key: p.key,
      })),
  ];
  const natives = catalog.natives.filter((n) => found(n.name, n.title));
  const owned = own.filter((c) => found(c.name, c.title || c.name));
  // saidOf is a tile's dot: the list's provider first (it may use a key
  // of another name, or another address), else the catalog's (03/12)
  const saidOf = (name: string, n?: Native, c?: CustomProvider) => {
    const p = list.find((x) => x.name === name);
    if (p)
      return dotSaid({
        set: p.key_set,
        check: p.key_check,
        local: p.no_key,
        reach: p.reach,
      });
    if (n?.local) return dotSaid({ set: true, local: true, reach: n.reach });
    if (n && !n.signin)
      return dotSaid({ set: !!n.key_hint, check: n.key_check });
    // a sign-in not in the list: the catalog does not say it (audit 03/12)
    if (n) return null;
    if (!c) return null;
    return c.key
      ? dotSaid({ set: !!c.key_set, check: c.key_check })
      : dotSaid({ set: true, local: true, reach: c.reach });
  };
  const tile = (
    name: string,
    title: string,
    logo: string | undefined,
    pick: () => void,
    forget?: () => void,
    n?: Native,
    c?: CustomProvider,
  ) => {
    const said = saidOf(name, n, c);
    return (
      <div key={name} className="pick-tile">
        <button
          className="item-card"
          onClick={inList(name) ? () => onOpen(name) : pick}
        >
          <span className="item-card-text">
            <strong className="with-logo">
              <ProviderLogo name={logo} />
              {title}
            </strong>
          </span>
        </button>
        <span className="pick-side">
          <StateDot said={said} />
          {forget && !inList(name) && (
            <button
              type="button"
              className="icon-button pick-forget"
              aria-label={`${t("forgetProvider")}: ${title}`}
              title={t("forgetProvider")}
              onClick={forget}
            >
              <XIcon size={14} />
            </button>
          )}
        </span>
      </div>
    );
  };
  return (
    <div className="stack provider-pick">
      <Heading slot={heading}>
        <BackButton onClick={onBack} />
        <h1>{t("manageProviders")}</h1>
      </Heading>
      <div className="providers-bar">
        <input
          type="search"
          value={search}
          placeholder={t("searchProviders")}
          aria-label={t("searchProviders")}
          onChange={(e) => setSearch(e.target.value)}
        />
        <button
          className="icon-button primary-icon"
          aria-label={`${t("addNew")}: ${t("addNewHelp")}`}
          title={`${t("addNew")}: ${t("addNewHelp")}`}
          onClick={() => onPick("compatible")}
        >
          <PlusIcon size={18} />
        </button>
      </div>
      {natives.length + owned.length === 0 && (
        <p className="muted">{t("noProvidersMatch")}</p>
      )}
      <div className="card-list">
        {natives.map((n) =>
          tile(n.name, n.title, n.name, () => onPick(n), undefined, n),
        )}
        {owned.map((c) =>
          tile(
            c.name,
            c.title || c.name,
            undefined,
            () => onPick("compatible", c),
            catalog.custom.some((x) => x.name === c.name)
              ? () => onForget(c.name)
              : undefined,
            undefined,
            c,
          ),
        )}
      </div>
    </div>
  );
}

// SignInRow signs in to a subscription in the browser, from the app: the
// page opens in a new tab (in a container, with a code to type there), and
// the row follows the sign-in until it is done.
function SignInRow({
  signedIn,
  verifying,
  onVerify,
  onChange,
}: {
  signedIn: boolean;
  verifying: boolean;
  onVerify: () => void;
  onChange: (signedIn: boolean) => void;
}) {
  const { t } = useI18n();
  const [flow, setFlow] = useState<SignInState>({ state: "" });
  const [error, setError] = useState("");
  useEffect(() => {
    if (flow.state !== "pending") return;
    const id = window.setInterval(async () => {
      try {
        const now = await api<SignInState>(signInPath);
        setFlow(now);
        if (now.state === "done") onChange(true);
        if (now.state === "failed") setError(now.error || t("error"));
      } catch (e) {
        setError(message(e));
      }
    }, 1500);
    return () => window.clearInterval(id);
  }, [flow.state]);
  async function signIn() {
    setError("");
    // the tab opens on the click (a browser lets it then), the page after
    const tab = window.open("", "_blank");
    try {
      const now = await api<SignInState>(signInPath, "POST");
      setFlow(now);
      if (now.url && tab) {
        tab.opener = null;
        tab.location.href = now.url;
      } else tab?.close();
    } catch (e) {
      tab?.close();
      setError(message(e));
    }
  }
  async function signOut() {
    setError("");
    try {
      await api("/v1/settings/providers/chatgpt/signout", "POST");
      setFlow({ state: "" });
      onChange(false);
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <div className="stack">
      <div className="actions signin-row">
        {signedIn ? (
          <>
            <span>{t("signedIn")}</span>
            <span className="verify-ok" role="img" aria-label={t("signedIn")}>
              <CheckIcon size={18} />
            </span>
            <button type="button" disabled={verifying} onClick={onVerify}>
              <RefreshIcon size={16} /> {t(verifying ? "verifying" : "verify")}
            </button>
            <button type="button" onClick={() => void signOut()}>
              {t("signout")}
            </button>
          </>
        ) : (
          <button
            type="button"
            className="primary"
            disabled={flow.state === "pending"}
            onClick={() => void signIn()}
          >
            {t(flow.state === "pending" ? "signingIn" : "signIn")}
          </button>
        )}
      </div>
      {!signedIn && flow.state === "pending" && flow.code && (
        <p role="status">
          {t("signInCode")} <strong className="signin-code">{flow.code}</strong>{" "}
          <a href={flow.url} target="_blank" rel="noreferrer">
            {flow.url}
          </a>
        </p>
      )}
      <ErrorBox error={error} />
    </div>
  );
}

type SignInState = {
  state: "" | "pending" | "done" | "failed";
  url?: string;
  code?: string;
  error?: string;
};
const signInPath = "/v1/settings/providers/chatgpt/signin";

// slug is a name people read as a provider's id: lowercase letters,
// digits, - and _ ("RouterHub" → "routerhub", "My Server" → "my-server").
function slug(title: string) {
  return title
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[^a-z0-9_-]+/g, "-")
    .replace(/^[-_]+|-+$/g, "")
    .slice(0, 64);
}

// ModelRows are models with a box to choose them. With onCaps they are
// the chosen ones, with all they offer on: a click turns a capability off
// or on again (green: the model is used for it), among those it can do. Without, the whole list: what
// each model offers, to read.
function ModelRows({
  title,
  rows,
  onUse,
  onCaps,
}: {
  title?: string;
  rows: Row[];
  onUse: (id: string) => void;
  onCaps?: (id: string, c: Capability) => void;
}) {
  const { t } = useI18n();
  if (rows.length === 0) return null;
  return (
    <fieldset className={`model-rows${onCaps ? " chosen" : ""}`}>
      {title && <legend>{title}</legend>}
      {rows.map((r) => (
        <div key={r.id} className={`model-row${r.use ? " used" : ""}`}>
          <label className="model-use">
            <input
              type="checkbox"
              checked={r.use}
              aria-label={`${t("useModel")}: ${r.id}`}
              onChange={() => onUse(r.id)}
            />
            <span className="model-id">{r.id}</span>
            {r.title && r.title !== r.id && (
              <span className="muted model-title">{r.title}</span>
            )}
          </label>
          {onCaps ? (
            <CapIcons
              caps={r.caps}
              all={allCaps}
              can={r.can.length ? r.can : undefined}
              toggle={(c) => onCaps(r.id, c)}
            />
          ) : (
            <CapIcons caps={offers(r)} all={allCaps} />
          )}
        </div>
      ))}
    </fieldset>
  );
}

// offers is what a model offers: what the catalog knows, else at least
// text (it is a model; any other the user may still turn on).
const offers = (r: Row): Capability[] => (r.can.length ? r.can : ["text"]);

// maskKey is a key as the server hints it: its first and last four
// characters (keyHint in appproviders.go).
export const maskKey = (key: string) =>
  key.length < 20 ? "••••••••" : `${key.slice(0, 4)}••••••••${key.slice(-4)}`;

// rank is id's place in the provider's list; one not there, after.
const rank = (listed: string[], id: string) => {
  const i = listed.indexOf(id);
  return i < 0 ? listed.length : i;
};

const flip = (caps: Capability[], c: Capability) =>
  order(caps.includes(c) ? caps.filter((x) => x !== c) : [...caps, c]);

// toggled are rows with c turned on or off for id, a chosen model.
function toggled(rows: Row[], id: string, c: Capability): Row[] {
  return rows.map((x) =>
    x.id === id && x.use ? { ...x, caps: flip(x.caps, c) } : x,
  );
}

// chosen are rows with id chosen or no longer: chosen, with all it offers
// turned on, and the user turns off what they do not want it for.
function chosen(rows: Row[], id: string): Row[] {
  const r = rows.find((x) => x.id === id);
  if (!r) return rows;
  const caps = r.use ? [] : offers(r);
  return moved(rows, { ...r, use: !r.use, caps });
}

// moved are rows with r in its place: chosen, last of those chosen; not,
// first of the others.
function moved(rows: Row[], r: Row): Row[] {
  const rest = rows.filter((x) => x.id !== r.id);
  const at = rest.filter(inUse).length;
  return [...rest.slice(0, at), r, ...rest.slice(at)];
}

// merged are the rows with what the provider listed: each takes what the
// catalog knows it can do. A new provider with none in use takes the
// models proposed for its capabilities, chosen with all they offer on.
function merged(rows: Row[], v: Verified): Row[] {
  const found = new Map<string, ProviderModel>(v.models.map((m) => [m.id, m]));
  const out = rows.map((r) => {
    const can = found.get(r.id)?.caps ?? r.can;
    return { ...r, can, title: found.get(r.id)?.title ?? r.title };
  });
  const proposed = new Map<string, Capability[]>();
  if (!rows.some(inUse))
    for (const [c, id] of Object.entries(v.defaults) as [Capability, string][])
      proposed.set(id, [...(proposed.get(id) ?? []), c]);
  const used = out.filter(inUse);
  const rest = out.filter((r) => !inUse(r));
  for (const m of v.models) {
    if (out.some((r) => r.id === m.id)) continue;
    const mine = proposed.get(m.id);
    const row = {
      id: m.id,
      title: m.title,
      use: !!mine,
      caps: mine ? offers({ id: m.id, use: true, caps: [], can: m.caps }) : [],
      can: m.caps,
    };
    (inUse(row) ? used : rest).push(row);
  }
  return [...used, ...rest];
}

// Heading is a screen's own title with its back arrow: in the page's
// title when the page gives its place (slot), else where it stands.
export function Heading({
  slot,
  children,
}: {
  slot?: HTMLElement | null;
  children: ReactNode;
}) {
  const head = <div className="provider-form-head">{children}</div>;
  return slot ? createPortal(head, slot) : head;
}

// BackButton is the way back of a page inside a page: a word with its
// arrow, apart from the title, as the way forward ("Manage … ›") is a
// word with its arrow (03/12: the arrow alone read as the title's).
export function BackButton({ onClick }: { onClick: () => void }) {
  const { t } = useI18n();
  return (
    <button type="button" className="icon-text back-button" onClick={onClick}>
      <ChevronLeftIcon size={16} />
      {t("back")}
    </button>
  );
}

// paramExample shows what each part of an address looks like.
const paramExample: Record<string, string> = {
  account: "0123456789abcdef0123456789abcdef",
  resource: "my-resource",
  region: "us-east-1",
};
