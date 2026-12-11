// masonry.ts: where each tile of a masonry goes

// Place is a tile's box in the grid, in pixels.
export type Place = {
  left: number;
  top: number;
  width: number;
  height: number;
};

// tileWidth is the width a column aims at; gap is between tiles.
export const tileWidth = 240;
export const gap = 8;

// columnsFor is how many columns fit width: at least two (a gallery of
// one column is a list), at most five (tiles too small to see).
export function columnsFor(width: number) {
  return Math.max(
    2,
    Math.min(5, Math.floor((width + gap) / (tileWidth + gap))),
  );
}

// place lays tiles of the given shapes (width over height) in columns
// across width: each in the shortest column, so the order reads left to
// right, row by row, as the list's (11/12: columns filled top to bottom
// read the latest first down, and looked shuffled). It returns each
// tile's box and the grid's height.
export function place(ratios: number[], width: number) {
  const columns = columnsFor(width);
  const w = (width - gap * (columns - 1)) / columns;
  const tops = Array<number>(columns).fill(0);
  const places = ratios.map((r) => {
    const c = tops.indexOf(Math.min(...tops));
    const height = Math.round(w / (r > 0 && isFinite(r) ? r : 1));
    const p = {
      left: Math.round(c * (w + gap)),
      top: tops[c],
      width: Math.round(w),
      height,
    };
    tops[c] += height + gap;
    return p;
  });
  return { places, height: Math.max(0, Math.max(...tops) - gap) };
}
