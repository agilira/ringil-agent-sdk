// light.ts: one light over the places waiting for something

import { useLayoutEffect, type RefObject } from "react";

// useLight has one light cross all the places of box together (.light),
// not each its own: each is told where it is in box (--light-x) and how
// wide box is (--light-w), again when laid changes or box does.
export function useLight(box: RefObject<HTMLElement | null>, laid: string) {
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const tell = () => {
      for (const p of Array.from(el.children) as HTMLElement[]) {
        if (!p.classList.contains("light")) continue;
        p.style.setProperty("--light-x", `${p.offsetLeft}px`);
        p.style.setProperty("--light-w", `${el.clientWidth}px`);
        // in step with those there before it
        for (const a of p.getAnimations?.({ subtree: true }) ?? [])
          if ((a as CSSAnimation).animationName === "light") a.startTime = 0;
      }
    };
    tell();
    if (typeof ResizeObserver !== "function") return;
    const seen = new ResizeObserver(tell);
    seen.observe(el);
    return () => seen.disconnect();
  }, [box, laid]);
}
