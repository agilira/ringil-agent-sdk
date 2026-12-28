// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { Working } from "../src/Working";

(globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
let root: Root;
let box: HTMLElement;
beforeEach(() => {
  vi.useFakeTimers();
  box = document.createElement("div");
  root = createRoot(box);
});
afterEach(() => {
  act(() => root.unmount());
  vi.useRealTimers();
});
const show = (key: string, words = key) =>
  act(() => root.render(<Working now={{ key, words }} />));
const pass = (ms: number) => act(() => vi.advanceTimersByTime(ms));
const now = () => box.querySelector('[role="status"]')?.textContent;

it("keeps what it says long enough to be read, then goes to the last", () => {
  show("Thinking");
  pass(100);
  show("Reading a");
  pass(100);
  show("Reading b");
  expect(now()).toBe("Thinking");
  pass(700);
  expect(now()).toBe("Reading b");
  expect(box.querySelector(".working-out")?.textContent).toBe("Thinking");
});
it("counts up at once, without moving", () => {
  show("make", "1 of 8");
  show("make", "2 of 8");
  expect(now()).toBe("2 of 8");
  expect(box.querySelector(".working-out")).toBeNull();
});
it("says the seconds of a long step only, from its start", () => {
  show("Writing");
  pass(9500);
  expect(box.querySelector(".working-time")).toBeNull();
  pass(2000);
  expect(box.querySelector(".working-time")?.textContent).toBe("· 11 s");
  show("Editing");
  pass(1000);
  expect(now()).toBe("Editing");
  expect(box.querySelector(".working-time")).toBeNull();
});

it("says a long thinking otherwise", () => {
  act(() =>
    root.render(
      <Working now={{ key: "think", words: "Thinking", later: "Working" }} />,
    ),
  );
  expect(now()).toBe("Thinking");
  pass(11000);
  expect(now()).toBe("Working");
  // what goes is what was read, never the words before
  show("Writing");
  pass(700);
  expect(box.querySelector(".working-out")?.textContent).toBe("Working");
});

it("waits for the person without light nor seconds", () => {
  act(() =>
    root.render(
      <Working now={{ key: "wait", words: "Waiting", still: true }} />,
    ),
  );
  expect(vi.getTimerCount()).toBe(0);
  pass(12000);
  expect(box.querySelector(".lit")).toBeNull();
  expect(box.querySelector(".working-time")).toBeNull();
});
