import { useCallback, useEffect, useRef, useState } from "react";

// reducedMotion: the person asked for less movement, now.
const reducedMotion = () =>
  typeof matchMedia === "function" &&
  matchMedia("(prefers-reduced-motion: reduce)").matches;

// useSmoothText shows a text that arrives in bursts (a model streams it
// in uneven pieces) at an even pace: one step each frame, a tenth of what
// is still to show and never less than two characters, so it never falls
// far behind and never stops and starts. A text that does not continue
// the one shown is shown whole; with less movement asked, all at once.
// Only its owner renders each frame: keep it in a small component.
export function useSmoothText(full: string): string {
  const [shown, setShown] = useState(full);
  const target = useRef(full);
  const at = useRef(full.length);
  const frame = useRef(0);
  const tick = useCallback(() => {
    const text = target.current;
    at.current = cutAt(text, at.current + step(text.length - at.current));
    setShown(text.slice(0, at.current));
    frame.current = at.current < text.length ? requestAnimationFrame(tick) : 0;
  }, []);
  useEffect(() => {
    const before = target.current.slice(0, at.current);
    target.current = full;
    if (!full || reducedMotion() || !full.startsWith(before)) {
      cancelAnimationFrame(frame.current);
      frame.current = 0;
      at.current = full.length;
      setShown(full);
      return;
    }
    if (!frame.current && at.current < full.length)
      frame.current = requestAnimationFrame(tick);
  }, [full, tick]);
  useEffect(() => () => cancelAnimationFrame(frame.current), []);
  return shown;
}

// step is how many characters a frame shows, with left still to show.
export function step(left: number): number {
  return Math.max(2, Math.ceil(left / 10));
}

// cutAt is where a frame may stop in text, at or after want: never in
// the middle of a character made of two code units (an emoji).
export function cutAt(text: string, want: number): number {
  const at = Math.min(text.length, want);
  const c = text.charCodeAt(at - 1);
  return c >= 0xd800 && c <= 0xdbff ? Math.min(text.length, at + 1) : at;
}

// fence is a line opening or closing a block of code: ``` or ~~~, three
// or more, at most three spaces in.
const fence = /^ {0,3}(`{3,}|~{3,})/;
// continues: a line that carries on the block above (an indented line, a
// list's next item), so a blank line before it is no block's end.
const continues = /^(\s|[-*+]\s|\d+[.)]\s)/;

// splitStable cuts a text being written where its finished blocks end: a
// blank line outside a block of code, before a line that starts a block
// of its own. The head no longer changes (its Markdown is made once); the
// tail is still growing. open says the tail is inside a block of code.
export function splitStable(text: string): {
  head: string;
  tail: string;
  open: boolean;
} {
  const lines = text.split("\n");
  let inside: string | null = null; // the open fence's marks
  let cut = -1; // the line the tail starts at
  let blank = false;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].replace(/\r$/, "");
    const f = fence.exec(line)?.[1];
    if (inside) {
      if (f && f[0] === inside[0] && f.length >= inside.length) inside = null;
      blank = false;
      continue;
    }
    if (line.trim() === "") {
      blank = true;
      continue;
    }
    if (blank && i > 0 && !continues.test(line)) cut = i;
    blank = false;
    if (f) inside = f;
  }
  if (cut < 0) return { head: "", tail: text, open: inside !== null };
  return {
    head: lines.slice(0, cut).join("\n").trimEnd(),
    tail: lines.slice(cut).join("\n"),
    open: inside !== null,
  };
}
