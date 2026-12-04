import { useEffect, useRef, useState } from "react";
import { api, message, settingsChanged } from "./api";
import { useI18n, type Key } from "./i18n";
import { waitForServer, restarted } from "./restart";
import {
  BellIcon,
  GlobeIcon,
  MonitorIcon,
  ProviderLogo,
  MoonIcon,
  SunIcon,
  XIcon,
} from "./icons";
import { forget, useKept, useErrorNote } from "./notify";
import { modelNamed } from "./AgentPicker";
import type { Provider } from "./types";

// ThemePill is the theme at the foot of the sidebar: the system's, dark or
// light, as three icons in one grey pill (the settings no longer hold it).
export function ThemePill({
  theme,
  onTheme,
}: {
  theme: string;
  onTheme: (theme: string) => void;
}) {
  const { t } = useI18n();
  const themes = [
    { value: "system", icon: <MonitorIcon size={14} /> },
    { value: "light", icon: <SunIcon size={14} /> },
    { value: "dark", icon: <MoonIcon size={14} /> },
  ] as const;
  return (
    <div className="theme-pill" role="group" aria-label={t("theme")}>
      {themes.map((x) => (
        <button
          key={x.value}
          type="button"
          aria-pressed={theme === x.value}
          aria-label={t(x.value)}
          title={t(x.value)}
          onClick={() => onTheme(x.value)}
        >
          {x.icon}
        </button>
      ))}
    </div>
  );
}

// SearchStatus is who searches the web for a model (GET
// /v1/settings/search/status).
export type SearchStatus = {
  own: boolean;
  list: { name: string; title: string }[];
};

// Searcher is who searches the web now for the chat's model: its own
// search (the model, with its provider's logo), else the first search
// provider with a key; undefined when nothing can.
export type Searcher = { logo?: string; title: string };

export function searcher(
  status: SearchStatus,
  model: string,
  providers: Provider[],
): Searcher | undefined {
  if (status.own) {
    const { provider, model: id, title } = modelNamed(model, providers);
    const p = providers.find((x) => x.name === provider);
    return { logo: p?.native ? p.name : undefined, title: title || id };
  }
  const first = status.list[0];
  return first && { logo: first.name, title: first.title };
}

// SearchGlobe says who searches the web now for the chat's model: one
// name with its logo, as the model picker shows it; a red dot and the way
// to add a key when nothing can, so a model that does not search is not
// taken for a broken app (03/12).
export function SearchGlobe({
  model,
  onSettings,
}: {
  // model: "provider:model", the one the chat shows
  model: string;
  onSettings: () => void;
}) {
  const { t } = useI18n();
  // status: the last answer, with the model it is for
  const [status, setStatus] = useState<{ model: string; s: SearchStatus }>();
  const [providers, setProviders] = useState<Provider[]>([]);
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  // the status of this model, the last asked only (an answer that comes
  // late does not undo a newer one); while it is asked the globe stays,
  // saying nothing of another model's (audit 03/12; no flash, 04/12)
  useEffect(() => {
    let live = true;
    let asked = 0;
    const load = () => {
      const n = ++asked;
      api<SearchStatus>(
        `/v1/settings/search/status?model=${encodeURIComponent(model)}`,
      )
        .then((s) => {
          if (live && n === asked) setStatus({ model, s });
        })
        .catch(() => {}); // the last known stays; none: no globe
    };
    load();
    window.addEventListener("focus", load);
    window.addEventListener(settingsChanged, load);
    return () => {
      live = false;
      window.removeEventListener("focus", load);
      window.removeEventListener(settingsChanged, load);
    };
  }, [model]);
  // the providers, for the model's title and logo: not the model's own
  useEffect(() => {
    let live = true;
    const load = () =>
      api<{ providers: Provider[] }>("/v1/settings/providers")
        .then((p) => {
          if (live) setProviders(p.providers ?? []);
        })
        .catch(() => {}); // the name without its logo
    load();
    window.addEventListener(settingsChanged, load);
    return () => {
      live = false;
      window.removeEventListener(settingsChanged, load);
    };
  }, []);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  if (!status) return null;
  // known: the answer is this model's; else it is on its way
  const known = status.model === model;
  const by = known ? searcher(status.s, model, providers) : undefined;
  const label = !known
    ? t("searchStatus")
    : by
      ? `${t("searchStatus")}: ${by.title}`
      : `${t("searchStatus")}: ${t("searchNone")}`;
  return (
    <div
      className="bell"
      ref={box}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          setOpen(false);
          button.current?.focus();
        }
      }}
    >
      <button
        ref={button}
        type="button"
        className="bar-button"
        aria-label={label}
        title={label}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <GlobeIcon size={16} />
        {known && !by && (
          <span className="bell-dot search-dot" aria-hidden="true" />
        )}
      </button>
      {open && (
        <div
          className="bell-menu search-menu"
          role="dialog"
          aria-label={t("searchStatus")}
        >
          <p className="picker-heading">{t("searchStatus")}</p>
          {!known ? (
            <p className="muted">{t("loading")}</p>
          ) : by ? (
            <p className="search-by">
              <ProviderLogo name={by.logo} size={16} />
              {by.title}
            </p>
          ) : (
            <div className="bell-item">
              <p>{t("searchNone")}</p>
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  onSettings();
                }}
              >
                {t("searchAdd")}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// Notice is one thing the person should know, as the server tells it.
type Notice = { id: string; kind: string; detail?: string };

// Bell is what the person should know now (a folder not there, a restart
// a change needs), read again every minute and when the window comes
// back; a dot when there is something. Each says what to do about it.
export function Bell({ onFolders }: { onFolders: () => void }) {
  const { t } = useI18n();
  const [list, setList] = useState<Notice[]>([]);
  const kept = useKept();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [, setError] = useErrorNote();
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  function load() {
    api<Notice[]>("/v1/notifications")
      .then((l) => setList(l ?? []))
      .catch(() => {}); // the next look tries again
  }
  useEffect(() => {
    load();
    const every = setInterval(load, 60000);
    window.addEventListener("focus", load);
    window.addEventListener(restarted, load);
    window.addEventListener(settingsChanged, load);
    return () => {
      clearInterval(every);
      window.removeEventListener("focus", load);
      window.removeEventListener(restarted, load);
      window.removeEventListener(settingsChanged, load);
    };
  }, []);
  useEffect(() => {
    if (!open) return;
    load();
    const close = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  async function restart() {
    setBusy(true);
    setError("");
    try {
      await api("/v1/restart", "POST");
      await waitForServer(t("serverTimeout")); // the bell, the settings, the app read again
      setOpen(false);
      button.current?.focus();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const count = list.length + kept.length;
  const name = count ? `${t("notifications")}: ${count}` : t("notifications");
  return (
    <div
      className="bell"
      ref={box}
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          setOpen(false);
          button.current?.focus();
        }
      }}
    >
      <button
        ref={button}
        type="button"
        className="bar-button"
        aria-label={name}
        title={name}
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <BellIcon size={16} />
        {count > 0 && <span className="bell-dot" aria-hidden="true" />}
      </button>
      {open && (
        <div
          className="bell-menu"
          role="dialog"
          aria-label={t("notifications")}
        >
          <p className="picker-heading">{t("notifications")}</p>
          {count === 0 && <p className="bell-empty">{t("noNotifications")}</p>}
          {list.map((n) => (
            <div key={n.id} className="bell-item">
              <p>
                {t(("notice_" + n.kind) as Key)}
                {n.detail && n.kind === "workdir_missing" && (
                  <>
                    {" "}
                    <span className="folder-path">{n.detail}</span>
                  </>
                )}
              </p>
              {n.kind === "workdir_missing" && (
                <button
                  type="button"
                  onClick={() => {
                    setOpen(false);
                    onFolders();
                  }}
                >
                  {t("openFolders")}
                </button>
              )}
              {(n.kind === "restart" || n.kind === "workdir_back") && (
                <button type="button" disabled={busy} onClick={restart}>
                  {t(busy ? "restarting" : "restart")}
                </button>
              )}
            </div>
          ))}
          {kept.map((n) => (
            <div key={n.id} className="bell-item bell-error">
              <p>{n.text}</p>
              <button
                type="button"
                className="quiet"
                aria-label={t("dismiss")}
                title={t("dismiss")}
                onClick={() => forget(n.id)}
              >
                <XIcon size={14} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
