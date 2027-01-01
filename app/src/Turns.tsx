import { BriefChanged, briefChanged } from "./BriefChanged";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type {
  Call,
  Message,
  ModelSwitch,
  Provider,
  Recalled,
  Sent,
  Search,
} from "./types";
import { SentCard } from "./Attach";
import { dotted } from "./hiddenkeys";
import { useI18n, type Key } from "./i18n";
import { Markdown, siteOf } from "./ui";
import type { Mention } from "./mentions";
import { splitStable, useSmoothText } from "./smooth";
import { latestTodos, listWrite, progress, TodoList, todosOf } from "./Todos";
import {
  ChevronRightIcon,
  CopyIcon,
  CheckIcon,
  ProviderLogo,
  RefreshIcon,
  SpeakerIcon,
  StopIcon,
} from "./icons";

// A step is what the agent did between the question and the answer: a
// tool's call with its answer, or what it said on the way.
export type Step =
  | {
      kind: "call";
      call: Call;
      result?: { content: string; is_error?: boolean };
      running?: boolean;
      worker?: string;
      // found: the pages of a search the model ran by itself; widget:
      // its own rendering, shown under the answer
      found?: WebResult[];
      widget?: string;
      // memories: those recalled with the turn, as they were (a date at
      // the end of one is its own, audit 05/12)
      memories?: Memory[];
    }
  | { kind: "note"; text: string };

// A turn is a question and all that answered it, as the assistants show
// it: the person's bubble, one line of steps, the answer.
export type Turn = {
  user?: Message;
  steps: Step[];
  answer?: string;
  // calls are every call of the turn, for the cards of what it added.
  calls: Call[];
  // by is who answered: the model of its last message, where it runs,
  // and every switch to a reserve on the way.
  by?: By;
  // cost is what its answers cost, in US dollars, as each kept it
  cost?: number;
  // at: when its answer was recorded
  at?: string;
  // compaction: a /compact's turn, the summary it wrote ("" while it is
  // written): a line, no bubble, no answer (15/12); focus, what it was
  // asked to keep
  compaction?: string;
  focus?: string;
};

// By is who answered a turn.
export type By = { model: string; provider?: string; switched: ModelSwitch[] };

// madeUp: a call of a tool that does not exist, refused (agent's
// TOOL_UNKNOWN): nothing was done, so there is no step to tell.
const madeUp = (r?: { content: string; is_error?: boolean }) =>
  !!r?.is_error && r.content.trimEnd().endsWith("[TOOL_UNKNOWN]");

// untold: the start of the workflow that makes a project; what it does has
// rows of its own (two would count two projects).
export const untold = (c: { name: string }) => c.name === "create_project";

// turns groups a conversation's messages: each user message opens one;
// the agent's text before its last call is a step, the text after it
// the answer.
export function turns(messages: Message[]): Turn[] {
  const out: Turn[] = [];
  let turn: Turn | undefined;
  const results = new Map(
    messages.filter((m) => m.result).map((m) => [m.result!.call_id, m.result!]),
  );
  for (const m of messages) {
    if (m.compaction === "asked") {
      turn = {
        steps: [],
        calls: [],
        compaction: "",
        focus: (m.text ?? "").replace(/^\/compact\s*/, "") || undefined,
      };
      out.push(turn);
      continue;
    }
    if (m.compaction === "summary") {
      if (turn) turn.compaction = m.text ?? "";
      else out.push({ steps: [], calls: [], compaction: m.text ?? "" });
      continue;
    }
    if (m.role === "user") {
      turn = { user: m, steps: [], calls: [] };
      const s = recalledStep(m.recalled, `recalled-${m.index ?? out.length}`);
      if (s) turn.steps.push(s);
      out.push(turn);
      continue;
    }
    if (!turn) {
      turn = { steps: [], calls: [] }; // a page that starts mid-turn
      out.push(turn);
    }
    // what a tool paid for itself (an image made) is the turn's too
    if (m.cost) turn.cost = (turn.cost ?? 0) + m.cost;
    if (m.role !== "assistant") continue; // tool results go with their calls
    // the conversation summarized before this answer: a row in its place,
    // kept in the session as the assistants keep it (10/12)
    if (m.summarized) {
      if (turn.answer) turn.steps.push({ kind: "note", text: turn.answer });
      turn.answer = undefined;
      turn.steps.push({
        kind: "call",
        call: {
          id: `compacted-${m.index ?? out.length}`,
          name: compactedStep,
          input: {},
        },
        result: { content: "" },
      });
    }
    if (m.model)
      turn.by = {
        model: m.model,
        provider: m.provider,
        switched: [...(turn.by?.switched ?? []), ...(m.switched ?? [])],
      };
    if (m.searches?.length) {
      // its own searches came before its text
      if (turn.answer) turn.steps.push({ kind: "note", text: turn.answer });
      turn.answer = undefined;
      turn.steps.push(...searchSteps(m.searches, `s${m.index ?? out.length}`));
    }
    if (m.text) {
      // a text seen before is a step: there was more after it
      if (turn.answer) turn.steps.push({ kind: "note", text: turn.answer });
      turn.answer = m.text;
      turn.at = m.at;
    }
    if (m.calls?.length) {
      if (turn.answer) turn.steps.push({ kind: "note", text: turn.answer });
      turn.answer = undefined;
      for (const c of m.calls) {
        const result = results.get(c.id);
        if (madeUp(result)) continue;
        if (untold(c)) continue;
        turn.steps.push({ kind: "call", call: c, result });
        turn.calls.push(c);
      }
    }
  }
  return out;
}

// A segment is a stretch of a turn's steps: what the agent said on the
// way, shown as it said it, or calls one after the other, on one line.
export type Segment =
  { kind: "note"; text: string } | { kind: "calls"; steps: Step[] };

// segments keeps what the agent said in the turn, in its place between its
// calls (02/12: folded into the closed line, it appeared and was gone).
export function segments(steps: Step[]): Segment[] {
  const out: Segment[] = [];
  for (const s of steps) {
    const last = out[out.length - 1];
    if (s.kind === "note") out.push({ kind: "note", text: s.text });
    else if (last?.kind === "calls") last.steps.push(s);
    else out.push({ kind: "calls", steps: [s] });
  }
  return out;
}

// compactedStep names the row of a conversation summarized to fit: no
// tool has this name (theirs are letters, digits, _ and -).
export const compactedStep = "ringil:compacted";
// recalledCall is the row of what was remembered without asking.
export const recalledCall = "ringil:recalled";

// verbs: what a tool did, as a person says it; its object is the input's
// file, command, address or search, and its noun what the closed line
// counts. Any other tool: "Used" and its name.
type Noun =
  | "file"
  | "folder"
  | "command"
  | "search"
  | "web"
  | "page"
  | "fonts"
  | "files_organized"
  | "files_worked"
  | "tools_ready"
  | "images_edited"
  | "image"
  | "memory_saved"
  | "memory_searched"
  | "memory_deleted"
  | "memory_recalled"
  | "memory_file"
  | "plan"
  | "place"
  | "project"
  | "details"
  | "context"
  | "tool";
type Verb = {
  verb: Key;
  summary?: Key;
  noun: Noun;
  object?: string[];
  empty?: string;
  // bare: the verb says it all, an object is extra
  bare?: boolean;
  // within: the start of the object left out (a file's folder)
  within?: RegExp;
};
const verbs: Record<string, Verb> = {
  read_file: { verb: "stepRead", noun: "file", object: ["path"] },
  read_document: { verb: "stepRead", noun: "file", object: ["path"] },
  view_media: { verb: "stepLooked", noun: "file", object: ["path"] },
  try_page: { verb: "stepTried", noun: "page", object: ["path"] },
  pick_fonts: {
    verb: "stepChoseFonts",
    summary: "stepChose",
    noun: "fonts",
    bare: true,
  },
  generate_image: { verb: "stepCreated", noun: "image", object: ["path"] },
  write_file: { verb: "stepCreated", noun: "file", object: ["path"] },
  edit_file: { verb: "stepEdited", noun: "file", object: ["path"] },
  write_sheet: { verb: "stepCreated", noun: "file", object: ["path"] },
  edit_sheet: { verb: "stepEdited", noun: "file", object: ["path"] },
  edit_pdf: { verb: "stepEdited", noun: "file", object: ["path"] },
  edit_images: {
    verb: "stepEditedImages",
    summary: "stepEdited",
    noun: "images_edited",
    bare: true,
  },
  organize_files: {
    verb: "stepOrganizedFiles",
    summary: "stepOrganized",
    noun: "files_organized",
    bare: true,
  },
  run_python: {
    verb: "stepWorkedFiles",
    summary: "stepWorked",
    noun: "files_worked",
    bare: true,
  },
  use_terminal: {
    verb: "stepReadyTools",
    summary: "stepReady",
    noun: "tools_ready",
    bare: true,
  },
  list_directory: {
    verb: "stepListed",
    noun: "folder",
    object: ["path"],
    empty: ".",
  },
  grep: {
    verb: "stepSearched",
    summary: "stepRan",
    noun: "search",
    object: ["pattern", "query"],
  },
  glob: {
    verb: "stepSearched",
    summary: "stepRan",
    noun: "search",
    object: ["pattern"],
  },
  bash: { verb: "stepRan", noun: "command", object: ["command"] },
  add_artifact: { verb: "stepShared", noun: "file", object: ["title", "path"] },
  web_fetch: { verb: "stepRead", noun: "page", object: ["url"] },
  // as Claude says it: "Searched the web" and what (03/12)
  web_search: { verb: "stepSearchedWeb", noun: "web", object: ["query"] },
  // the agent's memory (memory.Tools), as a person says it: "Saved
  // memory", "Searched memory", "Deleted memory" (05/12)
  remember: {
    verb: "stepSavedMemory",
    summary: "stepSaved",
    noun: "memory_saved",
    object: ["content"],
    bare: true,
  },
  // what another assistant remembered, brought over (16/12)
  import_memory: {
    verb: "stepImportedMemory",
    summary: "stepImported",
    noun: "memory_saved",
    bare: true,
  },
  recall: {
    verb: "stepSearchedMemory",
    summary: "stepSearched",
    noun: "memory_searched",
    object: ["query"],
    bare: true,
  },
  forget: {
    verb: "stepDeletedMemory",
    summary: "stepDeleted",
    noun: "memory_deleted",
    bare: true,
  },
  // the conversation shortened to fit the model's context, its old turns
  // summarized (agent.EventCompacted, a row of its own as Cursor shows
  // it, 10/12): not a tool, the host's
  // what it remembered by itself about this turn (recalledStep)
  [recalledCall]: {
    verb: "stepRemembered",
    noun: "memory_recalled",
    object: ["what"],
  },
  [compactedStep]: {
    verb: "stepSummarizedConversation",
    summary: "stepSummarized",
    noun: "context",
    bare: true,
  },
  // plan mode's end (cmd/ringil plan.go): "Presented a plan"
  present_plan: {
    verb: "stepPresentedPlan",
    summary: "stepPresented",
    noun: "plan",
    bare: true,
  },
  // the chat taken to another place (cmd/ringil useapp.go); where it is
  // now is the notice's to say, for it may be refused
  use_app: {
    verb: "stepSearched",
    noun: "place",
    object: ["place"],
  },
  // a project made in the chat (newproject.go)
  start_project: {
    verb: "stepMadeProject",
    summary: "stepCreated",
    noun: "project",
    bare: true,
  },
  // the user's things found, read or written about (details.go)
  details: {
    verb: "stepDetails",
    summary: "stepLooked",
    noun: "details",
    bare: true,
  },
};

const changedDetails: Verb = {
  verb: "stepChangedDetails",
  summary: "stepUpdated",
  noun: "details",
  bare: true,
};
// a fact corrected (remember with the id of the one it replaces), and the
// files of the memory (notes under /memory/): read, written, deleted
const updatedMemory: Verb = {
  verb: "stepUpdatedMemory",
  summary: "stepUpdated",
  noun: "memory_saved",
  object: ["content"],
  bare: true,
};
const memoryFile = (verb: Key, summary: Key): Verb => ({
  verb,
  summary,
  noun: "memory_file",
  object: ["path"],
  within: /^\/*memory\/?/,
  bare: true, // "/memory" itself: its list
});
const memoryFiles: Record<string, Verb> = {
  view: memoryFile("stepReadMemoryFile", "stepRead"),
  create: memoryFile("stepWroteMemoryFile", "stepWrote"),
  str_replace: memoryFile("stepWroteMemoryFile", "stepWrote"),
  insert: memoryFile("stepWroteMemoryFile", "stepWrote"),
  rename: memoryFile("stepWroteMemoryFile", "stepWrote"),
  delete: memoryFile("stepDeletedMemoryFile", "stepDeleted"),
};

// verbOf is how a call is told: by its tool, and for the memory's own
// calls by what they did.
function verbOf(call: Call): Verb | undefined {
  const input = (call.input ?? {}) as Record<string, unknown>;
  if (call.name === "remember" && typeof input.id === "string" && input.id)
    return updatedMemory;
  // the notes tool takes "memory/x.md" and "/memory" too (audit 05/12)
  if (
    call.name === "notes" &&
    typeof input.path === "string" &&
    /^\/*memory(\/|$)/.test(input.path) &&
    typeof input.command === "string"
  )
    return memoryFiles[input.command];
  if (call.name === "details" && input.set) return changedDetails;
  return verbs[call.name];
}

// Memory is a remembered fact as recall lists it (memory.Tools format).
export type Memory = {
  id: string;
  content: string;
  // ofProject: said in the project the chat is on
  ofProject?: boolean;
};

// a line of recall's answer: "[id] content (2026-12-05)"
const memoryLine = /^\[([A-Za-z0-9_-]{1,64})\] (.*) \(\d{4}-\d{2}-\d{2}\)$/gm;

// recalledStep is the memories recalled with a turn, before the model
// saw it, as a row that says which (05/12: in a new conversation it knew
// things and nothing said why; 28/12: "Searched memory" did not say what
// for). What is about the person comes with every chat, and is not told.
export function recalledStep(
  recalled: Recalled[] | undefined,
  id: string,
): (Step & { kind: "call" }) | undefined {
  const about = (recalled ?? []).filter((r) => !r.always);
  if (!about.length) return undefined;
  return {
    kind: "call",
    call: { id, name: recalledCall, input: { what: about[0].text } },
    result: { content: "" },
    memories: about.map((r) => ({
      id: r.id,
      content: r.text,
      ofProject: Boolean(r.project),
    })),
  };
}

// memories are the facts a recall found, read from its answer.
export function memories(content: string): Memory[] {
  return [...content.matchAll(memoryLine)].map((m) => ({
    id: m[1],
    content: m[2],
  }));
}

// remembered is what each memory the steps saw says, by its id: what a
// recall found and what a remember stored ("Remembered as id."), so a
// forget says which fact it deleted, not its id.
export function remembered(steps: Step[]): Map<string, string> {
  const out = new Map<string, string>();
  for (const s of steps) {
    if (s.kind !== "call" || !s.result || s.result.is_error) continue;
    if (s.call.name === "recall" || s.call.name === recalledCall)
      for (const m of s.memories ?? memories(s.result.content))
        out.set(m.id, m.content);
    const saved = /^Remembered as ([A-Za-z0-9_-]{1,64})\.$/.exec(
      s.result.content,
    );
    const content = (s.call.input as { content?: unknown } | undefined)
      ?.content;
    if (s.call.name === "remember" && saved && typeof content === "string")
      out.set(saved[1], content);
  }
  return out;
}

// WebResult is a page a web search found.
export type WebResult = { title: string; url: string; site?: string };

// searchSteps are the searches a model ran by itself, as steps of
// web_search with their pages: shown as the host's searches are.
export function searchSteps(searches: Search[], id: string): Step[] {
  return searches.map((s, i) => ({
    kind: "call",
    call: { id: `${id}-${i}`, name: "web_search", input: { query: s.query } },
    result: { content: "" },
    // a link only to the web: what a provider sends is not trusted
    found: (s.found ?? [])
      .filter((f) => /^https?:\/\//i.test(f.url))
      .map((f) => ({ title: f.title ?? "", url: f.url, site: f.site })),
    widget: s.widget,
  }));
}

// widgetsOf are the renderings of the turn's searches that their provider
// wants shown with the answer, each once.
export function widgetsOf(steps: Step[]): string[] {
  return [
    ...new Set(
      steps.flatMap((s) => (s.kind === "call" && s.widget ? [s.widget] : [])),
    ),
  ];
}

// SearchSuggestions is a search's own rendering, as its provider sends it
// (Google's terms: shown as it is, with the answer, as wide): in a frame
// where nothing runs, its links opening a new tab.
export function SearchSuggestions({ html }: { html: string }) {
  const { t } = useI18n();
  const [height, setHeight] = useState(56);
  const frame = useRef<HTMLIFrameElement>(null);
  // measured when it loads and when its width changes: chips that wrap
  // are not cut (audit 03/12)
  const measure = () => {
    const doc = frame.current?.contentDocument;
    if (doc) setHeight(Math.min(doc.documentElement.scrollHeight, 400));
  };
  useEffect(() => {
    const el = frame.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return (
    <iframe
      ref={frame}
      className="search-suggestions"
      title={t("searchSuggestions")}
      sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
      // a thin scrollbar on Google's row of chips, which hides its own:
      // without, the chips past the edge look cut off (03/12)
      srcDoc={`<!doctype html><meta charset="utf-8"><base target="_blank"><style>body{margin:0}</style>${html}<style>.carousel{scrollbar-width:thin!important;padding-bottom:4px}</style>`}
      style={{ height }}
      onLoad={measure}
    />
  );
}

// a result of web_search's block (tools/websearch Render): its number and
// title, then its address on the next line
const resultLine = /^\d+\. (.*)\n {3}(https?:\/\/\S+)$/gm;

// webResults are the pages a web search found, read from its answer.
export function webResults(content: string): WebResult[] {
  return [...content.matchAll(resultLine)].map((m) => ({
    title: m[1],
    url: m[2],
  }));
}

// sourcesOf are the addresses the turn's web searches found: the answer
// shows a link to one as a source.
export function sourcesOf(steps: Step[]): string[] {
  return steps.flatMap((s) =>
    s.kind === "call" &&
    s.call.name === "web_search" &&
    s.result &&
    !s.result.is_error
      ? (s.found ?? webResults(s.result.content)).map((r) => r.url)
      : [],
  );
}

export { siteOf };

// stepWords are a call's verb and object.
export function stepWords(
  call: Call,
  t: (k: Key) => string,
  // known: what each memory says, for forget (remembered)
  known?: Map<string, string>,
): { verb: string; object: string } {
  // the task list: how far it is, "Todo 3/5"
  const todos = todosOf(call);
  if (todos) {
    const p = progress(todos);
    return { verb: t("todoTitle"), object: p.all ? `${p.done}/${p.all}` : "" };
  }
  const v = verbOf(call);
  const input = (call.input ?? {}) as Record<string, unknown>;
  const found =
    (call.name === "forget" && typeof input.id === "string"
      ? known?.get(input.id)
      : undefined) ??
    v?.object
      ?.map((k) => input[k])
      .find((x): x is string => typeof x === "string" && x !== "") ??
    v?.empty;
  const object = v?.within && found ? found.replace(v.within, "") : found;
  if (v?.bare && !object) return { verb: t(v.verb), object: "" };
  if (!v || !object) return { verb: t("stepUsed"), object: call.name };
  // a long command or path: its start, on one line
  const line = dotted(object).split("\n")[0];
  return {
    verb: t(v.verb),
    object: line.length > 80 ? line.slice(0, 79) + "…" : line,
  };
}

// summary is the closed line, as a person says it: "Created a file,
// shared a file", each verb with how many of what, in the order done.
const told = 2;
export function summary(
  steps: Step[],
  t: (k: Key) => string,
  // tellList: the task list is told here (a turn tells it on the line
  // of its last write only, audit 05/12)
  tellList = true,
) {
  const counts = new Map<string, { verb: string; noun: Noun; n: number }>();
  // the task list is told once, last, as it stands: "Todo 5/5" (each
  // write of it is the same list, not one more thing done)
  const all = steps.filter((s) => s.kind === "call");
  const list = latestTodos(all);
  const todo = list?.length ? progress(list) : undefined;
  const done = all.filter(
    (s) =>
      s.kind === "call" &&
      !todosOf(s.call) &&
      !s.running &&
      !s.result?.is_error,
  );
  // what failed did not happen: counted only when nothing else did (a
  // list kept is something done)
  // (a list written, even emptied, is not a failure to tell)
  const kept = listWrite(all);
  const failed = all.filter(
    (s) => s.kind !== "call" || !todosOf(s.call) || s.result?.is_error,
  );
  for (const s of done.length || kept ? done : failed) {
    if (s.kind !== "call") continue;
    const v = verbOf(s.call);
    const verb = t(v?.summary ?? v?.verb ?? "stepUsed");
    const noun = v?.noun ?? "tool";
    const key = verb + noun;
    const c = counts.get(key) ?? { verb, noun, n: 0 };
    c.n += (s.call.name === recalledCall && s.memories?.length) || 1;
    counts.set(key, c);
  }
  const listPart = todo
    ? `${t("todoTitle")} ${todo.done}/${todo.all}`
    : undefined;
  if (!counts.size)
    return listPart ?? (kept ? t("todoTitle") : t("stepThought"));
  const todoPart = tellList ? listPart : undefined;
  // one thing remembered alone says it
  const only = done[0];
  if (
    done.length === 1 &&
    !todoPart &&
    only.kind === "call" &&
    only.call.name === recalledCall &&
    only.memories?.length === 1
  ) {
    const w = stepWords(only.call, t);
    return `${w.verb}: ${w.object}`;
  }
  // searches alone say the first thing searched, as Claude does; the
  // others, how many (each has its row when open)
  const first = done[0];
  if (
    first?.kind === "call" &&
    done.every((s) => s.kind === "call" && verbOf(s.call)?.noun === "web")
  ) {
    const w = stepWords(first.call, t);
    // "+2": the same in every language (03/12)
    const more = done.length > 1 ? ` +${done.length - 1}` : "";
    const searched = `${w.verb} ${w.object}${more}`;
    return todoPart ? `${searched}, ${todoPart.toLowerCase()}` : searched;
  }
  const parts = [...counts.values()].map((c, i) => {
    const verb = i === 0 ? c.verb : c.verb.toLowerCase();
    const what =
      c.n === 1
        ? t(`noun_${c.noun}_1` as Key)
        : t(`noun_${c.noun}_n` as Key).replace("{n}", String(c.n));
    return `${verb} ${what}`.trim();
  });
  // two say what it was; the others, how many (28/12: nine did not read
  // as anything). All are in the box when open.
  const said =
    parts.slice(0, told).join(", ") +
    (parts.length > told ? ` +${parts.length - told}` : "");
  return todoPart ? `${said}, ${todoPart.toLowerCase()}` : said;
}

// listDone: the steps' task list as it stands is all done (its line gets
// the check)
export function listDone(steps: Step[]): boolean {
  const list = latestTodos(steps);
  if (!list?.length) return false;
  const p = progress(list);
  return p.done === p.all;
}

// StepsLine is the turn's steps on one grey line with a small chevron;
// open, a box with a row for each. What is being done now is not here but
// in the last line of the answer (Working).
export function StepsLine({
  steps,
  running,
  listID,
}: {
  steps: Step[];
  running: boolean;
  // listID: the turn's last write of its task list, which tells it; a
  // line without it does not (one turn, one "Todo")
  listID?: string;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const known = remembered(steps);
  // the list is shown once, under its last write: the earlier ones say
  // only how far it was
  const lastListID = listWrite(steps)?.call.id;
  const tells =
    !listID || steps.some((s) => s.kind === "call" && s.call.id === listID);
  // nothing done yet: nothing to tell
  if (running && steps.every((s) => s.kind !== "call" || s.running))
    return null;
  return (
    <div className="steps">
      <button
        type="button"
        className="steps-line"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <span className="steps-label">{summary(steps, t, tells)}</span>
        {!running && tells && listDone(steps) && (
          <span className="todo-check" aria-hidden="true">
            <CheckIcon size={14} />
          </span>
        )}
        <ChevronRightIcon size={12} />
      </button>
      {open && (
        <ol className="steps-box">
          {steps.map((s, i) =>
            // the list's earlier writes are the same list: only its last
            // has a row, with the list under it
            s.kind === "call" &&
            todosOf(s.call) &&
            !s.result?.is_error &&
            s.call.id !== lastListID ? null : s.kind === "note" ? (
              <li key={i} className="step-note">
                {dotted(s.text)}
              </li>
            ) : (
              <StepRow
                key={s.call.id}
                step={s}
                known={known}
                list={tells && s.call.id === lastListID}
              />
            ),
          )}
        </ol>
      )}
    </div>
  );
}

// StepRow is one call on one line, as a person says it: its verb grey,
// its object (the file, the command) dark; an error said so.
function StepRow({
  step,
  known,
  list = false,
}: {
  step: Extract<Step, { kind: "call" }>;
  known?: Map<string, string>;
  // list: the task list it wrote goes under it
  list?: boolean;
}) {
  const { t } = useI18n();
  const w = stepWords(step.call, t, known);
  const brief = briefChanged(step);
  const todos = step.result?.is_error ? undefined : todosOf(step.call);
  return (
    <li className={"step" + (step.result?.is_error ? " failed" : "")}>
      {step.worker && <span className="step-verb">{step.worker} · </span>}
      <span className="step-verb">{w.verb}</span>{" "}
      {/* what was remembered is listed below, whole */}
      {step.call.name !== recalledCall && (
        <span className="step-object">{w.object}</span>
      )}
      {step.running && <span className="step-verb"> …</span>}
      {step.result?.is_error && (
        <span className="step-verb"> · {t("stepFailed")}</span>
      )}
      {step.call.name === "web_search" &&
        step.result &&
        !step.result.is_error && (
          <WebResults results={step.found ?? webResults(step.result.content)} />
        )}
      {todos && listDone([step]) && (
        <span className="todo-check" aria-hidden="true">
          <CheckIcon size={14} />
        </span>
      )}
      {list && todos && todos.length > 0 && <TodoList items={todos} />}
      {(step.call.name === "recall" || step.call.name === recalledCall) &&
        step.result &&
        !step.result.is_error && (
          <Memories found={step.memories ?? memories(step.result.content)} />
        )}
      {brief && <BriefChanged brief={brief} />}
    </li>
  );
}

// Memories are the facts a recall found, under its row, each on a line.
function Memories({ found }: { found: Memory[] }) {
  const { t } = useI18n();
  if (!found.length) return null;
  return (
    <ul className="step-memories">
      {found.map((m) => (
        <li key={m.id}>
          {m.content}
          {m.ofProject && (
            <span className="step-verb"> · {t("memoryOfProject")}</span>
          )}
        </li>
      ))}
    </ul>
  );
}

// WebResults are the pages a search found, under its row: the site, then
// the title, each opening the page.
function WebResults({ results }: { results: WebResult[] }) {
  if (!results.length) return null;
  return (
    <ul className="step-sources">
      {results.map((r, i) => (
        <li key={i}>
          <a href={r.url} target="_blank" rel="noreferrer" title={r.url}>
            <span className="step-site">{r.site || siteOf(r.url)}</span>
            <span className="sr-only">: </span>
            <span className="step-title">{r.title}</span>
          </a>
        </li>
      ))}
    </ul>
  );
}

// Wait is whom the run waits for and for how many seconds.
export type Wait = { who: string; secs: number };

// WaitText shows a wait: the seconds are for the eyes only, so a screen
// reader says "Working" once, not each second.
function WaitText({ wait }: { wait: Wait }) {
  return (
    <>
      {wait.who}
      <span aria-hidden="true"> · {wait.secs} s</span>
    </>
  );
}

// Thinking is a line that says what is being waited for (a picture
// converting, 15/12); an agent at work has its own (Working).
export function Thinking({ wait, label }: { wait?: Wait; label: string }) {
  return (
    <div className="steps" role="status">
      <span className="steps-line thinking">
        <span className="dots" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        <span className="steps-label">
          {wait ? <WaitText wait={wait} /> : label}
        </span>
      </span>
    </div>
  );
}

// UserBubble is the person's message, right, in a grey bubble; copy under
// it on hover.
export function UserBubble({
  text,
  who,
  files,
  mentions,
  onAgain,
}: {
  text: string;
  // mentions: what it named with @, pills in its text (15/12)
  mentions?: Mention[];
  // who says it, for screen readers (the eye sees the bubble)
  who: string;
  // files: the images (and documents) sent with it, above the bubble
  files?: ReactNode;
  // onAgain sends it once more: the last message, its run over
  onAgain?: () => void;
}) {
  const { t } = useI18n();
  text = dotted(text);
  return (
    <div className="user-turn">
      {!text && files && <p className="sr-only">{who}</p>}
      {files}
      {(text || !files) && (
        <div className="bubble">
          <p className="sr-only">{who}</p>
          <Markdown text={text} mentions={mentions} />
        </div>
      )}
      {(text || onAgain) && (
        <div className="turn-actions">
          {onAgain && (
            <button
              type="button"
              className="action"
              aria-label={t("sendAgain")}
              title={t("sendAgain")}
              onClick={onAgain}
            >
              <RefreshIcon size={14} />
            </button>
          )}
          {text && <CopyAction text={text} />}
        </div>
      )}
    </div>
  );
}

// SentFiles are the files sent with a message (as the references: above
// its bubble, at the right): an image as itself, the rest as cards. from is where the server gives them back (its index
// added), "" for a message not stored yet (its images have their own url).
// onShow shows a PDF or an Office file in the panel beside.
export function SentFiles({
  files,
  from,
  onShow,
}: {
  files: Sent[];
  from: string;
  onShow?: (from: string) => Promise<void>;
}) {
  const { t } = useI18n();
  return (
    <div className="sent-files">
      {files.map((f, i) => {
        const at = from ? from + i : "";
        const url = f.type !== "link" && f.url ? f.url : at;
        if (f.mime?.startsWith("image/") && f.type !== "file" && url)
          return (
            <a key={i} href={url} target="_blank" rel="noreferrer">
              <img
                className="sent-image"
                src={url}
                alt={t("imageSent")}
                // the conversation busy for a moment (a run ending): once more
                onError={(e) => {
                  const img = e.currentTarget;
                  if (img.dataset.retried || url.startsWith("blob:")) return;
                  img.dataset.retried = "1";
                  setTimeout(() => (img.src = url + "?again"), 1000);
                }}
              />
            </a>
          );
        return <SentCard key={i} a={f} from={at} onShow={onShow} />;
      })}
    </div>
  );
}

// Answer is the agent's answer, no bubble, and its actions under it.
export function Answer({
  text,
  who,
  live,
  onSpeak,
  reading,
  extra,
  sources,
  suggestions,
}: {
  text: string;
  // who answers, for screen readers
  who: string;
  // live: still being written; copied or read aloud once it is whole
  live: boolean;
  onSpeak?: () => void;
  // reading: the answer is being read aloud, waiting for the voice or
  // playing; its button then stops it
  reading?: "waiting" | "playing";
  extra?: ReactNode;
  // sources: the addresses the turn's web searches found, one a line
  sources?: string;
  // suggestions: the searches' own renderings, under the answer
  suggestions?: string[];
}) {
  const { t } = useI18n();
  text = dotted(text);
  return (
    <div className="answer">
      <p className="sr-only">{who}</p>
      {live ? (
        <LiveMarkdown text={text} sources={sources} />
      ) : (
        <Markdown text={text} sources={sources} />
      )}
      {suggestions?.map((html) => (
        <SearchSuggestions key={html} html={html} />
      ))}
      <div className="turn-actions answer-actions">
        {!live && <CopyAction text={text} />}
        {!live && onSpeak && (
          <button
            type="button"
            className={"action" + (reading === "waiting" ? " waiting" : "")}
            aria-label={reading ? t("stop") : t("read")}
            data-tip={reading ? t("stop") : t("read")}
            aria-pressed={!!reading}
            onClick={onSpeak}
          >
            {reading ? <StopIcon size={14} /> : <SpeakerIcon size={14} />}
          </button>
        )}
        {extra}
      </div>
    </div>
  );
}

// ago says how long ago at was, as people say it: just now, minutes,
// hours today, then by the calendar (yesterday, 3 days ago, last week,
// 2 months ago, last year), in the app's language.
export function ago(at: Date, now: Date, language: string, justNow: string) {
  const s = Math.round((now.getTime() - at.getTime()) / 1000);
  const rtf = new Intl.RelativeTimeFormat(language, { numeric: "auto" });
  const day = (d: Date) =>
    new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(now) - day(at)) / 86_400_000);
  if (s < 60) return justNow;
  if (s < 3600) return rtf.format(-Math.floor(s / 60), "minute");
  if (days === 0) return rtf.format(-Math.floor(s / 3600), "hour");
  if (days < 7) return rtf.format(-days, "day");
  if (days < 30) return rtf.format(-Math.floor(days / 7), "week");
  if (days < 365)
    return rtf.format(-Math.min(11, Math.floor(days / 30)), "month");
  return rtf.format(-Math.floor(days / 365), "year");
}

// shortDate is a file's date as Drive says it (14/12, Antonio): the hour
// today, the day and month this year, with the year before it.
export function shortDate(at: Date, now: Date, language: string) {
  if (at.toDateString() === now.toDateString())
    return at.toLocaleTimeString(language, {
      hour: "2-digit",
      minute: "2-digit",
    });
  return at.toLocaleDateString(language, {
    day: "numeric",
    month: "short",
    year: at.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
}

// minute is one clock for every Ago on the page, read each minute.
const minute = {
  now: new Date(),
  seen: new Set<() => void>(),
  timer: 0 as ReturnType<typeof setInterval> | 0,
};
function useMinute() {
  // a clock not going may be hours old: then now
  const [now, setNow] = useState(() =>
    minute.timer ? minute.now : new Date(),
  );
  useEffect(() => {
    const tick = () => setNow(minute.now);
    minute.seen.add(tick);
    if (!minute.timer) {
      minute.now = new Date(); // a clock started again: from now
      minute.timer = setInterval(() => {
        minute.now = new Date();
        minute.seen.forEach((f) => f());
      }, 60_000);
    }
    tick();
    return () => {
      minute.seen.delete(tick);
      if (minute.seen.size === 0 && minute.timer) {
        clearInterval(minute.timer);
        minute.timer = 0;
      }
    };
  }, []);
  return now;
}

// Dated is a file's date, short (shortDate), its whole date and time
// for screen readers.
export function Dated({ at }: { at?: string }) {
  const { language } = useI18n();
  const now = useMinute();
  if (!at) return null;
  const when = new Date(at);
  if (Number.isNaN(when.getTime())) return null;
  return (
    <time dateTime={at} aria-label={when.toLocaleString(language)}>
      {shortDate(when, now, language)}
    </time>
  );
}

// Ago is when an answer was written, under it: "3 hours ago", the exact
// time on hover (07/12); read again each minute, on one clock.
export function Ago({ at }: { at?: string }) {
  const { language, t } = useI18n();
  const now = useMinute();
  if (!at) return null;
  const when = new Date(at);
  if (Number.isNaN(when.getTime())) return null;
  return (
    <time
      className="answer-ago"
      dateTime={at}
      title={when.toLocaleString(language)}
    >
      {ago(when > now ? now : when, now, language, t("justNow"))}
    </time>
  );
}

// AnsweredBy is who answered, under the answer: the provider's logo and
// the model. A reserve that stood in is in the server's log.
export function AnsweredBy({ by, listed }: { by: By; listed?: Provider }) {
  // the logo of a provider listed is a native's own; one no longer
  // listed keeps the logo of its name (the answer is still its)
  const logo = listed ? (listed.native ? listed.name : undefined) : by.provider;
  return (
    <span className="answered-by">
      <ProviderLogo name={logo} model={by.model} size={14} />
      <span>{by.model}</span>
    </span>
  );
}

// LiveMarkdown is an answer being written: its finished blocks, made
// once, then the block still growing.
// It alone renders at each frame of the reveal. The code still being
// written is shown plain, coloured once its block is finished.
function LiveMarkdown({ text, sources }: { text: string; sources?: string }) {
  const shown = useSmoothText(text);
  const { head, tail, open } = splitStable(shown);
  return (
    <>
      {head && <Markdown text={head} sources={sources} />}
      <Markdown text={tail} plain={open} sources={sources} />
    </>
  );
}

// CopyAction copies text, and says so for a moment.
function CopyAction({ text }: { text: string }) {
  const { t } = useI18n();
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="action"
      aria-label={t(done ? "copied" : "copy")}
      title={t(done ? "copied" : "copy")}
      onClick={
        () =>
          navigator.clipboard
            .writeText(text)
            .then(() => {
              setDone(true);
              setTimeout(() => setDone(false), 1500);
            })
            .catch(() => {}) // no clipboard (not a secure page): nothing to say
      }
    >
      {done ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
    </button>
  );
}
