import { describe, expect, it } from "vitest";
import { altAction, altKeys, watchKeys } from "../src/keys";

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
  it("marks the page on an arrow too: a menu opened with the mouse, gone through with the keys (17/12)", () => {
    const root = { dataset: {} as DOMStringMap };
    const on = target();
    const stop = watchKeys(root, on as unknown as EventTarget);
    on.dispatchEvent(key("ArrowDown"));
    expect("keys" in root.dataset).toBe(true);
    on.dispatchEvent(new Event("pointerdown"));
    expect("keys" in root.dataset).toBe(false);
    stop();
  });

  it("marks the page on Tab, not on typing, and the pointer clears it", () => {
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

describe("altAction", () => {
  const press = (
    code: string,
    mods: Partial<
      Record<"altKey" | "ctrlKey" | "metaKey" | "shiftKey", boolean>
    > = {},
  ) => ({
    code,
    altKey: false,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    ...mods,
  });
  it("gives the window's keys, Alt and one more", () => {
    expect(altAction(press("KeyB", { altKey: true }), false)).toBe("sidebar");
    expect(altAction(press("Digit1", { altKey: true }), false)).toBe("chat");
    expect(altAction(press("Digit2", { altKey: true }), false)).toBe("creator");
    expect(altAction(press("ArrowLeft", { altKey: true }), false)).toBe("back");
    expect(altAction(press("ArrowRight", { altKey: true }), false)).toBe(
      "forward",
    );
  });
  it("takes no other key, nor one with more modifiers", () => {
    expect(altAction(press("KeyB"), false)).toBeUndefined();
    expect(altAction(press("KeyC", { altKey: true }), false)).toBeUndefined();
    expect(
      altAction(press("KeyB", { altKey: true, ctrlKey: true }), false),
    ).toBeUndefined();
    expect(
      altAction(press("ArrowLeft", { altKey: true, shiftKey: true }), false),
    ).toBeUndefined();
  });
  it("on the Mac goes with ⌘, its Option left to the text it writes", () => {
    const mac = (code: string, m: object) => altAction(press(code, m), true);
    expect(mac("BracketLeft", { metaKey: true })).toBe("back");
    expect(mac("BracketRight", { metaKey: true })).toBe("forward");
    expect(mac("KeyB", { metaKey: true })).toBe("sidebar");
    expect(mac("Digit2", { metaKey: true })).toBe("creator");
    expect(mac("ArrowLeft", { altKey: true })).toBeUndefined();
    expect(mac("KeyB", { altKey: true })).toBeUndefined();
    expect(mac("Digit1", { altKey: true })).toBeUndefined();
    expect(
      altAction(press("BracketLeft", { metaKey: true }), false),
    ).toBeUndefined();
  });
  it("writes each as the tooltips show it", () => {
    expect(altKeys("sidebar", false)).toBe("Alt+B");
    expect(altKeys("back", false)).toBe("Alt+←");
    expect(altKeys("creator", true)).toBe("⌘2");
    expect(altKeys("forward", true)).toBe("⌘]");
  });
});
