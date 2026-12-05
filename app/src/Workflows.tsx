import { WorkflowGraph } from "./WorkflowGraph";
import { useEffect, useState } from "react";
import { api, ApiError, enc, message } from "./api";
import type { Profile, Obj } from "./types";
import { useI18n, tOr } from "./i18n";
import {
  ErrorBox,
  ListInput,
  Markdown,
  useOpened,
  useConfirm,
  usePolling,
  AddButton,
  BackButton,
} from "./ui";
import { agentTitle, newItem, type PathSetter } from "./state";
import { notify, useErrorNote } from "./notify";
import { SelectField } from "./AgentPicker";
import { TrashIcon } from "./icons";
// runItem opens a run: [~run, id] in the address.
const runItem = "~run";
interface Step {
  name: string;
  worker: string;
  task: string;
  skill?: string;
  needs?: string[];
}
interface Saved {
  name: string;
  description: string;
  brief?: string;
  plan: { steps: Step[]; output: string };
}
interface WorkflowRun {
  id: string;
  state: string;
  error?: string;
  output?: string;
  plan?: Saved["plan"];
  steps?: Record<string, { status: string; report?: string }>;
  spent?: { usage?: { cost?: number } };
}
// Workflows: the list, with the form of the one the address names ([name],
// or [~new] for a new one) or a run of them ([~run, id]).
export function Workflows({
  path,
  onPath,
  profiles,
}: {
  path: string[];
  onPath: PathSetter;
  profiles: Profile[];
}) {
  const { t } = useI18n();
  const [confirmDialog, , remove] = useConfirm();
  const [items, setItems] = useState<Saved[]>([]);
  const [runs, setRuns] = useState<WorkflowRun[]>([]);
  const [run, setRun] = useState<WorkflowRun>();
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [brief, setBrief] = useState("");
  const [steps, setSteps] = useState<Step[]>([]);
  const [output, setOutput] = useState("");
  const [, setError] = useErrorNote();
  const [report, setReport] = useState("");
  const [resolve, setResolve] = useState("");
  const [loaded, setLoaded] = useState(false);
  const runID = path[0] === runItem ? (path[1] ?? "") : "";
  useOpened(
    path[0] === runItem ? "" : (path[0] ?? ""),
    items,
    loaded,
    (w) => w.name,
    edit,
    () => setEditing(false),
    () => onPath([], { replace: true }), // one no longer there
  );
  // The run the address names, read again when it changes.
  useEffect(() => {
    if (!runID) {
      setRun(undefined);
      return;
    }
    let live = true; // an answer for a run asked before is dropped
    api<WorkflowRun>(`/v1/workflow-runs/${enc(runID)}`)
      .then((r) => live && setRun(r))
      .catch((e) => {
        if (!live) return;
        if (e instanceof ApiError && e.status === 404)
          onPath([], { replace: true }); // a run no longer there
        else setError(message(e));
      });
    return () => {
      live = false;
    };
  }, [runID]);
  function reload() {
    Promise.all([
      api<Saved[]>("/v1/workflows"),
      api<WorkflowRun[]>("/v1/workflow-runs"),
    ])
      .then(([w, r]) => {
        setItems(w ?? []);
        setRuns(r ?? []);
        setLoaded(true);
      })
      .catch((e) => setError(message(e)));
  }
  useEffect(reload, []);
  usePolling(reload, 8000, []);
  // the run open, followed until closed
  usePolling(
    () => {
      if (run)
        api<WorkflowRun>(`/v1/workflow-runs/${enc(run.id)}`)
          .then(setRun)
          .catch((e) => setError(message(e)));
    },
    5000,
    [run?.id],
  );
  function edit(w?: Saved) {
    setEditing(true);
    setName(w?.name ?? "");
    setDescription(w?.description ?? "");
    setBrief(w?.brief ?? "");
    setSteps(w?.plan.steps ?? [{ name: "", worker: "default", task: "" }]);
    setOutput(w?.plan.output ?? "");
  }
  function update(i: number, patch: Partial<Step>) {
    setSteps((ss) => ss.map((s, j) => (j === i ? { ...s, ...patch } : s)));
  }
  async function action(path: string, body?: Obj) {
    try {
      await api(`/v1/workflow-runs/${enc(run!.id)}/${path}`, "POST", body);
      setRun(await api<WorkflowRun>(`/v1/workflow-runs/${enc(run!.id)}`));
      setResolve("");
      reload();
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <>
      {confirmDialog}
      <div className="page-header">
        {/* the title is what is open: a run, the workflow, a new one, or the
            list */}
        <div className="title-head page-title">
          {path.length > 0 && <BackButton onClick={() => onPath([])} />}
          <h1>
            {runID
              ? `${t("run")} ${runID}`
              : path[0] === newItem
                ? t("newWorkflow")
                : path[0] || t("workflows")}
          </h1>
        </div>
        {path.length === 0 && <AddButton onClick={() => onPath([newItem])} />}
      </div>
      {editing && (
        <form
          className="surface stack"
          onSubmit={(e) => {
            e.preventDefault();
            // PUT makes or replaces: a new one never takes a name in use.
            if (path[0] === newItem && items.some((w) => w.name === name)) {
              setError(t("nameTaken"));
              return;
            }
            api(`/v1/workflows/${enc(name)}`, "PUT", {
              description,
              brief,
              plan: { steps, output: output || steps.at(-1)?.name },
            })
              .then(() => {
                notify("success", t("saved"));
                onPath([]);
                reload();
              })
              .catch((e) => setError(message(e)));
          }}
        >
          <label>
            {t("name")}
            <input
              required
              pattern="[A-Za-z0-9][A-Za-z0-9_-]{0,39}"
              title={t("nameRule")}
              readOnly={path[0] !== newItem} // a rename would make a copy
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label>
            {t("description")}
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </label>
          <label>
            {t("brief")}
            <textarea
              value={brief}
              onChange={(e) => setBrief(e.target.value)}
            />
          </label>
          {steps.map((s, i) => (
            <fieldset className="surface stack" key={i}>
              <legend>
                {t("steps")} {i + 1}
              </legend>
              <label>
                {t("name")}
                <input
                  required
                  pattern="[a-z0-9][a-z0-9_-]{0,63}"
                  title={t("lowerNameRule")}
                  value={s.name}
                  onChange={(e) => {
                    const nextName = e.target.value;
                    if (output === s.name) setOutput(nextName);
                    update(i, { name: nextName });
                  }}
                />
              </label>
              <div className="select-label">
                {t("agent")}
                <SelectField
                  name={t("agent")}
                  value={s.worker}
                  options={profiles.map((p) => ({
                    value: p.name,
                    title: agentTitle(p, t),
                  }))}
                  onChange={(v) => update(i, { worker: v })}
                />
              </div>
              <label>
                {t("task")}
                <textarea
                  required
                  value={s.task}
                  onChange={(e) => update(i, { task: e.target.value })}
                />
              </label>
              <label>
                {t("skills")}
                <input
                  value={s.skill ?? ""}
                  onChange={(e) =>
                    update(i, { skill: e.target.value || undefined })
                  }
                />
              </label>
              <label>
                {t("needs")}
                <ListInput
                  value={s.needs ?? []}
                  onChange={(needs) => update(i, { needs })}
                />
              </label>
              <button
                className="danger-button"
                type="button"
                disabled={steps.length === 1}
                onClick={() => setSteps((ss) => ss.filter((_, j) => j !== i))}
              >
                <TrashIcon size={16} />
                {t("remove")}
              </button>
            </fieldset>
          ))}
          <button
            type="button"
            onClick={() =>
              setSteps((s) => [...s, { name: "", worker: "default", task: "" }])
            }
          >
            {t("addStep")}
          </button>
          <div className="select-label">
            {t("output")}
            <SelectField
              name={t("output")}
              value={output || steps.at(-1)?.name || ""}
              options={steps.map((s) => ({ value: s.name, title: s.name }))}
              onChange={setOutput}
            />
          </div>
          <div className="actions">
            <button className="primary">{t("save")}</button>
            <button type="button" onClick={() => onPath([])}>
              {t("cancel")}
            </button>
          </div>
        </form>
      )}
      {items.map((w) => (
        <section className="surface" key={w.name}>
          <h2>{w.name}</h2>
          <p>{w.description}</p>
          <WorkflowGraph steps={w.plan.steps} />
          <div className="actions">
            <button
              onClick={() =>
                api<{ id: string }>(
                  `/v1/workflows/${enc(w.name)}/runs`,
                  "POST",
                  {},
                )
                  .then((r) => {
                    onPath([runItem, r.id]);
                    reload();
                  })
                  .catch((e) => setError(message(e)))
              }
            >
              {t("runNow")}
            </button>
            <button onClick={() => onPath([w.name])}>{t("edit")}</button>
            <button
              className="danger-button"
              onClick={() =>
                remove(`/v1/workflows/${enc(w.name)}`, reload, setError)
              }
            >
              <TrashIcon size={16} />
              {t("delete")}
            </button>
          </div>
        </section>
      ))}
      <h2>{t("runs")}</h2>
      <div className="surface">
        {runs.length === 0 && <p className="muted">{t("empty")}</p>}
        {runs.map((r) => (
          <div className="list-row" key={r.id}>
            <button className="quiet" onClick={() => onPath([runItem, r.id])}>
              {r.id}
            </button>
            <span>{tOr(t, r.state)}</span>
          </div>
        ))}
      </div>
      {run && (
        <section className="surface">
          <div className="page-header">
            <h2>{tOr(t, run.state)}</h2>
            <button onClick={() => onPath([])}>{t("close")}</button>
          </div>
          <ErrorBox error={run.error ?? ""} />
          {run.output && <Markdown text={run.output} />}{" "}
          {run.plan?.steps?.map((s) => (
            <div className="surface" key={s.name}>
              <h3>
                {s.name} · {run.steps?.[s.name]?.status ?? t("waiting")}
              </h3>
              <p>{s.task}</p>
              {run.steps?.[s.name]?.report && (
                <Markdown text={run.steps[s.name].report!} />
              )}{" "}
              {run.state !== "running" &&
                run.steps?.[s.name]?.status === "pending" && (
                  <div className="actions">
                    <button
                      onClick={() => action(`steps/${enc(s.name)}/retry`)}
                    >
                      {t("retry")}
                    </button>
                    <button
                      onClick={() => {
                        setResolve(s.name);
                        setReport("");
                      }}
                    >
                      {t("resolve")}
                    </button>
                  </div>
                )}
            </div>
          ))}
          {resolve && (
            <form
              className="stack"
              onSubmit={(e) => {
                e.preventDefault();
                void action(`steps/${enc(resolve)}/resolve`, { report });
              }}
            >
              <label>
                {t("report")}
                <textarea
                  required
                  value={report}
                  onChange={(e) => setReport(e.target.value)}
                />
              </label>
              <div className="actions">
                <button className="primary">{t("save")}</button>
              </div>
            </form>
          )}
          <div className="actions">
            {run.state === "failed" && (
              <button onClick={() => action("resume")}>{t("resume")}</button>
            )}
            {run.state !== "running" && (
              <button
                className="danger-button"
                onClick={() =>
                  remove(
                    `/v1/workflow-runs/${enc(run.id)}`,
                    () => {
                      onPath([], { replace: true });
                      reload();
                    },
                    setError,
                  )
                }
              >
                <TrashIcon size={16} />
                {t("delete")}
              </button>
            )}
          </div>
        </section>
      )}
    </>
  );
}
