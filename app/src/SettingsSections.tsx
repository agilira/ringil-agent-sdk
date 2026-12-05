import { useEffect, useState, type ReactNode } from "react";
import { api, ApiError, message } from "./api";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { Notice, DeleteButton, InfoTip, SwitchRow } from "./ui";
import {
  ChevronRightIcon,
  FolderOpenIcon,
  LayersIcon,
  MemoryIcon,
  PenLineIcon,
  RefreshIcon,
} from "./icons";
import { waitForServer } from "./restart";
import { SelectField } from "./AgentPicker";
// The settings sections with state of their own.
export function Composio() {
  const { t } = useI18n();
  const [key, setKey] = useState("");
  const [set, setSet] = useState(false);
  const [, setError] = useErrorNote();
  useEffect(() => {
    api<{ key_set: boolean }>("/v1/settings/composio")
      .then((x) => setSet(x.key_set))
      .catch((e) => setError(message(e)));
  }, []);
  return (
    <form
      className="surface stack"
      onSubmit={(e) => {
        e.preventDefault();
        api("/v1/settings/composio", "PUT", { key })
          .then(() => {
            setKey("");
            setSet(true);
          })
          .catch((e) => setError(message(e)));
      }}
    >
      <p>{t(set ? "keySet" : "keyMissing")}</p>
      <label>
        {t("key")}
        <input
          type="password"
          autoComplete="off"
          required
          value={key}
          onChange={(e) => setKey(e.target.value)}
        />
      </label>
      <div className="actions">
        <DeleteButton
          onClick={() =>
            api("/v1/settings/composio", "DELETE")
              .then(() => setSet(false))
              .catch((e) => setError(message(e)))
          }
        />
        <button className="primary">{t("save")}</button>
      </div>
    </form>
  );
}

// workdir is the folder the chats work in, as the server tells it.
type Workdir = {
  dir: string;
  default?: string;
  set?: string;
  pick?: boolean;
  missing?: string;
  fixed?: "container" | "flag";
};

// MemoryDir is the memory's folder: where it is, where it moves at the
// next start, why the last move failed.
type MemoryDir = {
  dir: string;
  default: string;
  next?: string;
  failed?: string;
  remote?: string;
  pick?: boolean;
  fixed?: "container";
};

// Scratchpads are the runs' scratchpads kept for an audit.
type Scratchpads = {
  keep: boolean;
  dir: string;
  default: string;
  days?: number;
  pick?: boolean;
};

type FolderId = "artifacts" | "memory" | "scratchpads";

const icons: Record<FolderId, ReactNode> = {
  artifacts: <LayersIcon size={16} />,
  memory: <MemoryIcon size={16} />,
  scratchpads: <PenLineIcon size={16} />,
};

// Folders are Ringil's folders, one row each, opened one at a time (an
// accordion, as the providers' rows): where the agents leave their
// files, the memory, the scratchpads kept (05/12).
export function Folders() {
  const [open, setOpen] = useState<FolderId | null>(null);
  const toggle = (id: FolderId) => setOpen((o) => (o === id ? null : id));
  return (
    <ol className="folder-list">
      <ArtifactsFolder
        open={open === "artifacts"}
        onToggle={() => toggle("artifacts")}
      />
      <MemoryFolder
        open={open === "memory"}
        onToggle={() => toggle("memory")}
      />
      <ScratchFolder
        open={open === "scratchpads"}
        onToggle={() => toggle("scratchpads")}
      />
    </ol>
  );
}

// FolderRow is a folder's row: its name and the folder in use; open, what
// it holds and how to change it.
function FolderRow({
  id,
  title,
  path,
  note,
  open,
  onToggle,
  children,
}: {
  id: FolderId;
  title: string;
  // path: the folder in use; note: words in its place (not kept)
  path?: string;
  note?: string;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  return (
    <li className={"folder-row" + (open ? " open" : "")}>
      <button
        type="button"
        className="folder-open"
        aria-expanded={open}
        aria-controls={`folder-${id}`}
        onClick={onToggle}
      >
        <span className="folder-name">
          {icons[id]}
          {title}
        </span>
        {note ? (
          <span className="folder-note muted">{note}</span>
        ) : (
          <span className="folder-path muted" title={path}>
            {path}
          </span>
        )}
        <ChevronRightIcon size={14} />
      </button>
      {open && (
        <div className="folder-body stack" id={`folder-${id}`}>
          {children}
        </div>
      )}
    </li>
  );
}

// FolderChooser chooses a folder: the system's dialog, the path written
// where it has none, or back to the default; the choice waits for Save.
// restart: the folder is taken at the server's start, and Save restarts
// it (05/12: Save with the reload icon, at the row's foot).
function FolderChooser({
  pick,
  pickFor,
  isDefault,
  def,
  restart = false,
  onSave,
}: {
  pick?: boolean;
  pickFor?: "memory" | "scratchpads";
  // isDefault: the default folder is the one set
  isDefault: boolean;
  def?: string;
  restart?: boolean;
  onSave: (dir: string) => Promise<void>;
}) {
  const { t } = useI18n();
  // chosen: the folder chosen and not saved yet ("" the default)
  const [chosen, setChosen] = useState<string | null>(null);
  const [typing, setTyping] = useState(!pick);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState<"" | "pick" | "save">("");
  const [, setError] = useErrorNote();
  async function choose() {
    setBusy("pick");
    setError("");
    try {
      const { dir } = await api<{ dir: string }>(
        "/v1/settings/workdir/pick",
        "POST",
        pickFor ? { for: pickFor } : undefined,
      );
      if (dir) {
        setChosen(dir);
        setTyping(false);
      }
    } catch (e) {
      if (e instanceof ApiError && e.code === "SETTINGS_NO_DIALOG")
        setTyping(true);
      setError(message(e));
    } finally {
      setBusy("");
    }
  }
  async function save() {
    if (chosen === null) return;
    setBusy("save");
    setError("");
    try {
      await onSave(chosen);
      if (restart) {
        await api("/v1/restart", "POST");
        await waitForServer(t("serverTimeout")); // the page reads it again
      }
      setChosen(null);
      setTyped("");
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy("");
    }
  }
  return (
    <>
      {/* the path written: where the system has no dialog, or when its
          dialog cannot open here */}
      {typing && (
        <label>
          {t("workdirPath")}
          <input
            value={typed}
            placeholder={def}
            onChange={(e) => {
              setTyped(e.target.value);
              setChosen(e.target.value.trim() || null);
            }}
          />
        </label>
      )}
      {chosen !== null && !typing && (
        <p>
          {t("folderChosen")}{" "}
          <span className="folder-path">{chosen || def}</span>
        </p>
      )}
      <div className="actions">
        {pick && !typing && (
          <button className="quiet" onClick={() => setTyping(true)}>
            {t("workdirType")}
          </button>
        )}
        <button
          disabled={!!busy || chosen === "" || (isDefault && chosen === null)}
          onClick={() => {
            setChosen("");
            setTyping(false);
            setTyped("");
          }}
        >
          {t("workdirDefault")}
        </button>
        {pick && (
          <button disabled={!!busy} onClick={choose}>
            <FolderOpenIcon size={16} />
            {t(busy === "pick" ? "workdirChoosing" : "workdirChoose")}
          </button>
        )}
        <InfoTip
          text={t(restart ? "folderSaveRestart" : "folderSaveNextRun")}
        />
        <button
          className="primary"
          disabled={!!busy || chosen === null}
          onClick={() => void save()}
        >
          {restart && <RefreshIcon size={16} />}
          {t(busy === "save" && restart ? "restarting" : "save")}
        </button>
      </div>
    </>
  );
}

type RowProps = {
  open: boolean;
  onToggle: () => void;
};

// ArtifactsFolder is where the agents work and leave the chats' files. A
// change is taken at Ringil's next start; the files made stay where they
// are.
function ArtifactsFolder({ open, onToggle }: RowProps) {
  const { t } = useI18n();
  const [w, setW] = useState<Workdir>();
  const [, setError] = useErrorNote();
  function load() {
    api<Workdir>("/v1/settings/workdir")
      .then(setW)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  // what the next start takes: the folder set, else the default
  const next = w ? w.set || w.default || w.dir : "";
  return (
    <FolderRow
      id="artifacts"
      title={t("folderArtifacts")}
      path={w?.dir}
      open={open}
      onToggle={onToggle}
    >
      <p className="muted">{t("workdirHelp")}</p>
      {w && (
        <>
          {w.missing && (
            <Notice kind="warn">
              {t("workdirMissing")}{" "}
              <span className="folder-path">{w.missing}</span>
              {". "}
              {t("workdirMissingHelp")}
            </Notice>
          )}
          {!w.fixed && !w.missing && next !== w.dir && (
            <p className="muted">
              {t("workdirNext")} <span className="folder-path">{next}</span>
            </p>
          )}
          {w.fixed ? (
            <p className="muted">
              {t(
                w.fixed === "container"
                  ? "workdirFixedContainer"
                  : "workdirFixedFlag",
              )}
            </p>
          ) : (
            <FolderChooser
              pick={w.pick}
              isDefault={!w.set}
              def={w.default}
              restart
              onSave={(dir) => api("/v1/settings/workdir", "PUT", { dir })}
            />
          )}
        </>
      )}
    </FolderRow>
  );
}

// MemoryFolder is the memory's folder: moved, copied and checked, at the
// next start.
function MemoryFolder({ open, onToggle }: RowProps) {
  const { t } = useI18n();
  const [m, setM] = useState<MemoryDir>();
  const [, setError] = useErrorNote();
  function load() {
    api<MemoryDir>("/v1/settings/memory-dir")
      .then(setM)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  return (
    <FolderRow
      id="memory"
      title={t("folderMemory")}
      path={m?.dir}
      open={open}
      onToggle={onToggle}
    >
      <p className="muted">{t("folderMemoryHelp")}</p>
      {m && (
        <>
          {m.remote && (
            <p className="muted">
              {t("folderMemoryRemote").replace("{k}", m.remote)}
            </p>
          )}
          {m.failed && (
            <Notice kind="warn">
              {t("folderMemoryFailed")} {m.failed}
            </Notice>
          )}
          {m.next && !m.failed && (
            <p className="muted">
              {t("workdirNext")} <span className="folder-path">{m.next}</span>
            </p>
          )}
          {m.fixed ? (
            <p className="muted">{t("folderMemoryFixed")}</p>
          ) : (
            <FolderChooser
              pick={m.pick}
              pickFor="memory"
              isDefault={(m.next ?? m.dir) === m.default}
              def={m.default}
              restart
              onSave={(dir) => api("/v1/settings/memory-dir", "PUT", { dir })}
            />
          )}
        </>
      )}
    </FolderRow>
  );
}

// ScratchFolder keeps the runs' scratchpads for an audit: off by default;
// on, its folder and for how many days. In force from the next run.
function ScratchFolder({ open, onToggle }: RowProps) {
  const { t } = useI18n();
  const [s, setS] = useState<Scratchpads>();
  const [, setError] = useErrorNote();
  function load() {
    api<Scratchpads>("/v1/settings/scratchpads")
      .then(setS)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  async function keep(next: Partial<Scratchpads>) {
    if (!s) return;
    const merged = { ...s, ...next };
    await api("/v1/settings/scratchpads", "PUT", {
      keep: merged.keep,
      // the default is no folder of its own in the file
      dir: merged.dir === s.default ? "" : merged.dir,
      days: merged.days ?? 0,
    });
    load();
  }
  const save = (next: Partial<Scratchpads>) =>
    keep(next).catch((e) => setError(message(e)));
  return (
    <FolderRow
      id="scratchpads"
      title={t("folderScratch")}
      path={s?.keep ? s.dir : undefined}
      note={s && !s.keep ? t("folderScratchOff") : undefined}
      open={open}
      onToggle={onToggle}
    >
      <p className="muted">{t("folderScratchHelp")}</p>
      {s && (
        <>
          <SwitchRow
            label={t("folderScratchKeep")}
            on={s.keep}
            onChange={(on) => void save({ keep: on })}
          />
          {s.keep && (
            <>
              <FolderChooser
                pick={s.pick}
                pickFor="scratchpads"
                isDefault={s.dir === s.default}
                def={s.default}
                onSave={(dir) => keep({ dir: dir || s.default })}
              />
              <Retention
                days={s.days ?? 0}
                onChange={(d) => void save({ days: d })}
              />
            </>
          )}
        </>
      )}
    </FolderRow>
  );
}

// Retention is how long the scratchpads are kept: for ever, or a number
// of days, its field shown only then and kept when it is left.
function Retention({
  days,
  onChange,
}: {
  days: number;
  onChange: (days: number) => void;
}) {
  const { t } = useI18n();
  const [limited, setLimited] = useState(days > 0);
  const [typed, setTyped] = useState(days > 0 ? String(days) : "30");
  useEffect(() => {
    setLimited(days > 0);
    if (days > 0) setTyped(String(days));
  }, [days]);
  const whole = (v: string) => Math.max(0, Math.floor(Number(v))) || 0;
  return (
    <div className="switch-row">
      <span>{t("folderScratchKeepFor")}</span>
      <span className="retention">
        {limited && (
          <input
            type="number"
            min={1}
            step={1}
            inputMode="numeric"
            aria-label={t("folderScratchDays")}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            onBlur={() => {
              // a field emptied or 0 is not "for ever": that is the menu's
              const n = whole(typed);
              if (n < 1) setTyped(String(days || 30));
              else if (n !== days) onChange(n);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") e.currentTarget.blur();
            }}
          />
        )}
        <SelectField
          name={t("folderScratchKeepFor")}
          value={limited ? "days" : "ever"}
          options={[
            { value: "ever", title: t("folderScratchForever") },
            { value: "days", title: t("folderScratchDaysOption") },
          ]}
          onChange={(v) => {
            setLimited(v === "days");
            onChange(v === "days" ? whole(typed) || 30 : 0);
          }}
        />
      </span>
    </div>
  );
}
