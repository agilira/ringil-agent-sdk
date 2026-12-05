import { useEffect, useRef, useState } from "react";
import type { Call } from "./types";
import type { Step, Turn } from "./Turns";
import { useI18n } from "./i18n";
import {
  ChevronDownIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CircleIcon,
  LoaderIcon,
} from "./icons";

// The agent's task list (todo.Tool): it writes the whole list each time,
// one item in progress; the last list written is the one that counts.
export const todoTool = "todo_write";

export type TodoItem = {
  content: string;
  status: "pending" | "in_progress" | "completed";
  active_form?: string;
};

// todosOf is the list a todo_write call wrote, or undefined for another
// call or an input that is not a list.
export function todosOf(call: Call): TodoItem[] | undefined {
  if (call.name !== todoTool) return undefined;
  const list = (call.input as { todos?: unknown } | undefined)?.todos;
  if (!Array.isArray(list)) return undefined;
  return list.flatMap((x): TodoItem[] => {
    const it = x as Partial<TodoItem> | null;
    if (!it || typeof it.content !== "string" || !it.content.trim()) return [];
    const status =
      it.status === "in_progress" || it.status === "completed"
        ? it.status
        : "pending";
    return [
      {
        content: it.content,
        status,
        active_form:
          typeof it.active_form === "string" && it.active_form.trim()
            ? it.active_form
            : undefined,
      },
    ];
  });
}

// progress is "3/5": the items done and all of them.
export function progress(items: TodoItem[]): { done: number; all: number } {
  return {
    done: items.filter((i) => i.status === "completed").length,
    all: items.length,
  };
}

// listWrite is the steps' last todo_write the tool took, as todo.Current
// reads it: answered, not refused (one going on may still be refused).
export function listWrite(
  steps: Step[],
): Extract<Step, { kind: "call" }> | undefined {
  for (let i = steps.length - 1; i >= 0; i--) {
    const s = steps[i];
    if (s.kind !== "call" || !s.result || s.result.is_error) continue;
    if (todosOf(s.call)) return s;
  }
  return undefined;
}

// latestTodos is the list the steps' last todo_write wrote.
export function latestTodos(steps: Step[]): TodoItem[] | undefined {
  const s = listWrite(steps);
  return s ? todosOf(s.call) : undefined;
}

// openTodos is the list the panel over the box shows, while something in
// it is still to do (all done, the line in the chat says so and it goes):
// the conversation's last list, as the agent keeps it, if written in the
// last turn, or in the one before while the run goes on (a "go on" after
// a stop, audit 05/12); older, it is a list the talk has left.
export function openTodos(
  turns: Turn[],
  active: boolean,
): TodoItem[] | undefined {
  for (let i = turns.length - 1; i >= 0; i--) {
    const items = latestTodos(turns[i].steps);
    if (!items) continue;
    const recent = i === turns.length - 1 || (active && i === turns.length - 2);
    return recent && items.some((x) => x.status !== "completed")
      ? items
      : undefined;
  }
  return undefined;
}

// TodoList is the items, one a line: the circle of each, the one going on
// in its present form, the done ones grey and struck through.
export function TodoList({
  items,
  live = false,
}: {
  items: TodoItem[];
  // live: the run goes, so the item in progress turns
  live?: boolean;
}) {
  const { t } = useI18n();
  return (
    <ul className="todo-list">
      {items.map((it, i) => (
        <li key={i} className={"todo-item " + it.status}>
          <span className="todo-mark">
            {it.status === "completed" ? (
              <CircleCheckIcon size={16} />
            ) : it.status === "in_progress" ? (
              live ? (
                <LoaderIcon size={16} />
              ) : (
                <CircleDotIcon size={16} />
              )
            ) : (
              <CircleIcon size={16} />
            )}
          </span>
          <span className="todo-text">
            {it.status === "in_progress"
              ? (it.active_form ?? it.content)
              : it.content}
          </span>
          {it.status !== "pending" && (
            <span className="sr-only">
              {" "}
              ({t(it.status === "completed" ? "todoDone" : "todoGoing")})
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

// TodoPanel is the list fixed over the box to write in, as the agents'
// apps keep it: a header with how far it is, the items under it; closed,
// the header says the item going on.
export function TodoPanel({
  items,
  live,
}: {
  items: TodoItem[];
  live: boolean;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(true);
  const list = useRef<HTMLDivElement>(null);
  const { done, all } = progress(items);
  const going = items.find((i) => i.status === "in_progress");
  const goingIndex = going ? items.indexOf(going) : -1;
  // the item going on stays in sight in a long list
  useEffect(() => {
    if (!open || goingIndex < 0) return;
    const el = list.current?.querySelectorAll(".todo-item")[goingIndex];
    if (el instanceof HTMLElement && list.current) {
      const box = list.current;
      if (
        el.offsetTop < box.scrollTop ||
        el.offsetTop + el.offsetHeight > box.scrollTop + box.clientHeight
      )
        box.scrollTop = el.offsetTop - box.clientHeight / 2;
    }
  }, [open, goingIndex]);
  return (
    <section className="todo-panel" aria-label={t("todoTitle")}>
      <button
        type="button"
        className="todo-head"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="todo-title">{t("todoTitle")}</span>
        <span className="todo-count">
          {done}/{all}
        </span>
        {!open && going && (
          <span className="todo-now">{going.active_form ?? going.content}</span>
        )}
        <ChevronDownIcon size={14} />
      </button>
      {open && (
        <div className="todo-body" ref={list}>
          <TodoList items={items} live={live} />
        </div>
      )}
    </section>
  );
}
