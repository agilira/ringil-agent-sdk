import { useEffect, useState } from "react";
import { api, enc, message } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import { SwitchRow, AddButton, useConfirm } from "./ui";
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  ExternalLinkIcon,
  PenLineIcon,
  ProjectIcon,
  TrashIcon,
} from "./icons";
import { Ago } from "./Turns";
import { CardMenu } from "./ConversationMenu";
import { NewProjectDialog } from "./NewProjectDialog";
// ProjectList: the projects (or the archived ones), the latest changed
// first, as the artifacts' list: the project's icon on its tile, its name,
// at the right how long ago it changed and its ⋯ menu (09/12): Open,
// Edit (the new project's dialog, filled), Archive or Restore, Delete
// (its folder to the trash, as any desktop program). Its + opens the new
// project's dialog.
export function ProjectList({
  onOpen,
  onNew,
  onRefresh,
  nativeUpload = false,
}: {
  onOpen: (id: string) => void;
  onNew: () => void;
  onRefresh: () => void;
  nativeUpload?: boolean;
}) {
  const { t } = useI18n();
  // all: the projects, the archived with them
  const [all, setAll] = useState<Project[]>([]);
  const [archived, setArchived] = useState(false);
  // the switch only with an archived project; the last one restored, the
  // list is back to the others
  const anyArchived = all.some((p) => p.archived);
  const showArchived = archived && anyArchived;
  const items = all.filter((p) => !!p.archived === showArchived);
  const [editing, setEditing] = useState<Project>();
  const [confirmDialog, deleteProject] = useDeleteProject();
  const [, setError] = useErrorNote();
  function list() {
    api<Project[]>("/v1/projects?archived=true")
      .then((x) => setAll(x ?? []))
      .catch((e) => setError(message(e)));
  }
  useEffect(list, []);
  useEffect(() => {
    if (!anyArchived) setArchived(false);
  }, [anyArchived]);
  // changed: the list and the sidebar read again
  const changed = () => {
    list();
    onRefresh();
  };
  function archive(p: Project) {
    api(`/v1/projects/${enc(p.id)}`, "PATCH", { archived: !p.archived })
      .then(changed)
      .catch((e) => setError(message(e)));
  }
  async function remove(p: Project) {
    if (!(await deleteProject(p.id))) return;
    changed();
    // the focus to the page's heading, the card gone
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(".page-header h1")?.focus(),
    );
  }
  return (
    <>
      <div className="page-header">
        <h1 tabIndex={-1}>{t("projects")}</h1>
        <AddButton onClick={onNew} />
      </div>
      {anyArchived && (
        <SwitchRow
          label={t("archived")}
          on={showArchived}
          onChange={setArchived}
        />
      )}
      {confirmDialog}
      <div className="card-list">
        {items.map((p) => (
          <div key={p.id} className="item-card-row">
            <button
              className="item-card"
              aria-describedby={"project-ago-" + p.id}
              onClick={() => onOpen(p.id)}
            >
              <span
                className={
                  "kind-tile project-kind pc-" + (p.color || "default")
                }
                aria-hidden="true"
              >
                <ProjectIcon name={p.icon} color={p.color} size={18} />
              </span>
              <span className="item-card-text">
                <strong>{p.name}</strong>
              </span>
              <span className="item-card-end">
                <span id={"project-ago-" + p.id} aria-hidden="true">
                  <Ago at={p.changed || p.created} />
                </span>
              </span>
            </button>
            <CardMenu
              label={t("projectMenu")}
              items={[
                {
                  icon: <ExternalLinkIcon size={16} />,
                  label: t("open"),
                  onClick: () => onOpen(p.id),
                },
                {
                  icon: <PenLineIcon size={16} />,
                  label: t("edit"),
                  onClick: () => setEditing(p),
                },
                p.archived
                  ? {
                      icon: <ArchiveRestoreIcon size={16} />,
                      label: t("restore"),
                      onClick: () => archive(p),
                    }
                  : {
                      icon: <ArchiveIcon size={16} />,
                      label: t("archive"),
                      onClick: () => archive(p),
                    },
                {
                  icon: <TrashIcon size={16} />,
                  label: t("delete"),
                  onClick: () => void remove(p),
                  danger: true,
                },
              ]}
            />
          </div>
        ))}
      </div>
      {!items.length && <p className="muted">{t("empty")}</p>}
      {editing && (
        <NewProjectDialog
          project={editing}
          byKey={false}
          nativeUpload={nativeUpload}
          onClose={() => setEditing(undefined)}
          onMade={() => {
            setEditing(undefined);
            changed();
          }}
        />
      )}
    </>
  );
}

// useDeleteProject deletes a project, asked first, with its folder: on
// one's own computer to the trash (09/12: Delete deletes, as in any
// desktop program), in a container for good. Its dialog, and the delete:
// true once done, an error said.
export function useDeleteProject() {
  const { t } = useI18n();
  const [confirmDialog, ask, , erase] = useConfirm();
  const [, setError] = useErrorNote();
  // local: the folder is on this computer; until known, the delete is
  // said as for good
  const [local, setLocal] = useState(false);
  useEffect(() => {
    api<{ open?: boolean }>("/v1/settings/workdir")
      .then((w) => setLocal(!!w.open))
      .catch(() => {});
  }, []);
  async function remove(id: string) {
    const asked = local
      ? ask(t("trashProjectConfirm"), t("moveToTrash"))
      : ask(t("deleteProjectConfirm"));
    if (!(await asked)) return false;
    try {
      return await erase(`/v1/projects/${enc(id)}`);
    } catch (e) {
      setError(message(e));
      return false;
    }
  }
  return [confirmDialog, remove] as const;
}
