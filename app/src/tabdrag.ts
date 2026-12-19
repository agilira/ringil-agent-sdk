// tabdrag.ts: a Canvas's tabs dragged into another order (T3; Antonio
// 19/12: people drag tabs without thinking), and moved by the keyboard
// (Ctrl+Shift+← →, for those with no mouse).
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { dropAt, moveTab } from "./canvastabs";

// past moved, in pixels, a press is a drag, not a click
const dragFrom = 5;
// near the row's ends, in pixels, a drag scrolls it (the tabs out of
// sight reached: audit 19/12), by step a frame; past away from it, up or
// down, a drop is none (the order as it was)
const edgeZone = 28;
const step = 8;
const away = 48;

// useTabDrag is the order tabs (their IDs, ids) show in while one is
// dragged, and each tab's handlers; a drop, or a key, that changes the
// order gives it to onReorder (none: no drag). The order shown stays
// until ids come back changed (the server's), never flickering back.
// The pointer is followed on the window, never captured by the tab: a
// tab moved in the page loses a capture (audit 19/12: the drag stopped
// after one place).
export function useTabDrag(ids: string[], onReorder?: (ids: string[]) => void) {
  const [preview, setPreview] = useState<string[] | null>(null);
  const shown = preview ?? ids;
  const now = useRef(shown);
  now.current = shown;
  const key = ids.join("\n");
  const keyNow = useRef(key);
  keyNow.current = key;
  const reorder = useRef(onReorder);
  reorder.current = onReorder;
  useEffect(() => setPreview(null), [key]);
  // stop: the window's listeners of a drag taken away (none left behind)
  const stop = useRef(() => {});
  useEffect(() => () => stop.current(), []);
  const start = (id: string, e: PointerEvent<HTMLElement>) => {
    if (e.button !== 0 || !reorder.current) return;
    stop.current();
    const strip = e.currentTarget.closest(".artifact-tabs");
    const x0 = e.clientX;
    let moving = false;
    let x = x0;
    let frame = 0;
    // place: the tab where the pointer is, among the others
    const place = () => {
      const mids = Array.from(
        strip?.querySelectorAll(":scope > .artifact-tab") ?? [],
      ).map((t) => {
        const r = t.getBoundingClientRect();
        return r.left + r.width / 2;
      });
      const order = now.current;
      const next = moveTab(order, id, dropAt(mids, order.indexOf(id), x));
      if (next.join("\n") !== order.join("\n")) setPreview(next);
    };
    // scroll: held near an end, the row scrolls on, the tab with it
    const scroll = () => {
      frame = 0;
      if (!strip) return;
      const r = strip.getBoundingClientRect();
      const by =
        x < r.left + edgeZone ? -step : x > r.right - edgeZone ? step : 0;
      const was = strip.scrollLeft;
      strip.scrollLeft += by;
      if (strip.scrollLeft === was) return;
      place();
      frame = requestAnimationFrame(scroll);
    };
    const move = (m: globalThis.PointerEvent) => {
      x = m.clientX;
      if (!moving && Math.abs(x - x0) < dragFrom) return;
      moving = true;
      place();
      if (!frame) frame = requestAnimationFrame(scroll);
    };
    const up = (u: globalThis.PointerEvent) => {
      stop.current();
      if (!moving) return;
      // let go far from the row: no drop
      const r = strip?.getBoundingClientRect();
      if (r && (u.clientY < r.top - away || u.clientY > r.bottom + away))
        return setPreview(null);
      const order = now.current;
      if (order.join("\n") === keyNow.current) return setPreview(null);
      reorder.current?.(order);
    };
    // cancel: the order as it was (Esc, the pointer lost)
    const cancel = () => {
      stop.current();
      setPreview(null);
    };
    const esc = (k: globalThis.KeyboardEvent) => {
      if (k.key !== "Escape" || !moving) return;
      k.preventDefault();
      k.stopPropagation();
      cancel();
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
    window.addEventListener("pointercancel", cancel);
    window.addEventListener("keydown", esc, true);
    stop.current = () => {
      cancelAnimationFrame(frame);
      frame = 0;
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      window.removeEventListener("pointercancel", cancel);
      window.removeEventListener("keydown", esc, true);
      stop.current = () => {};
    };
  };
  const handlers = (id: string) =>
    onReorder
      ? {
          onPointerDown: (e: PointerEvent<HTMLElement>) => start(id, e),
          onKeyDown: (e: KeyboardEvent<HTMLElement>) => {
            if (!e.ctrlKey || !e.shiftKey) return;
            const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
            if (!by) return;
            e.preventDefault();
            const next = moveTab(ids, id, ids.indexOf(id) + by);
            if (next.join("\n") === key) return;
            setPreview(next);
            onReorder(next);
          },
        }
      : {};
  return { order: shown, handlers };
}
