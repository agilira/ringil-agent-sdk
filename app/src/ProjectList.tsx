import { useEffect, useState } from "react";
import { api, message } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { SwitchRow, AddButton } from "./ui";
// ProjectList: the projects (or the archived ones), and the form of a new
// one when the address asks it; a project made is opened.
export function ProjectList({
  creating,
  onOpen,
  onCreating,
  onRefresh,
}: {
  creating: boolean;
  onOpen: (id: string) => void;
  onCreating: (on: boolean) => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  const [items, setItems] = useState<Project[]>([]);
  const [archived, setArchived] = useState(false);
  const [name, setName] = useState("");
  const [brief, setBrief] = useState("");
  const [, setError] = useErrorNote();
  function list() {
    api<Project[]>(`/v1/projects${archived ? "?archived=true" : ""}`)
      .then((x) => setItems(x ?? []))
      .catch((e) => setError(message(e)));
  }
  useEffect(list, [archived]);
  return (
    <>
      <div className="page-header">
        <h1>{t("projects")}</h1>
        {!creating && <AddButton onClick={() => onCreating(true)} />}
      </div>
      <SwitchRow label={t("archived")} on={archived} onChange={setArchived} />
      {creating && (
        <form
          className="surface stack"
          onSubmit={(e) => {
            e.preventDefault();
            api<Project>("/v1/projects", "POST", { name, brief })
              .then((p) => {
                onOpen(p.id);
                setName("");
                setBrief("");
                list();
                onRefresh();
              })
              .catch((e) => setError(message(e)));
          }}
        >
          <label>
            {t("name")}
            <input
              required
              maxLength={120}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label>
            {t("brief")}
            <textarea
              value={brief}
              onChange={(e) => setBrief(e.target.value)}
            />
          </label>
          <div className="actions">
            <button type="button" onClick={() => onCreating(false)}>
              {t("cancel")}
            </button>
            <button className="primary">{t("create")}</button>
          </div>
        </form>
      )}
      <div className="grid">
        {items.map((p) => (
          // A heading holding the button (not a heading in a button,
          // which screen readers flatten): the button covers the tile.
          <article className="surface project-tile" key={p.id}>
            <h2>
              <button className="tile-link" onClick={() => onOpen(p.id)}>
                {p.name}
              </button>
            </h2>
            <p>{p.brief}</p>
          </article>
        ))}
      </div>
      {!items.length && <p className="muted">{t("empty")}</p>}
    </>
  );
}
