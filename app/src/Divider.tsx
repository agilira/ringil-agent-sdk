import { useEffect, useRef, useState } from "react";
import { byKey, clamp, startDrag, type Side } from "./divider";

// Divider is the one control that resizes a column: the panel beside the
// chat, the Canvases' after it, and the sidebar a little (16/12, Antonio).
// It sits on the column's edge: dragged, or moved with the arrows when it
// has the focus; a double click puts the column back to its own width. While it moves, onSize(width, box, false) on every step (the
// caller sets the width on the page, no render); at the end
// onSize(width, box, true), to keep.
//
// The width it starts from is always the column's own, measured: the one
// kept may be wider than the window now allows (audit 16/12).
export function Divider({
  label,
  side,
  column,
  within,
  bounds,
  fallback,
  onSize,
  className,
}: {
  label: string;
  // where the column is: before the divider, or after it
  side: Side;
  // the column it sizes
  column: () => Element | null | undefined;
  // the box the column is measured in
  within: () => HTMLElement | null;
  // the column's least and most, in a box this wide
  bounds: (box: number) => [number, number];
  // the column's own width, in a box this wide
  fallback: (box: number) => number;
  onSize: (width: number, box: number, done: boolean) => void;
  className?: string;
}) {
  const self = useRef<HTMLDivElement>(null);
  const stopDrag = useRef<(() => void) | null>(null);
  // the column's width and bounds now, for the screen reader: they follow
  // the window, not only the divider
  const [now, setNow] = useState({ v: 0, lo: 0, hi: 0 });
  const measure = () => {
    const box = within()?.getBoundingClientRect().width ?? 0;
    const [lo, hi] = bounds(box);
    return {
      box,
      v: column()?.getBoundingClientRect().width ?? 0,
      lo,
      hi: Math.max(lo, hi),
    };
  };
  const update = () => {
    const m = measure();
    setNow((n) =>
      n.v === m.v && n.lo === m.lo && n.hi === m.hi
        ? n
        : { v: m.v, lo: m.lo, hi: m.hi },
    );
  };
  // kept: after the column takes its new width, the values follow it
  const keep = (v: number, box: number) => {
    onSize(v, box, true);
    requestAnimationFrame(update);
  };
  // the window, or the box, changes: measured again (the column inside the
  // box changes with it, or by the divider, which measures on its own)
  useEffect(() => {
    update();
    const box = within();
    const watch = box ? new ResizeObserver(() => update()) : null;
    if (box && watch) watch.observe(box);
    return () => {
      watch?.disconnect();
      stopDrag.current?.();
    };
    // the box is the same for the divider's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // hidden (a narrow window), it sizes nothing
  const shown = () => !!self.current && self.current.offsetParent !== null;
  return (
    <div
      ref={self}
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-valuenow={Math.round(now.v)}
      aria-valuemin={Math.round(now.lo)}
      aria-valuemax={Math.round(now.hi)}
      tabIndex={0}
      className={"divider" + (className ? " " + className : "")}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        const box = within();
        if (!box) return;
        e.preventDefault(); // no text selected on the way
        stopDrag.current?.();
        const el = e.currentTarget;
        el.setPointerCapture(e.pointerId);
        // the whole page shows the drag: its cursor everywhere, and the
        // frames (an artifact's page) never take the pointer from it
        document.documentElement.classList.add("resizing");
        const start = measure();
        const onMove = (m: PointerEvent) => drag.move(m.clientX);
        const onEnd = () => drag.end();
        const drag = startDrag({
          start: { v: start.v, box: start.box },
          side,
          shown,
          box: () => box.getBoundingClientRect(),
          bounds,
          onMove: (v, b) => onSize(v, b, false),
          onKeep: keep,
          onEnd: () => {
            el.removeEventListener("pointermove", onMove);
            el.removeEventListener("pointerup", onEnd);
            el.removeEventListener("pointercancel", onEnd);
            document.documentElement.classList.remove("resizing");
            stopDrag.current = null;
          },
        });
        el.addEventListener("pointermove", onMove);
        el.addEventListener("pointerup", onEnd);
        el.addEventListener("pointercancel", onEnd);
        stopDrag.current = drag.abort;
      }}
      onKeyDown={(e) => {
        const m = measure();
        const v = byKey(e.key, e.shiftKey, m.v, m.lo, m.hi, side);
        if (v === undefined) return;
        e.preventDefault();
        keep(v, m.box);
      }}
      onDoubleClick={() => {
        const m = measure();
        keep(clamp(fallback(m.box), m.lo, m.hi), m.box);
      }}
    />
  );
}
