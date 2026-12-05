import { describe, expect, it } from "vitest";
import { summary, stepWords, listDone } from "../src/Turns";
import { latestTodos, openTodos, todosOf } from "../src/Todos";
import type { Step } from "../src/Turns";
import it_ from "../src/locales/it.json";

const t = (k: string) => (it_ as Record<string, string>)[k] ?? k;
const write = (id: string, statuses: string[], isError = false) => ({
  kind: "call" as const,
  call: {
    id,
    name: "todo_write",
    input: {
      todos: statuses.map((status, i) => ({
        content: `Step ${i + 1}`,
        status,
        active_form: `Doing step ${i + 1}`,
      })),
    },
  },
  result: { content: "ok", is_error: isError },
});

describe("todos", () => {
  it("reads the list a write made, and nothing from another call", () => {
    expect(todosOf(write("1", ["completed", "in_progress"]).call)).toEqual([
      { content: "Step 1", status: "completed", active_form: "Doing step 1" },
      { content: "Step 2", status: "in_progress", active_form: "Doing step 2" },
    ]);
    expect(todosOf({ id: "2", name: "read_file", input: {} })).toBeUndefined();
    expect(
      todosOf({ id: "3", name: "todo_write", input: { todos: "x" } }),
    ).toBeUndefined();
  });
  it("drops an item without content and reads an odd status as to do", () => {
    const items = todosOf({
      id: "1",
      name: "todo_write",
      input: { todos: [{ content: " " }, { content: "A", status: "odd" }] },
    });
    expect(items).toEqual([{ content: "A", status: "pending" }]);
  });
  it("keeps the last list written, not a refused one", () => {
    const steps = [
      write("1", ["in_progress", "pending"]),
      write("2", ["completed", "in_progress"]),
      write("3", ["in_progress", "in_progress"], true),
    ];
    expect(latestTodos(steps)?.map((i) => i.status)).toEqual([
      "completed",
      "in_progress",
    ]);
  });
  it("is over the box while something is to do, gone when all is done", () => {
    const turn = (steps: Step[]) => ({ steps, calls: [] });
    const open = [turn([write("1", ["completed", "pending"])])];
    expect(openTodos(open, false)).toBeDefined();
    expect(
      openTodos([turn([write("1", ["completed", "completed"])])], false),
    ).toBeUndefined();
    expect(openTodos([], false)).toBeUndefined();
    // "go on" after a stop: the list of the turn before, while it runs
    const next = [...open, turn([])];
    expect(openTodos(next, true)).toBeDefined();
    expect(openTodos(next, false)).toBeUndefined();
    expect(openTodos([...next, turn([])], true)).toBeUndefined();
  });
  it("counts a write only once the tool took it", () => {
    const going = {
      ...write("2", ["in_progress", "in_progress"]),
      result: undefined,
    };
    expect(
      latestTodos([write("1", ["in_progress", "pending"]), going])?.map(
        (i) => i.status,
      ),
    ).toEqual(["in_progress", "pending"]);
  });
  it("says nothing of an empty list, and a failure after a list is not done", () => {
    expect(summary([write("1", [])], t as never)).toBe("Todo");
    expect(stepWords(write("1", []).call, t as never)).toEqual({
      verb: "Todo",
      object: "",
    });
    const failed = {
      kind: "call" as const,
      call: { id: "r", name: "read_file", input: { path: "a" } },
      result: { content: "no", is_error: true },
    };
    expect(
      summary([write("1", ["completed", "pending"]), failed], t as never),
    ).toBe("Todo 1/2");
    expect(
      summary([write("1", ["in_progress", "in_progress"], true)], t as never),
    ).toBe("Usato uno strumento");
  });
  it("tells the list on its last line of the turn only", () => {
    const read = {
      kind: "call" as const,
      call: { id: "r", name: "read_file", input: { path: "a" } },
    };
    expect(
      summary(
        [write("1", ["in_progress", "pending"]), read],
        t as never,
        false,
      ),
    ).toBe("Letto un file");
  });
  it("is told on the line as how far it is, once and last", () => {
    const steps = [
      write("1", ["in_progress", "pending", "pending"]),
      {
        kind: "call" as const,
        call: { id: "r", name: "read_file", input: { path: "a" } },
      },
      write("2", ["completed", "completed", "completed"]),
    ];
    expect(summary(steps, t as never)).toBe("Letto un file, todo 3/3");
    expect(summary([steps[0]], t as never)).toBe("Todo 0/3");
    expect(listDone(steps)).toBe(true);
    expect(listDone([steps[0]])).toBe(false);
    expect(stepWords(steps[0].call, t as never)).toEqual({
      verb: "Todo",
      object: "0/3",
    });
  });
});
