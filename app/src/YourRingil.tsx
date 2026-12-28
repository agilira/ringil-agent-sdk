import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, enc, message, response } from "./api";
import { useI18n } from "./i18n";
import { InstructionsField } from "./InstructionsField";
import { notify } from "./notify";
import { waitForServer } from "./restart";
import { PageMore, pageFrom, pageQuery, usePages, type Ask } from "./pages";
import { Scratchpads } from "./SettingsSections";
import { DownloadIcon, MemoryIcon, TrashIcon, UploadIcon } from "./icons";
import { ImportMemory } from "./ImportMemory";
import { Switch, useConfirm } from "./ui";

type Memory = {
  id: string;
  content: string;
  created: string;
  // project: it is remembered there alone
  project?: string;
  project_name?: string;
};

// YourRingil is what the agent is told and knows of the person, in one
// place (16/12, Antonio): the instructions every chat starts from, the
// memory (on or off for every chat, what it holds), and the archive of
// everything, to take away or bring back.
export function YourRingil({
  memoryOff,
  restarts,
  onChanged,
  onRestarting,
  onError,
}: {
  // memoryOff: no chat recalls or keeps (the settings' switch)
  memoryOff: boolean;
  // restarts: how many times the server started again (an archive read)
  restarts: number;
  onChanged: () => void;
  onRestarting: (on: boolean) => void;
  onError: (e: string) => void;
}) {
  return (
    <>
      <Instructions onChanged={onChanged} onError={onError} />
      <MemorySection off={memoryOff} onChanged={onChanged} onError={onError} />
      <Archive
        restarts={restarts}
        onRestarting={onRestarting}
        onError={onError}
      />
    </>
  );
}

function Instructions({
  onChanged,
  onError,
}: {
  onChanged: () => void;
  onError: (e: string) => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState("");
  useEffect(() => {
    api<{ text: string }>("/v1/settings/instructions")
      .then((x) => setText(x.text))
      .catch((e) => onError(message(e)));
  }, []);
  return (
    <form
      className="surface stack ringil-instructions"
      onSubmit={(e) => {
        e.preventDefault();
        api("/v1/settings/instructions", "PUT", { text })
          .then(onChanged)
          .catch((e) => onError(message(e)));
      }}
    >
      <InstructionsField
        id="global-instructions"
        label={t("instructions")}
        rows={12}
        value={text}
        onChange={setText}
        onError={onError}
        help={t("instructionsHelp")}
      />
      <div className="actions">
        <button className="primary">{t("save")}</button>
      </div>
    </form>
  );
}

// MemorySection: its switch turns it off for every chat, what it holds
// stays here to see and to forget; none set up here (--no-memory), it
// is not shown.
function MemorySection({
  off,
  onChanged,
  onError,
}: {
  off: boolean;
  onChanged: () => void;
  onError: (e: string) => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  // words: those searched for, once asked
  const [words, setWords] = useState("");
  // none: no memory on this server
  const [none, setNone] = useState(false);
  const find = useCallback(
    (q: string, ask: Ask) =>
      api<Memory[]>(
        `/v1/memories?${pageQuery(q, ask)}`,
        "GET",
        undefined,
        ask.signal,
      )
        .then((x) => pageFrom(x ?? [], ask, (m) => m))
        .catch((e) => {
          if (!(e instanceof ApiError && e.status === 409)) throw e;
          setNone(true);
          return { rows: [] };
        }),
    [],
  );
  const { rows: memories, end, again, change } = usePages(find, words);
  const [importing, setImporting] = useState(false);
  useEffect(() => {
    if (end.failed) onError(end.failed);
  }, [end.failed]);
  if (none) return null;
  return (
    <section className="surface stack">
      {importing && (
        <ImportMemory
          onClose={() => {
            setImporting(false);
            again();
          }}
        />
      )}
      <div className="section-head">
        <h2 className="section-title">{t("memory")}</h2>
        <span className="head-end">
          <button
            type="button"
            className="icon-text outline-button"
            onClick={() => setImporting(true)}
          >
            <MemoryIcon size={16} />
            {t("importMemory")}
          </button>
          <Switch
            label={t("memoryOn")}
            on={!off}
            onChange={(on) =>
              api("/v1/settings/memory/on", "PUT", { on })
                .then(onChanged)
                .catch((e) => onError(message(e)))
            }
          />
        </span>
      </div>
      <p className="muted">{t(off ? "memoryOffHelp" : "memoriesHelp")}</p>
      <form
        className="search-memories"
        onSubmit={(e) => {
          e.preventDefault();
          // the same words: read again (audit 26/12)
          if (query.trim() === words) again();
          else setWords(query.trim());
        }}
      >
        <input
          value={query}
          aria-label={t("search")}
          placeholder={t("search")}
          onChange={(e) => setQuery(e.target.value)}
        />
        <button>{t("search")}</button>
      </form>
      {memories?.length === 0 && end.next === undefined && (
        <p className="muted">{t("noMemories")}</p>
      )}
      {memories?.map((m) => (
        <div className="list-row" key={m.id}>
          <p>
            {m.content}
            {m.project && (
              <span className="muted">
                {" · "}
                {m.project_name ?? t("memoryOfAProject")}
              </span>
            )}
          </p>
          <button
            className="danger-button"
            type="button"
            onClick={() =>
              api(`/v1/memories/${enc(m.id)}`, "DELETE")
                .then(() => {
                  notify("success", t("removed"));
                  change((l) => l.filter((x) => x.id !== m.id));
                })
                .catch((e) => onError(message(e)))
            }
          >
            <TrashIcon size={16} />
            {t("forget")}
          </button>
        </div>
      ))}
      <PageMore {...end} />
    </section>
  );
}

// Archive: everything Ringil keeps, in one file to take away, or one
// brought back in its place (a copy of the present kept).
function Archive({
  restarts,
  onRestarting,
  onError,
}: {
  restarts: number;
  onRestarting: (on: boolean) => void;
  onError: (e: string) => void;
}) {
  const { t } = useI18n();
  const [confirmDialog, ask] = useConfirm();
  const file = useRef<HTMLInputElement>(null);
  async function exportState() {
    try {
      const r = await response("/v1/state/export");
      const url = URL.createObjectURL(await r.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = "ringil-state.tar.gz";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      onError(message(e));
    }
  }
  async function importState(file: File) {
    if (!(await ask(t("importConfirm"), t("import"), true))) return;
    onRestarting(true);
    try {
      await response("/v1/state/import", {
        method: "POST",
        headers: { "Content-Type": "application/gzip" },
        body: file,
      });
      await waitForServer(t("serverTimeout"));
      const result = await api<{ ok: boolean; error?: string }>(
        "/v1/state/import",
      );
      if (!result.ok) throw new Error(result.error || t("error"));
      notify("success", t("saved"));
    } catch (e) {
      onError(message(e));
    } finally {
      onRestarting(false);
    }
  }
  return (
    <section className="surface stack">
      {confirmDialog}
      <div className="section-head">
        <h2 className="section-title">{t("archiveSection")}</h2>
      </div>
      <p className="muted">{t("archiveHelp")}</p>
      <div className="archive-actions">
        <button
          type="button"
          className="icon-text outline-button"
          onClick={exportState}
        >
          <DownloadIcon size={16} />
          {t("export")}
        </button>
        <button
          type="button"
          className="icon-text outline-button"
          onClick={() => file.current?.click()}
        >
          <UploadIcon size={16} />
          {t("import")}
        </button>
        <input
          ref={file}
          type="file"
          hidden
          accept=".gz,.tgz"
          onChange={(e) => {
            if (e.target.files?.[0]) void importState(e.target.files[0]);
            e.target.value = "";
          }}
        />
      </div>
      <Scratchpads key={restarts} />
    </section>
  );
}
