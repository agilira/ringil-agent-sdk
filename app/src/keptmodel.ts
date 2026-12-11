// The model last chosen, kept for the next new chat (10/12: each new one
// went back to the list's first). It is kept with the agent it was
// chosen for and the model that agent started with then (its default,
// set in Settings): a new chat of another agent starts with that agent's
// own (an agent is tied to its model), and a default changed since
// applies again (audit 11/12).

// keptModelKey is where it is kept, in the browser's storage.
export const keptModelKey = "ringil.model";

export interface KeptModel {
  model: string;
  agent: string;
  default: string;
}

// keepModel keeps model as the last chosen, for agent starting with
// start; written only once the choice has held (a refused PATCH keeps
// none, audit 11/12).
export function keepModel(model: string, agent: string, start: string) {
  const kept: KeptModel = { model, agent, default: start };
  try {
    localStorage.setItem(keptModelKey, JSON.stringify(kept));
  } catch {
    // no storage: the next new chat starts from its agent's
  }
}

// keptModel is the model a new chat of agent, starting with start,
// starts from: the last chosen when it was chosen for that agent and its
// start has not changed since, else "" (the agent's own). One no longer
// offered is left to the list (answering).
export function keptModel(agent: string, start: string): string {
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(keptModelKey);
  } catch {
    return "";
  }
  return keptFrom(raw, agent, start);
}

// keptFrom reads raw, as kept, for keptModel; one kept by an older app
// (the model alone) is none.
export function keptFrom(
  raw: string | null,
  agent: string,
  start: string,
): string {
  if (!raw) return "";
  try {
    const k = JSON.parse(raw) as Partial<KeptModel> | null;
    if (
      !k ||
      typeof k.model !== "string" ||
      k.agent !== agent ||
      k.default !== start
    )
      return "";
    return k.model;
  } catch {
    return "";
  }
}

// preferredModel is the model a chat asks for ("" its agent's start, the
// list's first): the one chosen in it, else in a new chat the last kept
// (kept()); a conversation going on is its own, never the kept one, even
// before its line has come (its model, then, is the server's).
export function preferredModel(
  conversation: string,
  chosen: string,
  kept: () => string,
): string {
  if (chosen) return chosen;
  return conversation ? "" : kept();
}

// keptOnceSaved keeps a choice (keep) once saved holds: a new chat's
// (none to save) at once, a conversation's once its PATCH succeeds; a
// refused one keeps nothing, and the refusal goes on.
export function keptOnceSaved(
  saved: Promise<unknown> | undefined,
  keep: () => void,
): Promise<void> {
  return (saved ?? Promise.resolve()).then(keep);
}

// The thinking level last chosen is kept as the model is (live test
// 11/12: a new chat went back to Auto): with the agent it was chosen for
// and that agent's own level then. A model that takes no thinking is
// sent it and ignores it, as it does the agent's.

// keptThinkingKey is where it is kept, in the browser's storage.
export const keptThinkingKey = "ringil.thinking";

interface KeptThinking {
  thinking: string;
  agent: string;
  default: string;
}

// keepThinking keeps level ("" the agent's) as the last chosen, for
// agent whose own level is start.
export function keepThinking(level: string, agent: string, start: string) {
  const kept: KeptThinking = { thinking: level, agent, default: start };
  try {
    localStorage.setItem(keptThinkingKey, JSON.stringify(kept));
  } catch {
    // no storage: the next new chat starts from its agent's
  }
}

// keptThinking is the level a new chat of agent, whose own level is
// start, starts from: the last chosen for it while start holds, else ""
// (the agent's).
export function keptThinking(agent: string, start: string): string {
  try {
    const k = JSON.parse(
      localStorage.getItem(keptThinkingKey) ?? "null",
    ) as Partial<KeptThinking> | null;
    if (
      !k ||
      typeof k.thinking !== "string" ||
      k.agent !== agent ||
      k.default !== start
    )
      return "";
    return k.thinking;
  } catch {
    return "";
  }
}
