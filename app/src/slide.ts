// slide.ts: what is laid out anew goes to its new place, it does not jump

import { useLayoutEffect, useRef, type RefObject } from "react";

type Box = { left: number; top: number; width: number };

// useSlide has the children of box (each with a data-place of its own)
// slide to where they are now, when laid (what tells one layout from
// another) changes; new ones come up softly. Not when box itself is of
// another width: a window resized moves all at once.
export function useSlide(box: RefObject<HTMLElement | null>, laid: string) {
  const was = useRef({ laid: "", width: 0, at: new Map<string, Box>() });
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const at = new Map<string, Box>();
    const before = was.current;
    const moves =
      before.laid !== "" &&
      before.laid !== laid &&
      before.width === el.clientWidth &&
      !(
        typeof matchMedia === "function" &&
        matchMedia("(prefers-reduced-motion: reduce)").matches
      );
    for (const child of Array.from(el.children) as HTMLElement[]) {
      const key = child.dataset.place ?? "";
      const now = {
        left: child.offsetLeft,
        top: child.offsetTop,
        width: child.offsetWidth,
      };
      at.set(key, now);
      if (moves) slide(child, before.at.get(key), now);
    }
    was.current = { laid, width: el.clientWidth, at };
  }, [box, laid]);
}

const how = { duration: 260, easing: "cubic-bezier(0.2, 0, 0, 1)" };

function slide(el: HTMLElement, from: Box | undefined, to: Box) {
  if (!from) {
    el.animate?.([{ opacity: 0 }, { opacity: 1 }], how);
    return;
  }
  const x = from.left - to.left;
  const y = from.top - to.top;
  const scale = to.width ? from.width / to.width : 1;
  if (Math.abs(x) < 1 && Math.abs(y) < 1 && Math.abs(scale - 1) < 0.01) return;
  el.animate?.(
    [
      {
        transformOrigin: "0 0",
        transform: `translate(${x}px, ${y}px) scale(${scale})`,
      },
      { transformOrigin: "0 0", transform: "none" },
    ],
    how,
  );
}
