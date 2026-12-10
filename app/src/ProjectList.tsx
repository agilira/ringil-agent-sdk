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
  UnlinkIcon,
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
  const [confirmDialog, deleteProject, takeOffProject] = useDeleteProject();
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
  async function remove(p: Project, keep = false) {
    if (!(await (keep ? takeOffProject(p.id) : deleteProject(p.id)))) return;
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
                  icon: <UnlinkIcon size={16} />,
                  label: t("removeProject"),
                  onClick: () => void remove(p, true),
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
  // remove deletes the project, and its folder when the server will: the
  // question says what happens to it, and names it, as the server answers
  // (10/12: a folder another project uses stays, and is said to). A folder
  // said to stay is kept by the delete too, whatever changed meanwhile.
  async function remove(id: string) {
    let fate = "",
      name = "";
    try {
      ({ folder: fate, name = "" } = await api<{
        folder: string;
        name?: string;
      }>(`/v1/projects/${enc(id)}/removal`));
    } catch (e) {
      setError(message(e));
      return false;
    }
    const goes = fate === "goes";
    const said = goes
      ? t(local ? "trashProjectConfirm" : "deleteProjectConfirm").replace(
          "{folder}",
          name,
        )
      : // nothing to the trash: the project's own data go for good
        t("deleteProjectOnlyConfirm") +
        (fate === "shared"
          ? " " + t("projectFolderShared").replace("{folder}", name)
          : fate === "kept"
            ? " " + t("projectFolderStays").replace("{folder}", name)
            : "");
    const asked = local && goes ? ask(said, t("moveToTrash")) : ask(said);
    if (!(await asked)) return false;
    try {
      return await erase(`/v1/projects/${enc(id)}${goes ? "" : "?keep=true"}`);
    } catch (e) {
      setError(message(e));
      return false;
    }
  }
  // takeOff removes the project only: its files stay where they are, its
  // board, timeline and notes go (asked, not as a danger: audit 10/12)
  async function takeOff(id: string) {
    if (!(await ask(t("removeProjectConfirm"), t("removeProject"), true)))
      return false;
    try {
      await api(`/v1/projects/${enc(id)}?keep=true`, "DELETE");
      return true;
    } catch (e) {
      setError(message(e));
      return false;
    }
  }
  return [confirmDialog, remove, takeOff] as const;
}
