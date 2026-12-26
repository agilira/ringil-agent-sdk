import { useEffect, useState, useRef } from "react";
import { ProjectList, useDeleteProject } from "./ProjectList";
import { GalleryPage } from "./Gallery";
import { ArtifactsPage } from "./Artifacts";
import { api, ApiError, enc, message } from "./api";
import { PageMore, pageAsk, pageFrom, usePages, type Find } from "./pages";
import type { Conversation, GalleryItem, Project } from "./types";
import { useI18n } from "./i18n";
import { type PathSetter } from "./state";
import { BackButton, FadingTitle, usePolling, Notice, AddButton } from "./ui";
import { notify, useErrorNote } from "./notify";
import { oneAtATime } from "./oneAtATime";
import { LoaderIcon, RefreshIcon, TrashIcon, UnlinkIcon } from "./icons";
// findChats are a project's chats; none asked, none.
const findChats: Find<Conversation> = (project, ask) =>
  project
    ? api<Conversation[]>(
        `/v1/conversations?project=${enc(project)}&${pageAsk(ask)}`,
        "GET",
        undefined,
        ask.signal,
      ).then((x) => pageFrom(x ?? [], ask, (c) => c))
    : { rows: [] };

// Projects: the list, or the project the address names ([id, tab]).
export function Projects({
  path,
  onPath,
  onNew,
  onSearch,
  onChat,
  onRefresh,
  projects,
  onGallerySearch,
  onGalleryList,
  onArtifact,
  onArtifactSearch,
}: {
  // onArtifact opens one of its artifacts in the Artifacts' page (13/12);
  // onArtifactSearch opens the app's search on them
  onArtifact: (id: string) => void;
  onArtifactSearch: () => void;
  path: string[];
  onPath: PathSetter;
  // onNew opens the new project's dialog (the app's)
  onNew: () => void;
  // onSearch opens the app's search on the projects
  onSearch: () => void;
  onChat: (id?: string, project?: string, files?: File[]) => void;
  onRefresh: () => void;
  // projects: every one, where a media of this one can go too;
  // onGallerySearch opens the app's search on the gallery
  projects: Project[];
  onGallerySearch: () => void;
  // onGalleryList: its media's titles, for the address's crumb
  onGalleryList: (items: GalleryItem[]) => void;
}) {
  const { t } = useI18n();
  const id = path[0] ?? "";
  const setId = (next: string) => onPath(next ? [next] : []);
  const [project, setProject] = useState<Project>();
  const [error, setError] = useErrorNote();
  const selectedProject = useRef(id);
  selectedProject.current = id;
  const chats = usePages(findChats, id);
  const [deleteDialog, deleteProject, takeOffProject] = useDeleteProject();
  const base = `/v1/projects/${enc(id)}`;
  function reload() {
    if (!id) return;
    api<Project>(base)
      .then((p) => {
        if (selectedProject.current === id) setProject(p);
      })
      .catch((e) => {
        if (selectedProject.current !== id) return;
        // A project not there (removed, or a stale address): back to the
        // list, in place of the address, not a page loading for ever.
        if (e instanceof ApiError && e.status === 404)
          onPath([], { replace: true });
        else setError(message(e));
      });
  }
  useEffect(() => {
    setProject(undefined);
    setError("");
    reload();
  }, [id]);
  useEffect(() => {
    if (chats.end.failed) setError(chats.end.failed);
  }, [chats.end.failed]);
  const poll = () => {
    reload();
    if (id) chats.again();
  };
  usePolling(poll, 7000, [id]); // reload does nothing without a project
  if (!id)
    return (
      <ProjectList
        onOpen={setId}
        onNew={onNew}
        onSearch={onSearch}
        onRefresh={onRefresh}
      />
    );
  return (
    <>
      {deleteDialog}
      {/* the way back beside the title, as every page's; a long title
          fades on one line, the actions under it (03/12, 09/12) */}
      <div className="page-header project-header">
        <div className="title-head page-title">
          <BackButton onClick={() => setId("")} />
          <h1 className="project-title">
            <FadingTitle text={project?.name ?? t("loading")} />
          </h1>
        </div>
        <AddButton label={t("newChat")} onClick={() => onChat("", id)} />
      </div>
      <div className="actions project-actions">
        <button
          onClick={() =>
            api(base, "PATCH", { archived: !project?.archived })
              .then(() => {
                notify("success", t("saved"));
                reload();
                onRefresh();
              })
              .catch((e) => setError(message(e)))
          }
        >
          {t(project?.archived ? "restore" : "archive")}
        </button>
        <button
          onClick={() =>
            void takeOffProject(id).then((done) => {
              if (!done) return;
              setId("");
              onRefresh();
            })
          }
        >
          <UnlinkIcon size={16} />
          {t("removeProject")}
        </button>
        <button
          className="danger-button"
          onClick={() =>
            void deleteProject(id).then((done) => {
              if (!done) return;
              setId("");
              onRefresh();
            })
          }
        >
          <TrashIcon size={16} />
          {t("delete")}
        </button>
      </div>
      {!project && error && <Notice>{error}</Notice>}
      <p className="muted">{project?.brief}</p>
      <WikiState
        key={id}
        state={project?.wiki}
        onRetry={() =>
          api(`${base}/wiki`, "POST")
            .then(() => {
              if (selectedProject.current !== id) return;
              // writing from now: the button goes before a second click
              setProject((p) => p && { ...p, wiki: "writing" });
              reload();
            })
            .catch((e) => {
              if (selectedProject.current !== id) return;
              setError(message(e));
            })
        }
      />
      {/* the project's views come here, its context first (10/12); for
          now, its sessions */}
      <div className="surface">
        {(chats.settled ? chats.rows : undefined)?.map((c) => (
          <div className="list-row" key={c.id}>
            <button className="quiet" onClick={() => onChat(c.id, id)}>
              {c.title || c.id}
            </button>
          </div>
        ))}
        {chats.settled && <PageMore {...chats.end} />}
      </div>
      {/* its artifacts (13/12): those in its folder, else made in its
          chats; one opened is the Artifacts' page's */}
      <ArtifactsPage
        key={"artifacts-" + id}
        project={id}
        projects={projects}
        path={[]}
        onPath={(next) => next[0] && onArtifact(next[0])}
        onChat={(c) => onChat(c, id)}
        onReference={(f) => onChat("", id, [f])}
        onSearch={onArtifactSearch}
        onList={() => {}}
      />
      {/* its media (12/12): the gallery's, of this project; the address
          [id, media] shows one on the whole screen */}
      <GalleryPage
        key={id}
        project={id}
        projects={projects}
        path={path.slice(1)}
        onPath={(next, how) => onPath([id, ...next], how)}
        onReference={(f) => onChat("", id, [f])}
        onSearch={onGallerySearch}
        onList={onGalleryList}
      />
    </>
  );
}

// WikiState says the project's wiki being written in the background, or
// that it was not, with a retry, off while its request is on its way (a
// second click would be refused); nothing once it is there.
export function WikiState({
  state,
  onRetry,
}: {
  state?: string;
  onRetry: () => Promise<void>;
}) {
  const { t } = useI18n();
  const [asking, setAsking] = useState(false);
  const [run] = useState(() => oneAtATime(setAsking));
  if (state === "writing")
    return (
      <p className="project-wiki muted" role="status">
        <LoaderIcon size={16} />
        {t("wikiWriting")}
      </p>
    );
  if (state !== "failed") return null;
  return (
    <p className="project-wiki" role="status">
      {t("wikiFailed")}
      <button disabled={asking} onClick={() => void run(onRetry)}>
        <RefreshIcon size={16} />
        {t("tryAgain")}
      </button>
    </p>
  );
}
