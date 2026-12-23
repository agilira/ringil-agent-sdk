import { useEffect, useRef, useState } from "react";
import { ApiError, api, enc, goneIsDone, message, response } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { useErrorNote } from "./notify";
import {
  SwitchRow,
  AddButton,
  useConfirm,
  Pages,
  pageCount,
  perPage,
} from "./ui";
import { ListTools, orders, useKept, type Order } from "./ListTools";
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  ExternalLinkIcon,
  PenLineIcon,
  PinIcon,
  ProjectIcon,
  TrashIcon,
  UnlinkIcon,
} from "./icons";
import { Ago } from "./Turns";
import { CardMenu } from "./ConversationMenu";
import { NewProjectDialog } from "./NewProjectDialog";
// ProjectList: the projects (or the archived ones), in the order chosen
// (the latest changed first, else made, else by name), as the artifacts'
// list: the project's icon on its tile, its name,
// at the right how long ago it changed and its ⋯ menu (09/12): Open,
// Edit (the new project's dialog, filled), Archive or Restore, Delete
// (its folder to the trash, as any desktop program). Its + opens the new
// project's dialog; left of it the lens (the app's search, on the
// projects' tag) and the order's menu.
export function ProjectList({
  onOpen,
  onNew,
  onSearch,
  onRefresh,
}: {
  onOpen: (id: string) => void;
  onNew: () => void;
  onSearch: () => void;
  onRefresh: () => void;
}) {
  const { t } = useI18n();
  // items: the page shown, of the projects or of the archived ones (the
  // server's pages, sorted there: 11/12); total: how many there are
  const [items, setItems] = useState<Project[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [archived, setArchived] = useState(false);
  const [order, setOrder] = useKept(
    "ringil.projectsSort",
    orders.map((o) => o.value),
    "changed",
  );
  // the switch only with an archived project; the last one restored, the
  // list is back to the others
  const [archivedCount, setArchivedCount] = useState(0);
  const anyArchived = archivedCount > 0;
  const showArchived = archived && anyArchived;
  const [editing, setEditing] = useState<Project>();
  const [confirmDialog, deleteProject, takeOffProject] = useDeleteProject();
  const [, setError] = useErrorNote();
  // asked: the last list asked; an older answer (another order, page or
  // list, or the same one asked again since) never overwrites it, nor
  // says its error
  const asked = useRef(0);
  function list() {
    const mine = ++asked.current;
    const path =
      `/v1/projects?sort=${order}&offset=${(page - 1) * perPage}` +
      `&limit=${perPage}` +
      (showArchived ? "&archived=true" : "");
    response(path)
      .then(async (r) => {
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        const got = ((await r.json()) ?? []) as Project[];
        if (asked.current !== mine) return;
        setArchivedCount(Number(r.headers.get("X-Archived-Count") ?? 0));
        // a page emptied (its last project gone): the last one there is
        if (!got.length && page > 1) return setPage(pageCount(n));
        setTotal(n);
        setItems(got);
      })
      .catch((e) => {
        if (asked.current === mine) setError(message(e));
      });
  }
  useEffect(list, [order, page, showArchived]);
  function sortBy(by: Order) {
    setOrder(by);
    setPage(1);
  }
  function showArchivedList(on: boolean) {
    setArchived(on);
    setPage(1);
  }
  useEffect(() => {
    if (!anyArchived) showArchivedList(false);
  }, [anyArchived]);
  // changed: the list and the sidebar read again
  const changed = () => {
    list();
    onRefresh();
  };
  function pin(p: Project) {
    api(`/v1/projects/${enc(p.id)}`, "PATCH", { pinned: !p.pinned })
      .catch(goneIsDone)
      .then(changed)
      .catch((e) => setError(message(e)));
  }
  function archive(p: Project) {
    api(`/v1/projects/${enc(p.id)}`, "PATCH", { archived: !p.archived })
      .catch(goneIsDone)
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
        <ListTools
          searchLabel={t("searchProjects")}
          onSearch={onSearch}
          order={order}
          onOrder={sortBy}
        >
          <AddButton onClick={onNew} />
        </ListTools>
      </div>
      {anyArchived && (
        <SwitchRow
          label={t("archived")}
          on={showArchived}
          onChange={showArchivedList}
        />
      )}
      {confirmDialog}
      <div className="card-list">
        {items.map((p) => (
          <div
            key={p.id}
            className={"item-card-row" + (p.pinned ? " pinned" : "")}
          >
            {/* the name, how long ago under it, the pair centred (11/12) */}
            <button
              className="item-card project-card"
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
                <span
                  className="muted"
                  id={"project-ago-" + p.id}
                  aria-hidden="true"
                >
                  <Ago
                    at={
                      order === "created" ? p.created : p.changed || p.created
                    }
                  />
                </span>
              </span>
            </button>
            {/* the pin of one pinned, beside its menu: a click unpins it
                (15/12, Antonio: a pin that shows is a toggle) */}
            {p.pinned && (
              <button
                type="button"
                className="card-pin"
                aria-label={t("unpin")}
                data-tip={t("unpin")}
                onClick={(e) => {
                  // the pin goes: the focus to its card, not lost
                  e.currentTarget.parentElement
                    ?.querySelector<HTMLElement>(".item-card")
                    ?.focus();
                  pin(p);
                }}
              >
                <PinIcon size={16} />
              </button>
            )}
            <CardMenu
              label={t("projectMenu")}
              tip={false}
              items={[
                {
                  icon: <ExternalLinkIcon size={16} />,
                  label: t("open"),
                  onClick: () => onOpen(p.id),
                },
                {
                  icon: <PenLineIcon size={16} />,
                  label: t("editDetails"),
                  onClick: () => setEditing(p),
                },
                // an archived one is pinned by restoring it first, as a chat
                ...(p.archived
                  ? []
                  : [
                      {
                        icon: <PinIcon size={16} />,
                        label: t(p.pinned ? "unpin" : "pin"),
                        onClick: () => pin(p),
                      },
                    ]),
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
      <Pages page={page} last={pageCount(total)} onPage={setPage} />
      {editing && (
        <NewProjectDialog
          project={editing}
          byKey={false}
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
      if (e instanceof ApiError && e.status === 404) return true;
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
      if (e instanceof ApiError && e.status === 404) return true;
      setError(message(e));
      return false;
    }
  }
  // takeOff removes the project only: its files stay where they are, its
  // wiki and cards with them (asked, not as a danger: audit 10/12)
  async function takeOff(id: string) {
    if (!(await ask(t("removeProjectConfirm"), t("removeProject"), true)))
      return false;
    try {
      await api(`/v1/projects/${enc(id)}?keep=true`, "DELETE").catch(
        goneIsDone,
      );
      return true;
    } catch (e) {
      setError(message(e));
      return false;
    }
  }
  return [confirmDialog, remove, takeOff] as const;
}
