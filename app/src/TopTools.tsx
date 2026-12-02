import { useEffect, useRef, useState } from "react";
import { api, message, settingsChanged } from "./api";
import { useI18n, type Key } from "./i18n";
import { waitForServer, restarted } from "./restart";
import { BellIcon, MonitorIcon, MoonIcon, SunIcon, XIcon } from "./icons";
import { forget, useKept } from "./notify";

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
  const [error, setError] = useState("");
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
          {error && <p className="error">{error}</p>}
        </div>
      )}
    </div>
  );
}
