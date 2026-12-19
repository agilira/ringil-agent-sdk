// canvas.ts: the chat's width beside an artifact, and the sidebar
//
// One screen (S, 19/12 night, Antonio): the chat, and the artifact beside
// it in the Canvas's proportions, read or edited (its pen); what shows
// changes, never the proportions.

// chatMin is the least the chat's column takes beside an artifact
// (17/12, Antonio: at 360, and 400, it reads cramped).
export const chatMin = 420;

// chatStart is the chat's width beside an artifact at first: 30% of the
// window (the artifact 70%, 17/12), never under chatMin. A width in px,
// of the window and not of the room left, so that the sidebar going or
// coming back gives its room to the artifact and moves nothing in the
// chat (S).
export function chatStart(win: number): number {
  return Math.max(chatMin, Math.round(win * 0.3));
}

// sidebarFolded says whether the sidebar is folded. Outside a Canvas, as
// the app keeps it (collapsed); in one, folded (its pen hides it, S),
// unless the person used its button there: then their choice (held:
// folded or not; null before), for that Canvas only.
export function sidebarFolded(o: {
  canvas: boolean;
  held: boolean | null;
  collapsed: boolean;
}): boolean {
  if (!o.canvas) return o.collapsed;
  return o.held ?? true;
}
