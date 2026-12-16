// The divider's arithmetic, apart from the page (16/12, Antonio: the
// chat and its panel resizable, the width kept; the sidebar only a little,
// so that the controls over it barely move). A divider sizes the column
// on one of its sides: "start" the one before it (the sidebar), "end" the
// one after it (the panel at the right).

export type Side = "start" | "end";

// the step of an arrow key, and of Shift with it
export const step = 16;
export const bigStep = 64;

// clamp keeps v between min and max; with no room for both, min wins:
// a column never goes under the width its contents need
export function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(v, max));
}

// fromPointer is the column's width with the pointer at x: from the
// box's left edge to it (start), or from it to the box's right (end)
export function fromPointer(
  x: number,
  box: { left: number; right: number },
  side: Side,
): number {
  return side === "start" ? x - box.left : box.right - x;
}

// byKey is the width after a key on the divider, or undefined for a key
// that is not its own. The arrows move the divider, not the column: to
// the right the column before grows, the one after shrinks.
export function byKey(
  key: string,
  shift: boolean,
  v: number,
  min: number,
  max: number,
  side: Side,
): number | undefined {
  const d = shift ? bigStep : step;
  const right = side === "start" ? d : -d;
  switch (key) {
    case "ArrowRight":
      return clamp(v + right, min, max);
    case "ArrowLeft":
      return clamp(v - right, min, max);
    case "Home":
      return min;
    case "End":
      return max;
  }
  return undefined;
}

// kept reads a width kept in the browser: a number in its bounds, else
// the fallback (nothing kept, or something that is not a width)
export function kept(
  stored: string | null,
  fallback: number,
  min: number,
  max: number,
): number {
  const n = stored === null || stored === "" ? NaN : Number(stored);
  return Number.isFinite(n) ? clamp(n, min, max) : fallback;
}

// startDrag runs one pointer drag on the divider. A plain click
// without movement keeps nothing; if the divider hides while dragging,
// it restores the starting width without keeping it; abort ends the
// drag on unmount the same way.
export function startDrag(opts: {
  start: { v: number; box: number };
  side: Side;
  shown: () => boolean;
  box: () => { left: number; right: number; width: number };
  bounds: (box: number) => [number, number];
  onMove: (v: number, box: number) => void;
  onKeep: (v: number, box: number) => void;
  onEnd: () => void;
}): {
  move: (clientX: number) => void;
  end: () => void;
  abort: () => void;
} {
  let last = { v: opts.start.v, box: opts.start.box };
  let moved = false;
  let active = true;
  const finish = () => {
    if (!active) return false;
    active = false;
    opts.onEnd();
    return true;
  };
  return {
    move(clientX: number) {
      if (!active || !opts.shown()) return;
      moved = true;
      const r = opts.box();
      const [lo, hi] = opts.bounds(r.width);
      last = {
        v: clamp(fromPointer(clientX, r, opts.side), lo, hi),
        box: r.width,
      };
      opts.onMove(last.v, last.box);
    },
    end() {
      if (!finish() || !moved) return;
      if (!opts.shown()) {
        opts.onMove(opts.start.v, opts.start.box);
        return;
      }
      opts.onKeep(last.v, last.box);
    },
    abort() {
      // the page back as it was: nothing kept, nothing left half moved
      // (audit 16/12: a sidebar closed mid-drag came back wider)
      if (finish() && moved) opts.onMove(opts.start.v, opts.start.box);
    },
  };
}
