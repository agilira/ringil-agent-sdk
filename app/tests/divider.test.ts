import { describe, expect, it } from "vitest";
import {
  bigStep,
  byKey,
  clamp,
  fromPointer,
  kept,
  startDrag,
  step,
} from "../src/divider";

// 16/12, Antonio: the chat and its panel resizable, the width kept.
describe("divider", () => {
  it("keeps a width in its bounds", () => {
    expect(clamp(300, 200, 400)).toBe(300);
    expect(clamp(100, 200, 400)).toBe(200);
    expect(clamp(500, 200, 400)).toBe(400);
  });

  it("gives the minimum when there is no room for both bounds", () => {
    expect(clamp(300, 320, 120)).toBe(320);
  });

  it("measures the panel from the pointer to the box's right", () => {
    expect(fromPointer(800, { left: 0, right: 1200 }, "end")).toBe(400);
    expect(fromPointer(1200, { left: 0, right: 1200 }, "end")).toBe(0);
  });

  it("moves the divider with the arrows: to the right the panel shrinks", () => {
    expect(byKey("ArrowRight", false, 300, 200, 400, "end")).toBe(300 - step);
    expect(byKey("ArrowLeft", false, 300, 200, 400, "end")).toBe(300 + step);
  });

  it("measures the sidebar from the box's left to the pointer", () => {
    expect(fromPointer(290, { left: 0, right: 1400 }, "start")).toBe(290);
    expect(fromPointer(290, { left: 10, right: 1400 }, "start")).toBe(280);
  });

  it("moves the sidebar's divider with the arrows: to the right it grows", () => {
    expect(byKey("ArrowRight", false, 280, 256, 300, "start")).toBe(296);
    expect(byKey("ArrowLeft", false, 280, 256, 300, "start")).toBe(264);
    expect(byKey("ArrowRight", true, 280, 256, 300, "start")).toBe(300);
  });

  it("takes bigger steps with Shift", () => {
    expect(byKey("ArrowLeft", true, 300, 200, 400, "end")).toBe(300 + bigStep);
  });

  it("stops at the bounds", () => {
    expect(byKey("ArrowLeft", true, 390, 200, 400, "end")).toBe(400);
    expect(byKey("ArrowRight", true, 210, 200, 400, "end")).toBe(200);
  });

  it("goes to the bounds with Home and End", () => {
    expect(byKey("Home", false, 300, 200, 400, "end")).toBe(200);
    expect(byKey("End", false, 300, 200, 400, "end")).toBe(400);
  });

  it("leaves other keys to the page", () => {
    expect(byKey("Enter", false, 300, 200, 400, "end")).toBeUndefined();
    expect(byKey("ArrowUp", false, 300, 200, 400, "end")).toBeUndefined();
  });

  it("reads a kept width in its bounds", () => {
    expect(kept("0.4", 0.5, 0, 0.618)).toBe(0.4);
    expect(kept("0.9", 0.5, 0, 0.618)).toBe(0.618);
  });

  it("falls back when nothing usable is kept", () => {
    expect(kept(null, 0.5, 0, 0.618)).toBe(0.5);
    expect(kept("", 0.5, 0, 0.618)).toBe(0.5);
    expect(kept("wide", 0.5, 0, 0.618)).toBe(0.5);
  });
});

describe("startDrag", () => {
  const setup = (shown = true) => {
    const moves: Array<[number, number]> = [];
    const keptSizes: Array<[number, number]> = [];
    let ends = 0;
    let visible = shown;
    const drag = startDrag({
      start: { v: 360, box: 1000 },
      side: "end",
      shown: () => visible,
      box: () => ({ left: 0, right: 1000, width: 1000 }),
      bounds: () => [200, 600],
      onMove: (v, b) => moves.push([v, b]),
      onKeep: (v, b) => keptSizes.push([v, b]),
      onEnd: () => {
        ends += 1;
      },
    });
    return {
      drag,
      moves,
      keptSizes,
      getEnds: () => ends,
      hide: () => {
        visible = false;
      },
    };
  };

  it("does not move or keep on a plain click", () => {
    const s = setup();
    s.drag.end();
    expect(s.getEnds()).toBe(1);
    expect(s.moves).toEqual([]);
    expect(s.keptSizes).toEqual([]);
  });

  it("clamps moves and keeps the final width on release", () => {
    const s = setup();
    s.drag.move(550);
    s.drag.move(100); // would be 900 -> clamped to 600
    s.drag.end();
    expect(s.moves).toEqual([
      [450, 1000],
      [600, 1000],
    ]);
    expect(s.keptSizes).toEqual([[600, 1000]]);
    expect(s.getEnds()).toBe(1);
  });

  it("restores the starting width without keeping when hidden mid-drag", () => {
    const s = setup();
    s.drag.move(550);
    s.hide();
    s.drag.end();
    expect(s.moves).toEqual([
      [450, 1000],
      [360, 1000],
    ]);
    expect(s.keptSizes).toEqual([]);
    expect(s.getEnds()).toBe(1);
  });

  it("drags the sidebar from the left edge", () => {
    const moves: Array<[number, number]> = [];
    const kept: Array<[number, number]> = [];
    const drag = startDrag({
      start: { v: 280, box: 1400 },
      side: "start",
      shown: () => true,
      box: () => ({ left: 0, right: 1400, width: 1400 }),
      bounds: () => [256, 300],
      onMove: (v, b) => moves.push([v, b]),
      onKeep: (v, b) => kept.push([v, b]),
      onEnd: () => {},
    });
    drag.move(290);
    drag.move(500); // past the most: 300
    drag.end();
    expect(moves).toEqual([
      [290, 1400],
      [300, 1400],
    ]);
    expect(kept).toEqual([[300, 1400]]);
  });

  it("puts the start back on abort, keeps nothing, ignores what follows", () => {
    const s = setup();
    s.drag.move(550);
    s.drag.abort();
    s.drag.move(500);
    s.drag.end();
    expect(s.moves).toEqual([
      [450, 1000],
      [360, 1000],
    ]);
    expect(s.keptSizes).toEqual([]);
    expect(s.getEnds()).toBe(1);
  });
});
