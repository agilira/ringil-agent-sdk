import { describe, expect, it } from "vitest";
import {
  canvasShare,
  chatMin,
  pageRoom,
  sidebarBeside,
  sidebarWith,
} from "../src/canvas";

// 16/12, Antonio: a Canvas opened closes the sidebar; it comes back, by
// itself, when the window has room for it at its least beside the Canvas
// with its page whole, and only if it was the Canvas that closed it. Its
// button always works.
describe("canvas: the sidebar beside it", () => {
  const pc = { own: 280, least: 256 };

  it("is 70% of the room, and an A4 page whole", () => {
    expect(canvasShare).toBe(0.7);
    expect(pageRoom).toBe(843);
  });

  it("is closed at the window's own size (1280): the page first", () => {
    expect(sidebarBeside(1280, pc)).toBe(0);
  });

  it("keeps its own width when the Canvas still shows the page whole", () => {
    // 280 + 843 + 420 (the chat's least, over 843 / 0.7) = 1523
    expect(sidebarBeside(1920, pc)).toBe(280);
    expect(sidebarBeside(1543, pc)).toBe(280);
  });

  it("goes to its least when only that leaves the page whole", () => {
    expect(sidebarBeside(1542, pc)).toBe(256);
    expect(sidebarBeside(1519, pc)).toBe(256);
  });

  it("is closed when not even its least leaves the page whole", () => {
    expect(sidebarBeside(1518, pc)).toBe(0);
    expect(sidebarBeside(1440, pc)).toBe(0);
  });

  it("is never under its least: a wider own one counts as it is", () => {
    const wide = { own: 300, least: 256 };
    expect(sidebarBeside(1563, wide)).toBe(300);
    expect(sidebarBeside(1562, wide)).toBe(256);
  });

  it("has a fixed width on the Mac: its own or none", () => {
    const mac = { own: 304, least: 304 };
    expect(sidebarBeside(1567, mac)).toBe(304);
    expect(sidebarBeside(1566, mac)).toBe(0);
  });

  it("leaves the chat over its least beside the Canvas", () => {
    const win = 1519;
    const room = win - sidebarBeside(win, pc);
    expect(
      room - Math.min(room * canvasShare, room - chatMin),
    ).toBeGreaterThanOrEqual(chatMin);
  });
});

describe("canvas: who closed the sidebar", () => {
  const room = { own: 280, least: 256 };
  const base = {
    canvas: true,
    held: null,
    collapsed: false,
    beside: 0,
    own: room.own,
  };

  it("leaves the sidebar alone with no Canvas", () => {
    expect(sidebarWith({ ...base, canvas: false })).toEqual({
      folded: false,
      least: false,
    });
    expect(sidebarWith({ ...base, canvas: false, collapsed: true })).toEqual({
      folded: true,
      least: false,
    });
  });

  it("is closed by the Canvas with no room for it", () => {
    expect(sidebarWith(base)).toEqual({ folded: true, least: false });
  });

  it("comes back with room, at its own width", () => {
    expect(sidebarWith({ ...base, beside: 280 })).toEqual({
      folded: false,
      least: false,
    });
  });

  it("comes back at its least when only that fits", () => {
    expect(sidebarWith({ ...base, beside: 256 })).toEqual({
      folded: false,
      least: true,
    });
  });

  it("closed by the person, stays closed with room", () => {
    expect(sidebarWith({ ...base, collapsed: true, beside: 280 })).toEqual({
      folded: true,
      least: false,
    });
  });

  it("opened by the person in a Canvas: theirs, at its width", () => {
    expect(sidebarWith({ ...base, held: false })).toEqual({
      folded: false,
      least: false,
    });
    expect(sidebarWith({ ...base, held: false, beside: 256 })).toEqual({
      folded: false,
      least: false,
    });
  });

  it("closed by the person in a Canvas: stays closed", () => {
    expect(sidebarWith({ ...base, held: true, beside: 280 })).toEqual({
      folded: true,
      least: false,
    });
  });

  it("opened in a Canvas though the app keeps it closed", () => {
    expect(sidebarWith({ ...base, held: false, collapsed: true })).toEqual({
      folded: false,
      least: false,
    });
  });

  it("the Canvas gone, the app's own again", () => {
    expect(sidebarWith({ ...base, canvas: false, held: true })).toEqual({
      folded: false,
      least: false,
    });
  });
});
