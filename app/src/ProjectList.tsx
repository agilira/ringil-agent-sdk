import { useEffect, useState } from "react";
import { api, message } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { SwitchRow, AddButton } from "./ui";
import { ProjectIcon } from "./icons";
// ProjectList: the projects (or the archived ones); its + opens the new
// project's dialog.
export function ProjectList({
  onOpen,
  onNew,
}: {
  onOpen: (id: string) => void;
  onNew: () => void;
}) {
  const { t } = useI18n();
  const [items, setItems] = useState<Project[]>([]);
  const [archived, setArchived] = useState(false);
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
        <AddButton onClick={onNew} />
      </div>
      <SwitchRow label={t("archived")} on={archived} onChange={setArchived} />
      <div className="grid">
        {items.map((p) => (
          // A heading holding the button (not a heading in a button,
          // which screen readers flatten): the button covers the tile.
          <article className="surface project-tile" key={p.id}>
            <h2>
              <button className="tile-link" onClick={() => onOpen(p.id)}>
                <ProjectIcon name={p.icon} color={p.color} size={18} />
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
