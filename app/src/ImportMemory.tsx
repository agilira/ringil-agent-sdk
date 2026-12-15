import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api, ApiError, message } from "./api";
import { useI18n, type Key } from "./i18n";
import { CheckIcon, CopyIcon } from "./icons";

// ImportMemory brings over what another assistant (ChatGPT, Claude,
// Gemini) remembers of the person (16/12, Antonio): the prompt to ask it
// with, copied; its answer pasted; the facts the memory does not hold
// kept, no list to tick (the person saw what it wrote). From Your
// Ringil's memory and from /import-memory in a chat.
export function ImportMemory({ onClose }: { onClose: () => void }) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const pasted = useRef<HTMLTextAreaElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<{ saved: string[]; known: number }>();
  const prompt = t("importMemoryPrompt");
  useEffect(() => {
    const d = dialog.current;
    // the focus goes back where it was (the chat's box) at the close:
    // not left on the page (audit 16/12)
    const opener = document.activeElement as HTMLElement | null;
    d?.showModal();
    d?.focus(); // no button lit at the opening: the window has the keys
    return () => {
      d?.close();
      opener?.focus();
    };
  }, []);
  // done: Enter closes (the Import button had the focus, then went)
  useEffect(() => {
    if (done) closeButton.current?.focus();
  }, [done]);
  function close() {
    if (!busy) onClose();
  }
  function copy() {
    navigator.clipboard
      .writeText(prompt)
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1800);
        pasted.current?.focus(); // next: its answer, here
      })
      .catch((e) => setError(message(e)));
  }
  async function bring() {
    setBusy(true);
    setError("");
    try {
      setDone(
        await api<{ saved: string[]; known: number }>(
          "/v1/memories/import",
          "POST",
          { text },
        ),
      );
    } catch (e) {
      const said = e instanceof ApiError ? refusals[e.code] : undefined;
      setError(said ? t(said) : message(e));
    } finally {
      setBusy(false);
    }
  }
  // on the page's body: opened from the chat, inside its box's form, a
  // form of its own would not submit (16/12)
  return createPortal(
    <dialog
      ref={dialog}
      className="search-dialog import-memory"
      tabIndex={-1}
      aria-label={t("importMemory")}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === dialog.current) close();
      }}
    >
      <form
        className="search-box"
        onSubmit={(e) => {
          e.preventDefault();
          if (done) onClose();
          else if (text.trim() && !busy) void bring();
        }}
      >
        <h2 className="import-memory-title">{t("importMemory")}</h2>
        {done ? (
          <p className="import-memory-done" role="status">
            {doneText(t, done.saved.length, done.known)}
          </p>
        ) : (
          <>
            <div className="project-brief">
              <span className="import-memory-step">
                {t("importMemoryCopy")}
                <button
                  type="button"
                  className="quiet icon-text"
                  onClick={copy}
                >
                  {copied ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
                  {t(copied ? "copied" : "copy")}
                </button>
              </span>
              <textarea
                className="filled-input import-memory-prompt"
                aria-label={t("importMemoryCopy")}
                readOnly
                value={prompt}
              />
            </div>
            <label className="project-brief">
              {t("importMemoryPaste")}
              <textarea
                ref={pasted}
                className="filled-input import-memory-pasted"
                value={text}
                disabled={busy}
                placeholder={t("importMemoryPastePlaceholder")}
                onChange={(e) => setText(e.target.value)}
              />
            </label>
          </>
        )}
        {error && (
          <p className="danger" role="alert">
            {error}
          </p>
        )}
        <div className="actions">
          {!done && (
            <button type="button" disabled={busy} onClick={close}>
              {t("cancel")}
            </button>
          )}
          <button
            ref={closeButton}
            className="primary"
            disabled={!done && (busy || !text.trim())}
          >
            {done ? t("close") : busy ? t("importing") : t("importAction")}
          </button>
        </div>
      </form>
    </dialog>,
    document.body,
  );
}

// doneText is what an import kept, said in words: one or many, none.
export function doneText(
  t: (k: Key) => string,
  saved: number,
  known: number,
): string {
  const n = (k: Key, x: number) => t(k).replace("{n}", String(x));
  const kept =
    saved === 0
      ? t("importSavedNone")
      : saved === 1
        ? t("importSavedOne")
        : n("importSavedMany", saved);
  if (known === 0) return t("importDone").replace("{what}", kept);
  const had = known === 1 ? t("importKnownOne") : n("importKnownMany", known);
  return t("importDone").replace("{what}", kept + ", " + had);
}

// refusals are the server's codes for a text it keeps nothing of, in the
// person's words
const refusals: Record<string, Key> = {
  MEMORY_IMPORT_EMPTY: "importEmpty",
  MEMORY_IMPORT_TOO_LONG: "importTooLong",
  MEMORY_IMPORT_NOTHING: "importNothing",
};
