import { describe, expect, it } from "vitest";
import { columnsFor, gap, place } from "../src/masonry";

// 11/12: the gallery's masonry, each media in its own shape.
describe("masonry", () => {
  it("fits two to five columns", () => {
    expect(columnsFor(300)).toBe(2);
    expect(columnsFor(3 * 240 + 2 * gap)).toBe(3);
    expect(columnsFor(5000)).toBe(5);
  });
  it("reads left to right: each tile in the shortest column", () => {
    // two columns of 100: a tall one, then two squares go beside it
    const { places, height } = place([0.5, 1, 1], 200 + gap);
    expect(places.map((p) => [p.left, p.top])).toEqual([
      [0, 0],
      [100 + gap, 0],
      [100 + gap, 100 + gap],
    ]);
    expect(places[0].height).toBe(200);
    expect(height).toBe(200 + gap);
  });
  it("lays a shape unknown as a square, never a tile of no height", () => {
    const { places } = place([0, NaN, Infinity], 200 + gap);
    expect(places.every((p) => p.height === 100)).toBe(true);
  });
  it("is empty with nothing to lay", () => {
    expect(place([], 500)).toEqual({ places: [], height: 0 });
  });
});
