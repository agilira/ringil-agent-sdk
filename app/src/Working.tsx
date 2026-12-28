// Working.tsx: the one line that says what the agent is doing, always the
// last thing of its answer (27/12, Antonio: over the images it left the
// screen, and the chat looked stuck)

import { useEffect, useRef, useState } from "react";
import type { Doing } from "./doing";

// held: what is said stays so long at least, or quick steps are a flicker.
const held = 700;
// long: from here on, how long it has been is said too.
const long = 10;

// useSteady is now, never changed sooner than held after its last change.
// One of the same key takes its words at once (a number going up).
export function useSteady(now: Doing): Doing {
  const [shown, setShown] = useState(now);
  const since = useRef(0);
  useEffect(() => {
    since.current = Date.now();
  }, [shown.key]);
  useEffect(() => {
    if (now.key === shown.key) {
      if (
        now.words !== shown.words ||
        now.later !== shown.later ||
        now.still !== shown.still
      )
        setShown(now);
      return;
    }
    const wait = held - (Date.now() - since.current);
    const id = setTimeout(() => setShown(now), Math.max(0, wait));
    return () => clearTimeout(id);
  }, [
    now.key,
    now.words,
    now.later,
    now.still,
    shown.key,
    shown.words,
    shown.later,
    shown.still,
  ]);
  return shown;
}

// useSeconds is how long key has been the same while active.
function useSeconds(key: string, active: boolean): number {
  const [at, setAt] = useState({ key, began: Date.now(), secs: 0 });
  if (at.key !== key) setAt({ key, began: Date.now(), secs: 0 });
  useEffect(() => {
    if (!active) return;
    const id = setInterval(
      () =>
        setAt((a) => ({
          ...a,
          secs: Math.floor((Date.now() - a.began) / 1000),
        })),
      1000,
    );
    return () => clearInterval(id);
  }, [key, active]);
  return active && at.key === key ? at.secs : 0;
}

export function Working({ now }: { now: Doing }) {
  const shown = useSteady(now);
  const secs = useSeconds(shown.key, !shown.still);
  const words = (secs >= long && shown.later) || shown.words;
  // the words before go as the new ones come, in one place
  const [line, setLine] = useState({ now: shown, text: words, old: "" });
  if (line.now.key !== shown.key)
    setLine({ now: shown, text: words, old: line.text });
  else if (line.text !== words || line.now.words !== shown.words)
    setLine((l) => ({ ...l, now: shown, text: words }));
  return (
    <div className="working">
      {line.old && (
        <span
          key={"was " + line.old + shown.key}
          className="working-words working-out"
          aria-hidden="true"
          onAnimationEnd={() => setLine((l) => ({ ...l, old: "" }))}
        >
          <span className="working-text">{line.old}</span>
        </span>
      )}
      <span key={shown.key} className="working-words">
        <span
          className={"working-text" + (shown.still ? "" : " lit")}
          role="status"
        >
          {words}
        </span>
        {/* for the eyes only: read out each second it is noise */}
        {secs >= long && !shown.still && (
          <span className="working-time" aria-hidden="true">
            · {secs} s
          </span>
        )}
      </span>
    </div>
  );
}
