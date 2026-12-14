import { describe, expect, it } from "vitest";
import { watchKeys } from "../src/keys";

// target keeps its listeners by type, phase and function, as a browser
// does (Node's EventTarget forgets the capture phase on removal)
function target() {
  const kept = new Set<string>();
  const fns = new Map<string, (e: Event) => void>();
  const id = (t: string, f: unknown, c: unknown) =>
    `${t}|${c === true}|${[...fns.values()].indexOf(f as never)}`;
  return {
    addEventListener(t: string, f: (e: Event) => void, c?: boolean) {
      fns.set(t, f);
      kept.add(id(t, f, c));
    },
    removeEventListener(t: string, f: (e: Event) => void, c?: boolean) {
      kept.delete(id(t, f, c));
    },
    dispatchEvent(e: Event) {
      const f = fns.get(e.type);
      if (f && kept.has(id(e.type, f, true))) f(e);
      return true;
    },
  };
}

const key = (k: string) => Object.assign(new Event("keydown"), { key: k });

describe("watchKeys", () => {
  it("marks the page on Tab only, and the pointer clears it", () => {
    const root = { dataset: {} as DOMStringMap };
    const on = target();
    const stop = watchKeys(root, on as unknown as EventTarget);
    on.dispatchEvent(key("a"));
    expect("keys" in root.dataset).toBe(false); // typing is no navigating
    on.dispatchEvent(key("Tab"));
    expect("keys" in root.dataset).toBe(true);
    on.dispatchEvent(key("b"));
    expect("keys" in root.dataset).toBe(true); // typing keeps it
    on.dispatchEvent(new Event("pointerdown"));
    expect("keys" in root.dataset).toBe(false);
    stop();
    on.dispatchEvent(key("Tab"));
    expect("keys" in root.dataset).toBe(false);
  });
});
