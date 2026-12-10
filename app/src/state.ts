import type { Approval, RunEvent, Card } from "./types";
export function approvalsAfter(current: Approval[], event: RunEvent) {
  if (event.kind === "approval" && event.approval)
    return [
      ...current.filter((a) => a.id !== event.approval!.id),
      event.approval,
    ];
  if (event.kind === "approval_decided")
    return current.filter((a) => a.id !== event.decision?.id);
  if (event.kind === "run_end") return [];
  return current;
}
export function boardMove(
  cards: Card[],
  id: string,
  column: string,
  index: number,
): Card[] {
  const card = cards.find((c) => c.id === id);
  if (!card) throw new Error("Unknown card");
  const rest = cards.filter((c) => c.id !== id);
  const target = rest.filter((c) => c.column === column);
  const position = index < 0 ? target.length : Math.min(index, target.length);
  target.splice(position, 0, { ...card, column });
  return [...rest.filter((c) => c.column !== column), ...target];
}

export function decisionBody(
  approval: Approval,
  allow: boolean,
  remember?: "session" | "always",
  message?: string,
) {
  if (
    remember &&
    (!allow ||
      !approval.rule ||
      (remember === "session" && approval.session === false))
  )
    throw new Error("This approval cannot remember a rule");
  return {
    allow,
    ...(remember ? { remember } : {}),
    ...(!allow && approval.explain && message ? { message } : {}),
  };
}
// agentTitle is the name people read for an agent: Ringil for the main
// one, ours (09/12: our base agent, not the person's to change); its
// title, else its id, for the others.
export function agentTitle(p: { name: string; title?: string }) {
  return p.name === "default" ? "Ringil" : p.title || p.name;
}
// ownAgents are the agents the person made, the ones the Agents page lists
// and edits: never the main one, Ringil, ours (10/12).
export function ownAgents<T extends { name: string; main?: boolean }>(
  all: T[],
) {
  return all.filter((p) => !p.main && p.name !== "default");
}
// agentID makes the id of a new agent from its title: letters and digits
// without accents, words joined by -, at most 64; never "default" nor one
// of taken (in any case).
export function agentID(title: string, taken: string[]) {
  const base =
    title
      .normalize("NFKD")
      .replace(/[̀-ͯ]/g, "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 56)
      .replace(/-+$/, "") || "agent";
  const used = new Set([...taken, "default"].map((n) => n.toLowerCase()));
  let id = base;
  for (let i = 2; used.has(id); i++) id = `${base}-${i}`;
  return id;
}

// A route is the page the address names, so that a reload or the
// browser's back and forward keep it, at every depth: /, /chat/<id>,
// /settings/<section>, /<screen>/<what is open in it>... A segment that is
// not an item starts with ~ (~new, ~run): no name of an item holds it.
// A page is one of the screens, the chat, the settings, or every chat
// (the sidebar's View all: no entry of its own).
export type Page = Screen | "newChat" | "settings" | "chats";
export interface Route<Tab extends string = string> {
  screen: Page;
  tab?: Tab;
  conversation?: string;
  sub?: string[];
}
// screens are the app's screens besides the chat and the settings, in the
// sidebar's order: the one list the sidebar and the addresses both take, so
// that a screen added here has its entry and its address.
export const screens = [
  "connections",
  "automations",
  "workflows",
  "projects",
  "artifacts",
  "agents",
  // server: a Ringil server of the person's own, from the sidebar's foot
  "server",
] as const;
export type Screen = (typeof screens)[number];
// sidebarScreens are the ones the sidebar lists, in its order (07/12):
// not Workflows, which the agents make and run (its address stays), nor
// Agents, at the top beside the mode.
export const sidebarScreens: readonly Screen[] = [
  "projects",
  "artifacts",
  "automations",
  "connections",
];
const isScreen = (s: string): s is Screen =>
  (screens as readonly string[]).includes(s);
export const newItem = "~new";
// PathSetter opens what a screen names (its part of the address); replace
// for one that is not there any more, so that back does not return to it.
export type PathSetter = (path: string[], opts?: { replace?: boolean }) => void;
export function routePath(r: Route) {
  if (r.screen === "settings")
    return [
      "",
      "settings",
      r.tab ?? "",
      ...(r.sub ?? []).map(encodeURIComponent),
    ].join("/");
  if (r.screen === "newChat")
    return r.conversation ? "/chat/" + encodeURIComponent(r.conversation) : "/";
  if (r.screen === "chats") return "/chats";
  return ["", r.screen, ...(r.sub ?? []).map(encodeURIComponent)].join("/");
}
// parseRoute reads a path; anything it does not know is the new chat, an
// unknown settings section the first of tabs.
export function parseRoute<Tab extends string>(
  path: string,
  tabs: readonly Tab[],
): Route<Tab> {
  let parts: string[];
  try {
    parts = path.split("/").filter(Boolean).map(decodeURIComponent);
  } catch {
    return { screen: "newChat" };
  }
  const [first = "", second = ""] = parts;
  if (first === "settings") {
    const tab = tabs.find((t) => t === second);
    // what is open in a section (a provider): only in a section it knows
    return tab && parts.length > 2
      ? { screen: "settings", tab, sub: parts.slice(2) }
      : { screen: "settings", tab: tab ?? tabs[0] };
  }
  if (first === "chat" && second)
    return { screen: "newChat", conversation: second };
  if (first === "chats") return { screen: "chats" };
  if (isScreen(first))
    return parts.length > 1
      ? { screen: first, sub: parts.slice(1) }
      : { screen: first };
  return { screen: "newChat" };
}

// splitModel reads provider:model; null without the provider.
export function splitModel(s: string) {
  const i = s.indexOf(":");
  return i < 0 ? null : { provider: s.slice(0, i), model: s.slice(i + 1) };
}

// A crumb is a step of the breadcrumb: its label, and the path it opens
// in its screen (null for the last: where one is).
export interface Crumb {
  label: string;
  to: string[] | null;
}
// crumbs is the way from a screen's list to what its address opens: the
// screen, the item (by the name named gives it; new for ~new), and in a
// project its tab and note. Empty in a screen's own list.
export function crumbs(
  screen: string,
  sub: string[],
  label: (key: string) => string,
  named: (screen: string, id: string) => string,
): Crumb[] {
  if (!sub.length) return [];
  const [item, ...rest] = sub;
  const news: Record<string, string> = {
    agents: "newAgent",
    automations: "newAutomation",
    workflows: "newWorkflow",
    // settings: the section's own choice of one to add
    providers: "manageProviders",
    webSearch: "manageSearchProviders",
  };
  const out: Crumb[] = [{ label: label(screen), to: [] }];
  if (item === newItem)
    out.push({ label: label(news[screen] ?? "create"), to: [item] });
  else if (item === "~run")
    out.push({ label: `${label("run")} ${rest[0] ?? ""}`.trim(), to: sub });
  else out.push({ label: named(screen, item), to: [item] });
  if (screen === "projects" && item !== newItem && rest[0]) {
    out.push({ label: label(rest[0]), to: [item, rest[0]] });
    if (rest[0] === "notes" && rest.length > 1)
      out.push({
        label: rest[1] === newItem ? label("newNote") : rest.slice(1).join("/"),
        to: sub,
      });
  }
  out[out.length - 1].to = null;
  return out;
}
