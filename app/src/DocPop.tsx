// DocPop.tsx: a box under a tool of a document's bar
//
// The colours, a link's, a table's size, the text's style (DocToolbar,
// DocTextStyle): a menu's look, placed where it is seen whole.

import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";

// Pop is a box under a tool (the colours, a link's, a table's size), as
// the app's menus: placed where it is seen whole, closed by a click
// elsewhere, a scroll or Esc (the focus back on its tool then).
export function Pop({
  anchor,
  label,
  onClose,
  children,
}: {
  anchor: HTMLElement;
  label: string;
  onClose: (back: boolean) => void;
  children: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const a = anchor.getBoundingClientRect();
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const gap = 6;
    const edge = 8;
    // under the tool, its left with the tool's, as Docs'
    const left = a.left + w <= window.innerWidth - edge ? a.left : a.right - w;
    const below = a.bottom + gap + h <= window.innerHeight - edge;
    const top =
      below || a.top - gap - h < edge ? a.bottom + gap : a.top - gap - h;
    setPlace({
      top: Math.max(edge, Math.min(top, window.innerHeight - edge - h)),
      left: Math.max(edge, Math.min(left, window.innerWidth - edge - w)),
    });
  }, [anchor]);
  // the focus in it once it is placed (hidden until then: a hidden field
  // takes no focus), on what it marks data-first, else its first control
  const placed = place.visibility !== "hidden";
  useEffect(() => {
    if (!placed) return;
    const el = box.current;
    (
      el?.querySelector<HTMLElement>("[data-first]") ??
      el?.querySelector<HTMLElement>("input, button, [tabindex='0']")
    )?.focus();
  }, [placed]);
  useEffect(() => {
    const inside = (e: Event) =>
      e.target instanceof Node &&
      (box.current?.contains(e.target) || anchor.contains(e.target));
    const away = (e: Event) => {
      if (!inside(e)) {
        if (
          document.activeElement instanceof HTMLElement &&
          box.current?.contains(document.activeElement)
        )
          document.activeElement.blur();
        closeRef.current(false);
      }
    };
    const moved = (e: Event) => {
      if (!(e.target instanceof Node && box.current?.contains(e.target)))
        closeRef.current(false);
    };
    document.addEventListener("pointerdown", away, true);
    window.addEventListener("scroll", moved, true);
    window.addEventListener("resize", moved);
    return () => {
      document.removeEventListener("pointerdown", away, true);
      window.removeEventListener("scroll", moved, true);
      window.removeEventListener("resize", moved);
    };
  }, [anchor]);
  return createPortal(
    <div
      ref={box}
      role="dialog"
      aria-label={label}
      className="menu placed doc-pop"
      style={place}
      onKeyDown={(e) => {
        // Tab goes round its own controls: out of it, Esc would close
        // it no more (audit 18/12)
        if (e.key === "Tab" || e.code === "Tab") {
          const all = [
            ...(box.current?.querySelectorAll<HTMLElement>(
              "button:not(:disabled), input, [tabindex='0']",
            ) ?? []),
          ].filter((el) => el.tabIndex >= 0 && el.offsetParent !== null);
          const i = all.indexOf(document.activeElement as HTMLElement);
          const to = e.shiftKey
            ? i <= 0
              ? all.length - 1
              : i - 1
            : i === all.length - 1
              ? 0
              : i + 1;
          if (all.length) {
            e.preventDefault();
            all[to]?.focus();
          }
          return;
        }
        if (e.key !== "Escape") return;
        e.preventDefault();
        e.stopPropagation();
        closeRef.current(true);
      }}
    >
      {children}
    </div>,
    document.body,
  );
}

// arrows moves the focus among a row of swatches with the arrow keys, the
// row's ends joined (a radio group's keys)
export function arrows(e: KeyboardEvent<HTMLElement>) {
  const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[
    e.key
  ];
  if (!step) return;
  e.preventDefault();
  const all = [...e.currentTarget.querySelectorAll<HTMLElement>("button")];
  const i = all.indexOf(document.activeElement as HTMLElement);
  all[(i + step + all.length) % all.length]?.focus();
}
