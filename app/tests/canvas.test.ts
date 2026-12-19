import { describe, expect, it } from "vitest";
import { chatMin, chatStart, sidebarFolded } from "../src/canvas";

// S (19/12 night, Antonio): one screen, the Canvas's proportions always;
// the chat a width in px, the artifact the rest, so that the sidebar
// going (the pen) or coming back moves nothing in the chat.
describe("canvas: the chat's width", () => {
  it("is never under its least", () => {
    expect(chatMin).toBe(420);
    expect(chatStart(1280)).toBe(420);
    expect(chatStart(1000)).toBe(420);
  });

  it("is 30% of the window at first, the artifact the rest", () => {
    expect(chatStart(1920)).toBe(576);
    expect(chatStart(2560)).toBe(768);
  });
});

// S: the pen hides the sidebar; its button opens it again, for that
// Canvas only; the app's own choice is the one kept.
describe("canvas: the sidebar", () => {
  const base = { canvas: true, held: null, collapsed: false };

  it("is the app's own outside a Canvas", () => {
    expect(sidebarFolded({ ...base, canvas: false })).toBe(false);
    expect(sidebarFolded({ ...base, canvas: false, collapsed: true })).toBe(
      true,
    );
    expect(sidebarFolded({ ...base, canvas: false, held: false })).toBe(false);
  });

  it("is hidden by the pen, whatever the room", () => {
    expect(sidebarFolded(base)).toBe(true);
  });

  it("is the person's once they used its button in the Canvas", () => {
    expect(sidebarFolded({ ...base, held: false })).toBe(false);
    expect(sidebarFolded({ ...base, held: false, collapsed: true })).toBe(
      false,
    );
    expect(sidebarFolded({ ...base, held: true })).toBe(true);
  });
});
