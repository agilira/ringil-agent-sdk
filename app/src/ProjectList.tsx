import { useEffect, useState } from "react";
import { api, message } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { SwitchRow, AddButton, CardInfo, cardTip } from "./ui";
import { ProjectIcon } from "./icons";
import { Ago } from "./Turns";
// ProjectList: the projects (or the archived ones), the latest changed
// first, as the artifacts' list: the project's icon on its tile, its name,
// at the right how long ago it changed and its brief in an (i), as an
// agent's description; its + opens the new project's dialog.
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
      <div className="card-list">
        {items.map((p) => (
          // named by its name alone; when it changed and its brief read
          // as its description
          <button
            key={p.id}
            className="item-card"
            aria-label={p.name}
            aria-describedby={
              "project-ago-" + p.id + (p.brief ? " project-brief-" + p.id : "")
            }
            onClick={() => onOpen(p.id)}
            {...cardTip}
          >
            <span
              className={"kind-tile project-kind pc-" + (p.color || "default")}
              aria-hidden="true"
            >
              <ProjectIcon name={p.icon} color={p.color} size={18} />
            </span>
            <span className="item-card-text">
              <strong>{p.name}</strong>
            </span>
            <span className="item-card-end">
              <span id={"project-ago-" + p.id}>
                <Ago at={p.changed || p.created} />
              </span>
              {p.brief && (
                <CardInfo id={"project-brief-" + p.id} text={p.brief} />
              )}
            </span>
          </button>
        ))}
      </div>
      {!items.length && <p className="muted">{t("empty")}</p>}
    </>
  );
}
