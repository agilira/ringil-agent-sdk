import { describe, expect, it } from "vitest";
import { scaleOf, sheetWidth, stepped, zoomOf } from "../src/doczoom";

// 18/12, Antonio: the sheet's zoom, never the app's; an A4 scaled.
describe("a Canvas's zoom", () => {
  it("shows the sheet at 100% by default, smaller only where it would not fit", () => {
    expect(scaleOf(null, 1200)).toBe(1);
    expect(scaleOf(null, sheetWidth / 2)).toBe(0.5);
  });
  it("fits the room when asked, past 100% too", () => {
    expect(scaleOf("fit", sheetWidth * 1.5)).toBe(1.5);
  });
  it("keeps a size chosen whatever the room", () => {
    expect(scaleOf(150, 300)).toBe(1.5);
  });
  it("steps through the menu's sizes from the one shown, stopping at the ends", () => {
    expect(stepped(100, true)).toBe(125);
    expect(stepped(100, false)).toBe(90);
    expect(stepped(93, true)).toBe(100);
    expect(stepped(93, false)).toBe(90);
    expect(stepped(200, true)).toBe(200);
    expect(stepped(50, false)).toBe(50);
  });
  it("reads back only what it keeps", () => {
    expect(zoomOf("fit")).toBe("fit");
    expect(zoomOf("125")).toBe(125);
    for (const bad of [null, "", "x", "10", "900"])
      expect(zoomOf(bad)).toBeNull();
  });
});
