import { useEffect, useState, type ReactNode } from "react";
import { api, ApiError, message } from "./api";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { DeleteButton, InfoTip, SwitchRow } from "./ui";
import { ChevronRightIcon, FolderOpenIcon, PenLineIcon } from "./icons";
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

// Scratchpads are the runs' scratchpads kept for an audit.
type ScratchpadsIO = {
  keep: boolean;
  dir: string;
  default: string;
  days?: number;
  pick?: boolean;
};

type FolderId = "scratchpads";

const icons: Record<FolderId, ReactNode> = {
  scratchpads: <PenLineIcon size={16} />,
};

// Scratchpads is the row of the scratchpads kept for an audit, in Export
// and import: what a company shows of how a work was done (09/12, the
// Folders section gone with the cloud: the working folder is fixed, the
// memory is the server's).
export function Scratchpads() {
  const [open, setOpen] = useState(false);
  return (
    <ol className="folder-list">
      <ScratchFolder open={open} onToggle={() => setOpen((o) => !o)} />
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

// FolderChooser chooses the scratchpads' folder: the system's dialog,
// the path written where it has none, or back to the default; the choice
// waits for Save and is taken from the next run.
function FolderChooser({
  pick,
  isDefault,
  def,
  onSave,
}: {
  pick?: boolean;
  // isDefault: the default folder is the one set
  isDefault: boolean;
  def?: string;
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
        { for: "scratchpads" },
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
        <InfoTip text={t("folderSaveNextRun")} />
        <button
          className="primary"
          disabled={!!busy || chosen === null}
          onClick={() => void save()}
        >
          {t("save")}
        </button>
      </div>
    </>
  );
}

type RowProps = {
  open: boolean;
  onToggle: () => void;
};

// ScratchFolder keeps the runs' scratchpads for an audit: off by default;
// on, its folder and for how many days. In force from the next run.
function ScratchFolder({ open, onToggle }: RowProps) {
  const { t } = useI18n();
  const [s, setS] = useState<ScratchpadsIO>();
  const [, setError] = useErrorNote();
  function load() {
    api<ScratchpadsIO>("/v1/settings/scratchpads")
      .then(setS)
      .catch((e) => setError(message(e)));
  }
  useEffect(load, []);
  async function keep(next: Partial<ScratchpadsIO>) {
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
  const save = (next: Partial<ScratchpadsIO>) =>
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
