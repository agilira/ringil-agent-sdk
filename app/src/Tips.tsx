import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

// Tips is the app's one tooltip (16/12, Antonio: the browser's differs on
// every system, comes late, never from the keyboard). A control shows one
// by its data-tip: only a control that is an icon alone, its name in a
// word or two (feedback 13/12: tooltips almost never). It comes after a
// moment under the pointer, at once from the keyboard (Tab), at once
// from one to the next; it goes with the pointer, a press, Esc, a
// scroll. None on touch, none on a control that is off. Its shortcut,
// if it has one (data-tip-keys), beside the name, grey. A title cut
// shows itself whole (data-tip-cut). Screen readers
// have the control's own name: the tip is hidden from them.
export const tipDelay = 500;
// warm: a tip gone less than this ago, the next comes at once
const warm = 400;

// in: where it is drawn, the open dialog its control is in (a modal
// dialog is drawn over the page: a tip under it was never seen, audit
// 15/12), else the page
type Shown = {
  text: string;
  keys?: string;
  at: DOMRect;
  side?: Side;
  in: Element;
};
type Place = { left: number; top: number };
// Side is where a tip goes (data-tip-side): under its control, above it
// (the chat's mode, over the box written in), at its right (a chat's
// title, over no other chat); where there is no room, the other way.
export type Side = "below" | "above" | "right";

// tipOf is the control with a tip the event is in, if any.
export function tipOf(e: Event): HTMLElement | null {
  const el =
    e.target instanceof Element
      ? e.target.closest<HTMLElement>("[data-tip]")
      : null;
  return el && el.dataset.tip && !el.matches(":disabled") ? el : null;
}

// placed: where the tip of a control at r goes: under it, centred; above
// it where there is no room under.
export function placed(
  r: DOMRect,
  w: number,
  h: number,
  side: Side = "below",
): Place {
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const clamp = (v: number, max: number) => Math.min(Math.max(v, 8), max - 8);
  if (side === "right" && r.right + 8 + w <= vw - 8)
    return {
      left: r.right + 8,
      top: clamp(r.top + (r.height - h) / 2, vh - h),
    };
  const room = { below: r.bottom + 6 + h <= vh - 8, above: r.top - 6 - h >= 8 };
  const above = side === "above" ? room.above || !room.below : !room.below;
  return {
    left: clamp(r.left + r.width / 2 - w / 2, vw - w),
    top: above ? r.top - 6 - h : r.bottom + 6,
  };
}

// uncut: a tip shown only when its text is cut (data-tip-cut: a chat's
// title, faded at its end) is shown only then; any other, always.
export function uncut(el: HTMLElement): boolean {
  if (!("tipCut" in el.dataset)) return true;
  const text = el.querySelector<HTMLElement>("[data-cut]") ?? el;
  return text.scrollWidth > text.clientWidth;
}

export function Tips() {
  const [tip, setTip] = useState<Shown>();
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let timer = 0;
    let target: HTMLElement | null = null;
    let gone = 0;
    let watch = 0;
    const hide = () => {
      clearTimeout(timer);
      clearInterval(watch);
      if (target) gone = Date.now();
      target = null;
      setTip(undefined);
    };
    const show = (el: HTMLElement) => {
      if (target !== el || !el.isConnected) return;
      if (!uncut(el)) return;
      const text = el.dataset.tip!;
      // while shown, its control as it was: gone (Stop become Send), off,
      // its name changed by what it did, the tip goes (audit 16/12)
      watch = window.setInterval(() => {
        if (
          !el.isConnected ||
          el.dataset.tip !== text ||
          el.matches(":disabled")
        )
          hide();
      }, 150);
      setTip({
        text,
        keys: el.dataset.tipKeys,
        // measured from its own place (data-tip-at: a chat's row, its
        // menu in it), else from itself
        at: (
          el.closest<HTMLElement>("[data-tip-at]") ?? el
        ).getBoundingClientRect(),
        side: el.dataset.tipSide as Side | undefined,
        in: el.closest("dialog[open]") ?? document.body,
      });
    };
    const arm = (el: HTMLElement, now: boolean) => {
      if (target === el) return;
      hide();
      target = el;
      if (now || Date.now() - gone < warm) show(el);
      else timer = window.setTimeout(() => show(el), tipDelay);
    };
    const over = (e: PointerEvent) => {
      if (e.pointerType === "touch") return;
      const el = tipOf(e);
      if (el) arm(el, false);
      else if (target) hide();
    };
    const out = (e: PointerEvent) => {
      if (!e.relatedTarget && target) hide(); // out of the window
    };
    const focus = (e: FocusEvent) => {
      const el = tipOf(e);
      // from the keyboard only: a click's focus has the pointer's tip
      if (el && "keys" in document.documentElement.dataset) arm(el, true);
    };
    const blur = (e: FocusEvent) => {
      if (target && tipOf(e) === target) hide();
    };
    // a key pressed acts (a shortcut, Enter on the control): the tip
    // may say what is not so any more; Tab moves to the next one, a
    // modifier alone is a shortcut begun
    const key = (e: KeyboardEvent) => {
      if (!target || e.key === "Tab") return;
      if (["Shift", "Control", "Alt", "Meta"].includes(e.key)) return;
      hide();
    };
    const listen: [EventTarget, string, EventListener][] = [
      [document, "pointerover", over as EventListener],
      [document, "pointerout", out as EventListener],
      [document, "pointerdown", hide],
      [document, "focusin", focus as EventListener],
      [document, "focusout", blur as EventListener],
      [document, "keydown", key as EventListener],
      [window, "scroll", hide],
      [window, "blur", hide],
      [window, "resize", hide],
    ];
    for (const [on, kind, f] of listen) on.addEventListener(kind, f, true);
    return () => {
      clearTimeout(timer);
      clearInterval(watch);
      for (const [on, kind, f] of listen) on.removeEventListener(kind, f, true);
    };
  }, []);
  // drawn: kept in the window, its sides 8px in at least
  useLayoutEffect(() => {
    const el = box.current;
    if (!el || !tip) return;
    // placed once drawn: its own height (a meaning takes two lines)
    const p = placed(tip.at, el.offsetWidth, el.offsetHeight, tip.side);
    el.style.left = `${p.left}px`;
    el.style.top = `${p.top}px`;
  }, [tip]);
  if (!tip) return null;
  return createPortal(
    <div
      ref={box}
      className={"tip" + (tip.side === "right" ? " tip-line" : "")}
      aria-hidden="true"
    >
      {tip.text}
      {tip.keys && <span className="tip-keys">{tip.keys}</span>}
    </div>,
    tip.in,
  );
}
