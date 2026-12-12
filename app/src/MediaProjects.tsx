// MediaProjects.tsx: the projects a media of the gallery is linked to
//
// From its ⋯, Add to project (12/12, Antonio): a media is one, in as many
// projects as wanted (a logo, a music for several campaigns); each
// project's gallery shows it. A box for each project, searched; saved at
// once. Unlinked, it stays in the gallery and in the other projects.

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { message } from "./api";
import { useI18n } from "./i18n";
import { ProjectIcon, XIcon } from "./icons";
import { lastInputPointer } from "./ui";
import type { Project } from "./types";

// linkable are the projects the window offers: those not archived, and
// an archived one the media is in already (its box to take it out); a
// project deleted is no more.
export function linkable(projects: Project[], linked: string[]) {
  return projects.filter((p) => !p.archived || linked.includes(p.id));
}

// kept are the links to save: those ticked, and those to projects the
// window does not know (archived, not in the app's list: audit 12/12,
// they were lost), as they are.
export function kept(
  projects: Project[],
  ticked: Set<string>,
  linked: string[],
) {
  const known = new Set(projects.map((p) => p.id));
  return [
    ...projects.filter((p) => ticked.has(p.id)).map((p) => p.id),
    ...linked.filter((id) => !known.has(id)),
  ];
}

export function MediaProjects({
  title,
  linked,
  projects,
  onSave,
  onClose,
}: {
  // title: the media's, in the window's heading
  title: string;
  linked: string[];
  projects: Project[];
  onSave: (projects: string[]) => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const [query, setQuery] = useState("");
  const [ticked, setTicked] = useState(() => new Set(linked));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const shown = linkable(projects, linked);
  const q = query.trim().toLowerCase();
  const found = shown.filter((p) => p.name.toLowerCase().includes(q));
  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    const byPointer = lastInputPointer();
    d?.showModal();
    return () => {
      d?.close();
      // as MediaEdit: no ring left on the ⋯ after a click
      if (byPointer) {
        back?.blur();
        (document.activeElement as HTMLElement | null)?.blur();
      } else back?.focus();
    };
  }, []);
  function tick(id: string) {
    setTicked((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }
  async function save() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await onSave(kept(projects, ticked, linked));
      onClose();
    } catch (e) {
      setError(message(e));
      setBusy(false);
    }
  }
  return createPortal(
    <dialog
      ref={dialog}
      className="search-dialog new-project media-projects"
      aria-label={`${t("addToProject")}: ${title}`}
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
              autoFocus
              type="search"
              value={query}
              aria-label={t("searchProjects")}
              placeholder={t("searchProjects")}
              disabled={busy}
              onChange={(e) => setQuery(e.target.value)}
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
        {shown.length === 0 ? (
          <p className="muted media-projects-note">{t("noProjectsYet")}</p>
        ) : found.length === 0 ? (
          <p className="muted media-projects-note">{t("noProjectFound")}</p>
        ) : (
          <ul className="media-projects-list">
            {found.map((p) => (
              <li key={p.id}>
                <label>
                  <input
                    type="checkbox"
                    checked={ticked.has(p.id)}
                    disabled={busy}
                    onChange={() => tick(p.id)}
                  />
                  <ProjectIcon name={p.icon} color={p.color} size={16} />
                  <span className="media-projects-name">{p.name}</span>
                </label>
              </li>
            ))}
          </ul>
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
          <button type="submit" className="primary" disabled={busy}>
            {t("save")}
          </button>
        </div>
      </form>
    </dialog>,
    document.body,
  );
}
