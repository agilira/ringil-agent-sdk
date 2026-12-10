import { useEffect, useState, useRef } from "react";
import { ProjectList, useDeleteProject } from "./ProjectList";
import { ProjectBoard } from "./ProjectBoard";
import { ProjectNotes } from "./ProjectNotes";
import { api, ApiError, enc, message } from "./api";
import type { Conversation, Profile, Project, Timeline } from "./types";
import { useI18n, tOr } from "./i18n";
import { type PathSetter } from "./state";
import {
  BackButton,
  FadingTitle,
  tabKeys,
  useConfirm,
  usePolling,
  Notice,
  AddButton,
} from "./ui";
import { notify, useErrorNote } from "./notify";
import { SelectField } from "./AgentPicker";
import { LoaderIcon, RefreshIcon, TrashIcon, UnlinkIcon } from "./icons";
// projectTabs are a project's views, the second part of its address.
const projectTabs = ["board", "timeline", "notes", "projectChats"] as const;
// Projects: the list, or the project the address names ([id, tab]).
export function Projects({
  path,
  onPath,
  onNew,
  profiles,
  onChat,
  onRefresh,
  nativeUpload = false,
}: {
  path: string[];
  onPath: PathSetter;
  // onNew opens the new project's dialog (the app's)
  onNew: () => void;
  profiles: Profile[];
  onChat: (id?: string, project?: string) => void;
  onRefresh: () => void;
  nativeUpload?: boolean;
}) {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const id = path[0] ?? "";
  const tab: string = projectTabs.find((k) => k === path[1]) ?? "board";
  const setId = (next: string) => onPath(next ? [next] : []);
  const setTab = (next: string) => onPath(next === "board" ? [id] : [id, next]);
  const [project, setProject] = useState<Project>();
  const [error, setError] = useErrorNote();
  const [timeline, setTimeline] = useState<Timeline[]>([]);
  const [hasOlder, setHasOlder] = useState(true);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const timelineView = useRef<HTMLDivElement>(null);
  const selectedProject = useRef(id);
  selectedProject.current = id;
  const [notes, setNotes] = useState<string[]>([]);
  const [chats, setChats] = useState<Conversation[]>([]);
  const [comment, setComment] = useState("");
  const [kind, setKind] = useState("comment");
  const [deleteDialog, deleteProject, takeOffProject] = useDeleteProject();
  const [agents, setAgents] = useState<Profile[]>([]);
  const base = `/v1/projects/${enc(id)}`;
  function reload() {
    if (!id) return;
    Promise.all([
      api<Project>(base),
      api<{ events: Timeline[] }>(`${base}/timeline?limit=100`),
      api<string[]>(`${base}/notes`),
      api<Conversation[]>(`/v1/conversations?project=${enc(id)}`),
    ])
      .then(([p, t, n, c]) => {
        if (selectedProject.current !== id) return;
        const el = timelineView.current;
        const bottom =
          !el || el.scrollHeight - el.scrollTop - el.clientHeight < 120;
        setProject(p);
        setTimeline((old) => mergeTimeline(old, t.events ?? []));
        if (bottom)
          requestAnimationFrame(() => {
            if (timelineView.current)
              timelineView.current.scrollTop =
                timelineView.current.scrollHeight;
          });
        setNotes(n ?? []);
        setChats(c ?? []);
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
    api<Profile[]>("/v1/settings/profiles")
      .then((ps) =>
        setAgents([
          ...profiles.filter((p) => p.name === "default"),
          ...ps.filter((p) => !p.main && p.tools == null),
        ]),
      )
      .catch((e) => setError(message(e)));
  }, [profiles]);
  useEffect(() => {
    setProject(undefined);
    setTimeline([]);
    setHasOlder(true);
    setError("");
    reload();
  }, [id]);
  usePolling(reload, 7000, [id]); // reload does nothing without a project
  useEffect(() => {
    if (tab === "timeline" && timelineView.current)
      timelineView.current.scrollTop = timelineView.current.scrollHeight;
  }, [tab]);
  async function loadOlder() {
    if (loadingOlder || !hasOlder || !timeline.length) return;
    const first = timeline[0].seq;
    if (first <= 1) {
      setHasOlder(false);
      return;
    }
    setLoadingOlder(true);
    const el = timelineView.current;
    const height = el?.scrollHeight ?? 0;
    const top = el?.scrollTop ?? 0;
    try {
      const from = Math.max(1, first - 100);
      const data = await api<{ events: Timeline[] }>(
        `${base}/timeline?from=${from}&limit=${first - from}`,
      );
      const older = (data.events ?? []).filter((e) => e.seq < first);
      setTimeline((old) => mergeTimeline(older, old));
      setHasOlder(older.length > 0 && older[0].seq > 1);
      requestAnimationFrame(() => {
        if (timelineView.current)
          timelineView.current.scrollTop =
            timelineView.current.scrollHeight - height + top;
      });
    } catch (e) {
      setError(message(e));
    } finally {
      setLoadingOlder(false);
    }
  }
  if (!id)
    return (
      <ProjectList
        onOpen={setId}
        onNew={onNew}
        onRefresh={onRefresh}
        nativeUpload={nativeUpload}
      />
    );
  return (
    <>
      {confirmDialog}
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
        state={project?.wiki}
        onRetry={() =>
          void api(`${base}/wiki`, "POST")
            .then(reload)
            .catch((e) => setError(message(e)))
        }
      />
      <div
        className="tabs"
        role="tablist"
        aria-label={project?.name}
        onKeyDown={tabKeys}
      >
        {projectTabs.map((k) => (
          <button
            role="tab"
            id={`tab-${k}`}
            aria-controls="project-panel"
            aria-selected={tab === k}
            tabIndex={tab === k ? 0 : -1}
            key={k}
            onClick={() => setTab(k)}
          >
            {t(k)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="project-panel" aria-labelledby={`tab-${tab}`}>
        {tab === "board" ? (
          <ProjectBoard
            key={id}
            project={project}
            setProject={setProject}
            id={id}
            base={base}
            path={path}
            onPath={onPath}
            agents={agents}
            onChat={onChat}
            reload={reload}
            setError={setError}
            remove={remove}
          />
        ) : tab === "timeline" ? (
          <>
            <button
              onClick={loadOlder}
              disabled={
                loadingOlder ||
                !hasOlder ||
                !timeline.length ||
                timeline[0].seq <= 1
              }
            >
              {t("older")}
            </button>
            <div
              className="timeline"
              ref={timelineView}
              onScroll={(e) => {
                if (e.currentTarget.scrollTop < 4) void loadOlder();
              }}
            >
              {timeline.map((e) => (
                <article key={e.seq}>
                  <p>
                    <strong>{e.actor}</strong> · {tOr(t, e.kind)}{" "}
                    {e.card && (
                      <span>
                        {project?.cards?.find((c) => c.id === e.card)?.title ??
                          e.card}
                      </span>
                    )}
                  </p>
                  <p>{e.text}</p>
                  <time className="muted" dateTime={e.at}>
                    {new Date(e.at).toLocaleString()}
                  </time>
                  {e.conversation && (
                    <button
                      className="quiet"
                      aria-label={`${t("conversations")}: ${e.text}`}
                      onClick={() => onChat(e.conversation, id)}
                    >
                      {t("conversations")}
                    </button>
                  )}
                </article>
              ))}
            </div>
            <form
              className="surface stack"
              onSubmit={(e) => {
                e.preventDefault();
                api(`${base}/timeline`, "POST", { kind, text: comment })
                  .then(() => {
                    setComment("");
                    reload();
                  })
                  .catch((e) => setError(message(e)));
              }}
            >
              <div className="select-label">
                {t("kind")}
                <SelectField
                  name={t("kind")}
                  value={kind}
                  options={[
                    { value: "comment", title: t("comment") },
                    { value: "decision", title: t("decision") },
                  ]}
                  onChange={setKind}
                />
              </div>
              <label>
                {t("content")}
                <textarea
                  required
                  value={comment}
                  onChange={(e) => setComment(e.target.value)}
                />
              </label>
              <div className="actions">
                <button className="primary" disabled={project?.archived}>
                  {t("save")}
                </button>
              </div>
            </form>
          </>
        ) : tab === "notes" ? (
          <ProjectNotes
            key={id}
            project={project}
            notes={notes}
            setNotes={setNotes}
            id={id}
            base={base}
            path={path}
            onPath={onPath}
            reload={reload}
            setError={setError}
            remove={remove}
          />
        ) : (
          <div className="surface">
            {chats.map((c) => (
              <div className="list-row" key={c.id}>
                <button className="quiet" onClick={() => onChat(c.id, id)}>
                  {c.title || c.id}
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    </>
  );
}

// WikiState says the project's wiki being written in the background, or
// that it was not, with a retry; nothing once it is there.
function WikiState({
  state,
  onRetry,
}: {
  state?: string;
  onRetry: () => void;
}) {
  const { t } = useI18n();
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
      <button onClick={onRetry}>
        <RefreshIcon size={16} />
        {t("tryAgain")}
      </button>
    </p>
  );
}

function mergeTimeline(a: Timeline[], b: Timeline[]) {
  return [...new Map([...a, ...b].map((e) => [e.seq, e])).values()].sort(
    (a, b) => a.seq - b.seq,
  );
}
