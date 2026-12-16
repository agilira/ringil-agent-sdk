// canvas.ts: the room a Canvas takes, and the sidebar beside it
//
// A Canvas (a document's, first) is the panel beside the chat entered on
// purpose (its Edit): the golden share of the chat's room, and the
// sidebar closed while there is no room for it (16/12, Antonio).

// canvasShare is a Canvas's share of the chat's room at first, and its
// most: the chat the rest, 38.2%.
export const canvasShare = 0.618;

// chatMin is the least the chat's column takes beside a panel (its
// composer's bar, 16/12): beside a Canvas as beside any panel.
export const chatMin = 360;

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
// wide: its own when the Canvas, at the golden share of what is left,
// still shows its page whole (the chat then has 38.2%, far over its
// least), else its least, else none (0). The golden share, not the one
// the Canvas's divider left: the sidebar never comes and goes as that
// divider moves.
export function sidebarBeside(win: number, s: SidebarRoom): number {
  const fits = (w: number) => (win - w) * canvasShare >= pageRoom;
  if (fits(s.own)) return s.own;
  if (s.least < s.own && fits(s.least)) return s.least;
  return 0;
}

// sidebarWith says how the sidebar shows: folded, or open at its least
// (a width of the moment, never kept). Only a Canvas folds it, and only
// while the person has not used its button in that Canvas (held): their
// choice is the one kept (collapsed), and the Canvas leaving gives it
// back.
export function sidebarWith(o: {
  canvas: boolean;
  held: boolean;
  collapsed: boolean;
  beside: number;
  own: number;
}): { folded: boolean; least: boolean } {
  if (o.collapsed || !o.canvas || o.held)
    return { folded: o.collapsed, least: false };
  if (o.beside === 0) return { folded: true, least: false };
  return { folded: false, least: o.beside < o.own };
}
