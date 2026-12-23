import { describe, expect, it } from "vitest";
import {
  noticeOf,
  noTasks,
  shownTasks,
  stopFailed,
  stopping,
  tasksAfter,
  type Tasks,
} from "../src/Workers";
import type { RunEvent } from "../src/types";

let id = 0;
const ev = (e: Partial<RunEvent>): RunEvent =>
  ({ id: ++id, kind: "text", ...e }) as RunEvent;
const tell = (es: Partial<RunEvent>[], s: Tasks = noTasks) =>
  es.reduce((acc, e) => tasksAfter(acc, ev(e)), s);

const handed = {
  kind: "tool_start",
  call: {
    id: "c1",
    name: "researcher",
    input: { worker: "researcher", description: "Find the docs", task: "x" },
  },
};
const w = { parent: "r1", worker: "researcher", task: 1, parent_call: "c1" };

describe("the subagents' dock", () => {
  it("names a task with the agent's words and follows its steps", () => {
    const s = tell([
      handed,
      { ...w, kind: "started" },
      { ...w, kind: "model", model: "gemini-3.5-flash" },
      {
        ...w,
        kind: "tool_start",
        call: { id: "k", name: "read_file", input: { path: "a.md" } },
      },
    ]);
    const t = s.byTask[1];
    expect(t.description).toBe("Find the docs");
    expect(t.state).toBe("running");
    expect(t.step?.name).toBe("read_file");
    expect(t.model).toBe("gemini-3.5-flash");
    expect(shownTasks(s)).toHaveLength(1);
  });

  it("keeps the finished ones while another works, then goes", () => {
    const two = { ...w, task: 2, parent_call: "c2" };
    let s = tell([
      handed,
      { ...w, kind: "started" },
      { ...two, kind: "started" },
      { ...w, kind: "done" },
    ]);
    expect(shownTasks(s).map((t) => t.state)).toEqual(["done", "running"]);
    s = tell([{ ...two, kind: "done" }], s);
    expect(shownTasks(s)).toEqual([]);
  });

  it("tells a stop apart from a failure", () => {
    let s = tell([handed, { ...w, kind: "started" }]);
    s = stopping(s, 1);
    expect(s.byTask[1].state).toBe("stopping");
    s = tell([{ ...w, kind: "failed", error: { message: "x" } }], s);
    expect(s.byTask[1].state).toBe("stopped");
    const f = tell([
      { ...w, kind: "started" },
      { ...w, kind: "failed", error: { code: "PROVIDER", message: "x" } },
    ]);
    expect(f.byTask[1].state).toBe("failed");
  });

  it("a stop that failed can be tried again", () => {
    let s = tell([handed, { ...w, kind: "started" }]);
    s = stopFailed(stopping(s, 1), 1);
    expect(s.byTask[1].state).toBe("running");
  });

  it("a follow-up runs the task again", () => {
    const s = tell([
      handed,
      { ...w, kind: "started" },
      { ...w, kind: "done" },
      { ...w, kind: "started", parent_call: "c9" },
    ]);
    expect(s.byTask[1].state).toBe("running");
    expect(s.byTask[1].description).toBe("Find the docs");
  });

  it("the agent's own events are not a task", () => {
    const s = tell([
      { kind: "tool_start", call: { id: "z", name: "read_file", input: {} } },
      { kind: "done" },
    ]);
    expect(s).toEqual(noTasks);
  });

  it("resets tasks when the chat moves so a new crew does not inherit old task metadata", () => {
    const first = tell([
      handed,
      { ...w, kind: "started" },
      { ...w, kind: "model", model: "old-model" },
      { ...w, kind: "done" },
    ]);
    expect(first.byTask[1].description).toBe("Find the docs");
    expect(first.byTask[1].model).toBe("old-model");
    const moved = tell([{ kind: "moved" }], first);
    expect(moved).toEqual(noTasks);
    const second = tell(
      [{ parent: "r1", worker: "writer", task: 1, kind: "started" }],
      moved,
    );
    expect(second.byTask[1].worker).toBe("writer");
    expect(second.byTask[1].description).toBeUndefined();
    expect(second.byTask[1].model).toBeUndefined();
  });
});

describe("a notice in the chat", () => {
  it("reads a background report without the agent's lines", () => {
    const n = noticeOf(
      '<task-report task="2" worker="explore">\nThis is the report of background task 2, not a message from the user. Use it to go on with your work.\nFound **3** files.\n[worker: 8 model calls, 10 in / 5 out tokens, $0.09; stop: end]\n</task-report>',
    );
    expect(n).toEqual({
      kind: "task",
      task: 2,
      worker: "explore",
      report: "Found **3** files.",
    });
  });
  it("a stopped task has no report to show", () => {
    const n = noticeOf(
      '<task-report task="2" worker="explore">\nThis is the report of background task 2, not a message from the user.\nThe user stopped task 2 (explore) before it finished: do not start it again unless they ask. [DELEGATE_STOPPED]\n</task-report>',
    );
    expect(n).toMatchObject({ kind: "task", stopped: true, report: "" });
  });
  it("tells a check and leaves other text alone", () => {
    expect(
      noticeOf('<check-later id="1" n="1" of="3">\nx\n</check-later>'),
    ).toEqual({ kind: "check" });
    expect(noticeOf('<moved to="Forno Rossi">\nx\n</moved>')).toEqual({
      kind: "moved",
      to: "Forno Rossi",
    });
    expect(noticeOf("<not-moved>\nx\n</not-moved>")).toEqual({
      kind: "moved",
    });
    expect(noticeOf("hello")).toBeUndefined();
  });
});
