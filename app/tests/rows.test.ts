import { describe, expect, it } from "vitest";
import { inRows } from "../src/rows";

// counts are how many images each row has.
function counts(shapes: number[]) {
  const out: number[] = [];
  const all = inRows(shapes);
  for (let i = 0; i < all.length; i += all[i].of) out.push(all[i].of);
  return out;
}
const many = (n: number, r: number) => Array<number>(n).fill(r);

describe("rows of images", () => {
  it("puts a tall one beside a wide one, at one height", () => {
    const all = inRows([1.75, 0.82, 0.82, 1.75]); // Gelateria B
    expect(counts([1.75, 0.82, 0.82, 1.75])).toEqual([2, 2]);
    expect(all[0].part + all[1].part).toBeCloseTo(1);
    // the height of each is its width over its shape
    expect(all[0].part / 1.75).toBeCloseTo(all[1].part / 0.82);
  });
  it("leaves none alone at the end but a wide one, which fills it", () => {
    for (let n = 2; n <= 40; n++)
      for (const r of [0.56, 0.8, 1, 1.28])
        expect(counts(many(n, r)).at(-1), `${n} of ${r}`).toBeGreaterThan(1);
  });
  it("shows four large enough to choose from, thin ones side by side", () => {
    expect(counts(many(4, 1))).toEqual([2, 2]);
    expect(counts(many(4, 9 / 16))).toEqual([4]);
  });
  it("keeps every shape and the order, whatever the shapes", () => {
    let seed = 7;
    const next = () => (seed = (seed * 48271) % 2147483647) / 2147483647;
    for (let k = 0; k < 300; k++) {
      const shapes = Array.from({ length: 1 + (k % 23) }, () =>
        Math.exp((next() - 0.5) * 2.6),
      );
      const all = inRows(shapes);
      expect(all.map((x) => x.shape)).toEqual(shapes);
      if (counts(shapes).length < 2) continue;
      for (let i = 0; i < all.length; i += all[i].of) {
        const row = all.slice(i, i + all[i].of);
        expect(row.reduce((a, x) => a + x.part, 0)).toBeCloseTo(1);
        // in the chat's column (732 px): none too low or past the window
        const high = (732 * row[0].part) / row[0].shape;
        expect(high).toBeGreaterThan(100);
        expect(high).toBeLessThan(560);
      }
    }
  });
  it("never arranges anew what is there while nobody knows how many", () => {
    const sets = [
      [1.78, 0.56, 1, 1, 1, 1], // 28/12: three, four, then three again
      [1, 1.75, 0.8, 1, 1, 1.3, 0.56, 1.75, 1, 1, 0.8, 1.5, 1, 1],
      many(12, 1),
      many(12, 0.56),
    ];
    // the row each is in, by the number of its first
    const rowOf = (shapes: number[]) => {
      const all = inRows(shapes, true);
      const out: number[] = [];
      for (let i = 0; i < all.length; i += all[i].of)
        out.push(...many(all[i].of, i));
      return out;
    };
    for (const shapes of sets)
      for (let n = 1; n < shapes.length; n++)
        expect(rowOf(shapes.slice(0, n + 1)).slice(0, n)).toEqual(
          rowOf(shapes.slice(0, n)),
        );
    // the last row waits for the others at its height
    expect(inRows([1, 1, 1, 1], true)[3].part).toBeCloseTo(1 / 2.9);
  });
  it("lays a shape unknown as a square, and nothing as nothing", () => {
    expect(inRows([0, NaN, Infinity]).map((x) => x.shape)).toEqual([1, 1, 1]);
    expect(inRows([])).toEqual([]);
  });
  it("holds two thin ones to the window's height", () => {
    const [a, b] = inRows([9 / 16, 9 / 16]);
    expect(a.part + b.part).toBeLessThan(0.75);
  });
});
