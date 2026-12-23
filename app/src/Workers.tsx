import { useState } from "react";
import { Markdown } from "./ui";
import type { Call, RunEvent } from "./types";
import { stepWords } from "./Turns";
import { useI18n } from "./i18n";
import {
  ChevronDownIcon,
  ChevronRightIcon,
  CircleCheckIcon,
  CircleIcon,
  LoaderIcon,
  StopIcon,
} from "./icons";

// The subagents of a run (package delegate): each task a worker runs, as
// its events tell it, so the person sees who works on what and can stop
// one while the agent goes on.
export type WorkerTask = {
  task: number;
  worker: string;
  // description: the few words the agent named the task with
  description?: string;
  // step: the call the worker runs now
  step?: Call;
  // model: the model it answers with (its first answer says)
  model?: string;
  state: "running" | "stopping" | "done" | "failed" | "stopped";
};

export type Tasks = {
  byTask: Record<number, WorkerTask>;
  // what the agent named each task, by its delegate call
  named: Record<string, string>;
};

export const noTasks: Tasks = { byTask: {}, named: {} };

// tasksAfter is the tasks once e is told.
export function tasksAfter(s: Tasks, e: RunEvent): Tasks {
  if (e.kind === "moved") return noTasks;
  // the agent hands a task (the delegate tool, or a worker's own tool,
  // named after it): its words, kept for the worker's events to find by
  // their parent_call
  if (!e.parent && e.kind === "tool_start" && e.call) {
    const d = (e.call.input as { description?: unknown } | undefined)
      ?.description;
    if (typeof d !== "string" || !d.trim()) return s;
    return { ...s, named: { ...s.named, [e.call.id]: d.trim() } };
  }
  if (!e.parent || !e.task || !e.worker) return s;
  const was = s.byTask[e.task];
  const named = e.parent_call ? s.named[e.parent_call] : undefined;
  // a follow-up (continue_task) runs it again
  const again = was && was.state !== "running" && was.state !== "stopping";
  const t: WorkerTask = {
    task: e.task,
    worker: e.worker,
    description: named ?? was?.description,
    step: again ? undefined : was?.step,
    state: again || !was ? "running" : was.state,
  };
  if (e.kind === "tool_start" && e.call) t.step = e.call;
  t.model = e.kind === "model" && e.model ? e.model : was?.model;
  if (e.kind === "done") t.state = "done";
  if (e.kind === "failed")
    t.state =
      was?.state === "stopping" || e.error?.code === "CANCELLED"
        ? "stopped"
        : "failed";
  if (e.kind === "done" || e.kind === "failed") t.step = undefined;
  return { ...s, byTask: { ...s.byTask, [e.task]: t } };
}

// stopping marks a task the person stopped, until its end arrives.
export function stopping(s: Tasks, task: number): Tasks {
  const t = s.byTask[task];
  if (!t || t.state !== "running") return s;
  return { ...s, byTask: { ...s.byTask, [task]: { ...t, state: "stopping" } } };
}

// stopFailed puts back a task whose stop did not reach the server: it
// runs, and can be stopped again.
export function stopFailed(s: Tasks, task: number): Tasks {
  const t = s.byTask[task];
  if (!t || t.state !== "stopping") return s;
  return { ...s, byTask: { ...s.byTask, [task]: { ...t, state: "running" } } };
}

// shownTasks are the tasks the dock shows: all of the run's while one
// still works; when none does the dock goes (the chat tells the rest).
export function shownTasks(s: Tasks): WorkerTask[] {
  const all = Object.values(s.byTask).sort((a, b) => a.task - b.task);
  return all.some((t) => t.state === "running" || t.state === "stopping")
    ? all
    : [];
}

// WorkersDock is the subagents at work, over the box to write in: a
// header with how many run, one line each with what it does now and a
// button to stop it.
export function WorkersDock({
  tasks,
  onStop,
}: {
  tasks: WorkerTask[];
  onStop: (task: number) => void;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(true);
  const running = tasks.filter(
    (x) => x.state === "running" || x.state === "stopping",
  ).length;
  return (
    <section className="dock-part workers" aria-label={t("subagents")}>
      <button
        type="button"
        className="dock-head"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="dock-title">{t("subagents")}</span>
        <span className="dock-count" aria-live="polite">
          {t("subagentsRunning").replace("{n}", String(running))}
        </span>
        <ChevronDownIcon size={14} />
      </button>
      {open && (
        <ul className="dock-body worker-list">
          {tasks.map((x) => (
            <WorkerRow key={x.task} task={x} onStop={onStop} />
          ))}
        </ul>
      )}
    </section>
  );
}

function WorkerRow({
  task,
  onStop,
}: {
  task: WorkerTask;
  onStop: (task: number) => void;
}) {
  const { t } = useI18n();
  const going = task.state === "running" || task.state === "stopping";
  const w = task.step ? stepWords(task.step, t) : undefined;
  // two tasks of one worker: told apart by what each does
  const stopLabel = t("stopSubagent").replace(
    "{name}",
    `${task.worker} · ${task.description ?? "#" + task.task}`,
  );
  const now = going
    ? w
      ? `${w.verb} ${w.object}`.trim()
      : t("subagentStarting")
    : t(
        task.state === "done"
          ? "subagentDone"
          : task.state === "stopped"
            ? "subagentStopped"
            : "subagentFailed",
      );
  return (
    <li className={"worker-item " + task.state}>
      <span className="todo-mark">
        {going ? (
          <LoaderIcon size={16} />
        ) : task.state === "done" ? (
          <CircleCheckIcon size={16} />
        ) : (
          <CircleIcon size={16} />
        )}
      </span>
      <span className="worker-text">
        <span className="worker-name">{task.worker}</span>
        {task.description && (
          <span className="worker-what"> · {task.description}</span>
        )}
        <span className="worker-now">
          {now}
          {task.model && <span className="worker-model"> · {task.model}</span>}
        </span>
      </span>
      {going && (
        <button
          type="button"
          className="icon-button worker-stop"
          // not disabled: the focus stays on it while it stops
          aria-disabled={task.state === "stopping"}
          aria-label={stopLabel}
          title={stopLabel}
          onClick={() => task.state === "running" && onStop(task.task)}
        >
          <StopIcon size={20} />
        </button>
      )}
    </li>
  );
}

// noticeOf reads a message that is not the person's (a notice): a
// background task's report, as package delegate writes it, or a check the
// agent set (package later), or the chat moved to another place (serve's
// GoOnIn). undefined for another text.
export function noticeOf(text: string):
  | {
      kind: "task";
      task: number;
      worker: string;
      report: string;
      // stopped: the person stopped it (Crew.Stop); no report
      stopped?: boolean;
    }
  | { kind: "check" }
  // moved: the chat went on in another place, to its name; none, it
  // could not
  | { kind: "moved"; to?: string }
  | undefined {
  const m =
    /^<task-report task="(\d+)" worker="([^"]*)">\n[^\n]*\n([\s\S]*?)\n?<\/task-report>\s*$/.exec(
      text.trim(),
    );
  if (m) {
    // the cost line is for the agent; the chat shows the cost its own way
    const report = m[3].replace(/\n\[worker: [^\]\n]*\]\s*$/, "").trim();
    const stopped = /^The user stopped task \d+ /.test(report);
    return {
      kind: "task",
      task: Number(m[1]),
      worker: m[2],
      report: stopped ? "" : report,
      ...(stopped ? { stopped } : {}),
    };
  }
  if (/^<check-later[\s>]/.test(text.trim())) return { kind: "check" };
  const moved = /^<moved to="([^"\n]*)">/.exec(text.trim());
  if (moved) return { kind: "moved", to: moved[1] };
  if (/^<not-moved>/.test(text.trim())) return { kind: "moved" };
  return undefined;
}

// CompactLine is a /compact in the chat (15/12): a line that says the
// conversation was summed up, the summary under it on a click; while it is
// written, a line that says so.
export function CompactLine({
  summary,
  focus,
}: {
  summary: string;
  focus?: string;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  if (!summary)
    return (
      <div className="steps-line notice-line" role="status">
        {t("compacting")}
      </div>
    );
  return (
    <div className="steps notice-steps">
      <button
        type="button"
        className="steps-line"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="steps-label">
          {t("compacted")}
          {focus && <span className="compact-focus"> · {focus}</span>}
        </span>
        <ChevronRightIcon size={12} />
      </button>
      {open && (
        <div className="notice-body">
          <Markdown text={summary} />
        </div>
      )}
    </div>
  );
}

// NoticeLine is a notice in the chat: not a bubble of the person's, a
// line that says what came, the report under it on a click.
export function NoticeLine({ text }: { text: string }) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const n = noticeOf(text);
  const label =
    n?.kind === "task"
      ? t(n.stopped ? "taskStopped" : "taskReport").replace("{name}", n.worker)
      : n?.kind === "check"
        ? t("checkNotice")
        : n?.kind === "moved"
          ? n.to === undefined
            ? t("notMovedNotice")
            : t("movedNotice").replace("{name}", () => n.to!)
          : t("systemNotice");
  const body = n?.kind === "task" ? n.report : n ? "" : text;
  if (!body) return <div className="steps-line notice-line">{label}</div>;
  return (
    <div className="steps notice-steps">
      <button
        type="button"
        className="steps-line"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="steps-label">{label}</span>
        <ChevronRightIcon size={12} />
      </button>
      {open && (
        <div className="notice-body">
          <Markdown text={body} />
        </div>
      )}
    </div>
  );
}
