// canvas.ts: the room a Canvas takes, and the sidebar beside it
//
// A Canvas (a document's, first) is the panel beside the chat entered on
// purpose (its Edit): 70% of the chat's room, and the sidebar closed
// while there is no room for it (16/12, Antonio; 70/30 on 17/12: the
// golden share left the page, with its margins to come, too little).

// canvasShare is a Canvas's share of the chat's room at first, and its
// most: the chat the rest, 30% (at 1920 with the sidebar ~490 px, as
// ChatGPT's beside its Canvas), never under chatMin.
export const canvasShare = 0.7;

// chatMin is the least the chat's column takes beside a panel: beside a
// Canvas as beside any panel (17/12, Antonio: at 360, and 400, it reads cramped).
export const chatMin = 420;

// pageRoom is what a Canvas needs to show its page whole: an A4 page at
// 96 dpi (794 px), the view's margins (24 a side) and the panel's line
// (16/12, Antonio: at the window's own size, 1280, the sidebar beside a
// document's Canvas left it cramped; audit: 842 left the page 793)
export const pageRoom = 843;

// SidebarRoom is the sidebar's width as the person left it (own) and the
// least it may take (least): the same where it has a fixed width (the
// Mac, a narrow window).
export type SidebarRoom = { own: number; least: number };

// sidebarBeside is the sidebar's width beside a Canvas in a window this
// wide: its own when the Canvas, at its share of what is left, still
// shows its page whole (the chat keeping its least), else its
// least, else none (0). Its share at first, not the one
// the Canvas's divider left: the sidebar never comes and goes as that
// divider moves.
export function sidebarBeside(win: number, s: SidebarRoom): number {
  const fits = (w: number) =>
    Math.min((win - w) * canvasShare, win - w - chatMin) >= pageRoom;
  if (fits(s.own)) return s.own;
  if (s.least < s.own && fits(s.least)) return s.least;
  return 0;
}

// sidebarWith says how the sidebar shows: folded, or open at its least
// (a width of the moment, never kept). Only a Canvas folds it, and only
// while the person has not used its button in that Canvas: then their
// choice there (held: folded or not; null before) holds, for that Canvas
// only. The app's own (collapsed) is the one kept, and comes back as the
// Canvas leaves (17/12: a choice made for a Canvas came back, closed, at
// the next start).
export function sidebarWith(o: {
  canvas: boolean;
  held: boolean | null;
  collapsed: boolean;
  beside: number;
  own: number;
}): { folded: boolean; least: boolean } {
  if (!o.canvas) return { folded: o.collapsed, least: false };
  if (o.held !== null) return { folded: o.held, least: false };
  if (o.collapsed || o.beside === 0) return { folded: true, least: false };
  return { folded: false, least: o.beside < o.own };
}
