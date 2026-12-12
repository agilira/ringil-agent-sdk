// MediaEdit.tsx: a media's words, written in a window of their own
//
// From a media's ⋯, Edit (12/12, Antonio): renaming is what is done most
// with a media. Its name first, with the focus; a gallery's item has its
// tags and its description too (the gallery's search reads them). A
// media made in a chat has its name alone.

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { message } from "./api";
import { useI18n } from "./i18n";
import { XIcon } from "./icons";
import { projectColors } from "./projectIcons";
import type { Key } from "./i18n";
import { lastInputPointer } from "./ui";

// Words are what is written of a media: tags and description only where
// it has them (a gallery's item).
// color only where it can have one (a gallery's video or sound, 12/12).
export type Words = {
  title: string;
  tags?: string[];
  description?: string;
  color?: string;
};

// tagsOf is a field's text as tags: split at commas, trimmed, none empty,
// none twice.
export function tagsOf(text: string): string[] {
  const out: string[] = [];
  for (const t of text.split(",").map((s) => s.trim()))
    if (t && !out.some((x) => x.toLowerCase() === t.toLowerCase())) out.push(t);
  return out;
}

export function MediaEdit({
  words,
  label,
  onSave,
  onClose,
}: {
  words: Words;
  // label: the window's, for a reader (Edit)
  label: string;
  // onSave: what is written, saved; its failure said in the window
  onSave: (w: Words) => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const name = useRef<HTMLInputElement>(null);
  const [title, setTitle] = useState(words.title);
  const [tags, setTags] = useState((words.tags ?? []).join(", "));
  const [description, setDescription] = useState(words.description ?? "");
  const [color, setColor] = useState(words.color || "default");
  const colored = words.color !== undefined;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const details = words.tags !== undefined;
  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    // opened by a pointer or a key: how it closes (Esc) is not the
    // question (12/12: an Esc after a click gave the ring back)
    const byPointer = lastInputPointer();
    d?.showModal();
    name.current?.select();
    return () => {
      d?.close();
      // back to the ⋯ for the keyboard; for a pointer the focus goes,
      // never a ring left on the ⋯ (12/12: it stayed shown and ringed)
      if (byPointer) {
        back?.blur();
        (document.activeElement as HTMLElement | null)?.blur();
      } else back?.focus();
    };
  }, []);
  async function save() {
    const named = title.trim();
    if (!named || busy) return;
    setBusy(true);
    setError("");
    try {
      await onSave(
        details
          ? {
              title: named,
              tags: tagsOf(tags),
              description: description.trim(),
              ...(colored ? { color: color === "default" ? "" : color } : {}),
            }
          : { title: named },
      );
      onClose();
    } catch (e) {
      setError(message(e));
      setBusy(false);
    }
  }
  // in the page's body: a ⋯ sits in a place that fades (a tile's tools)
  return createPortal(
    <dialog
      ref={dialog}
      className="search-dialog new-project media-edit"
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(e) => {
        if (e.target === dialog.current && !busy) onClose();
      }}
    >
      <form
        className="search-box"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <div className="search-field project-head">
          <div className="project-name-field">
            <input
              ref={name}
              required
              maxLength={200}
              value={title}
              aria-label={t("name")}
              placeholder={t("name")}
              disabled={busy}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <button
            type="button"
            className="quiet search-close"
            aria-label={t("close")}
            title={t("close")}
            disabled={busy}
            onClick={onClose}
          >
            <XIcon size={18} />
          </button>
        </div>
        {details && (
          <>
            <label className="project-brief">
              {t("tags")}
              <input
                className="filled-input"
                value={tags}
                placeholder={t("tagsHint")}
                disabled={busy}
                onChange={(e) => setTags(e.target.value)}
              />
            </label>
            <label className="project-brief">
              {t("description")}
              <textarea
                className="filled-input"
                maxLength={2000}
                value={description}
                disabled={busy}
                onChange={(e) => setDescription(e.target.value)}
              />
            </label>
          </>
        )}
        {colored && (
          <div className="project-brief">
            {t("projectColor")}
            <div
              className="project-colors media-colors"
              role="radiogroup"
              aria-label={t("projectColor")}
            >
              {projectColors.map((c) => (
                <button
                  type="button"
                  key={c}
                  role="radio"
                  aria-checked={color === c}
                  aria-label={t(("color_" + c) as Key)}
                  title={t(("color_" + c) as Key)}
                  className="project-swatch"
                  disabled={busy}
                  onClick={() => setColor(c)}
                >
                  <span className={"swatch-dot pc-" + c} />
                </button>
              ))}
            </div>
          </div>
        )}
        {error && (
          <p className="danger" role="alert">
            {error}
          </p>
        )}
        <div className="actions dialog-actions">
          <button type="button" disabled={busy} onClick={onClose}>
            {t("cancel")}
          </button>
          <button
            type="submit"
            className="primary"
            disabled={busy || !title.trim()}
          >
            {t("save")}
          </button>
        </div>
      </form>
    </dialog>,
    document.body,
  );
}
