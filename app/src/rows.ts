// rows.ts: the rows of the images a turn made, in the chat (28/12,
// Antonio: columns left holes beside a tall one)
//
// Every image keeps its shape, uncut: those of a row have one height, and
// fill the width. A shape is width over height; a row's shapes added up
// are the width over the row's height.

// wide, tall: what a row's shapes should add up to: about 250 px high in
// the chat's column, more where they are tall (they would be thin).
const wide = 2.9;
const tall = 2.3;
// most images in a row.
const most = 6;

const wanted = (sum: number, n: number) => (sum / n < 0.9 ? tall : wide);

// cost is how far a row of n shapes adding up to sum is from its height.
function cost(sum: number, n: number) {
  const want = wanted(sum, n);
  return (Math.max(sum / want, want / sum) - 1) ** 2;
}

// best are the rows, as how many images each has, nearest to their
// heights, all told. Four go in two rows, large enough to choose from,
// unless one is thin.
function best(shapes: number[], all: number): number[] {
  const two = all === 4 && Math.min(...shapes) > 0.7;
  const upTo: { cost: number; rows: number[] }[] = [{ cost: 0, rows: [] }];
  for (let end = 1; end <= shapes.length; end++) {
    let sum = 0;
    let found = { cost: Infinity, rows: [] as number[] };
    for (let n = 1; n <= Math.min(end, most); n++) {
      sum += shapes[end - n];
      if (n === 4 && two) break;
      const before = upTo[end - n];
      const c = before.cost + cost(sum, n);
      if (c < found.cost) found = { cost: c, rows: [...before.rows, n] };
    }
    upTo.push(found);
  }
  return upTo[shapes.length].rows;
}

// filled are rows filled one after the other, each closed when one more
// image would take it farther from its height.
function filled(shapes: number[]): number[] {
  const rows: number[] = [];
  let n = 0;
  let sum = 0;
  for (const r of shapes) {
    if (n > 0 && (n === most || cost(sum + r, n + 1) >= cost(sum, n))) {
      rows.push(n);
      n = sum = 0;
    }
    n++;
    sum += r;
  }
  return n ? [...rows, n] : rows;
}

// Shown is an image's part of its row's width, its shape, and how many
// share the row.
export type Shown = { part: number; shape: number; of: number };

// inRows puts images of the given shapes in rows, in their order. growing:
// nobody knows how many more will come, so none there is arranged anew:
// each goes after the last, whose row is not filled until it is full
// (28/12, Antonio: three in a row made narrower for a fourth, then wide
// again).
export function inRows(given: number[], growing = false): Shown[] {
  const shapes = given.map((r) => (r > 0 && isFinite(r) ? r : 1));
  const rows = filled(shapes);
  const above = growing ? rows : rows.slice(0, -2);
  const kept = above.reduce((a, n) => a + n, 0);
  const out: Shown[] = [];
  for (const n of [...above, ...best(shapes.slice(kept), shapes.length)]) {
    const row = shapes.slice(out.length, out.length + n);
    // two thin ones alone would be taller than the window: not so wide
    const only = n === shapes.length;
    const last = out.length + n === shapes.length;
    const sum = row.reduce((a, r) => a + r, 0);
    const least = growing && last ? wanted(sum, n) : only ? 1.6 : 0;
    const full = Math.max(sum, least);
    for (const shape of row) out.push({ part: shape / full, shape, of: n });
  }
  return out;
}
