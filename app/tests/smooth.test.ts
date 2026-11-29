import { describe, expect, it } from "vitest";
import { cutAt, splitStable, step } from "../src/smooth";

describe("step", () => {
  it("shows a tenth of what is left each frame, never less than two", () => {
    expect(step(1)).toBe(2);
    expect(step(15)).toBe(2);
    expect(step(300)).toBe(30);
  });
});

describe("cutAt", () => {
  it("never stops inside an emoji", () => {
    const t = "a😀b";
    expect(cutAt(t, 2)).toBe(3);
    expect(cutAt(t, 1)).toBe(1);
    expect(cutAt(t, 99)).toBe(4);
  });
});

const cut = (t: string) => {
  const s = splitStable(t);
  return [s.head, s.tail, s.open];
};

describe("splitStable", () => {
  it("cuts at the last blank line before a block of its own", () => {
    expect(cut("one\n\ntwo\n\nthr")).toEqual(["one\n\ntwo", "thr", false]);
  });
  it("keeps everything in the tail before a blank line", () => {
    expect(cut("growing")).toEqual(["", "growing", false]);
  });
  it("never cuts inside a block of code still open, ``` or ~~~", () => {
    expect(cut("intro\n\n```go\nf()\n\ng")).toEqual([
      "intro",
      "```go\nf()\n\ng",
      true,
    ]);
    expect(cut("a\n\n~~~py\nx=1\n\ny=2")).toEqual([
      "a",
      "~~~py\nx=1\n\ny=2",
      true,
    ]);
  });
  it("is not fooled by ``` in the middle of a line", () => {
    expect(cut("Use ``` to fence.\n\n```js\nf()\n\ng()\n```\n\nend")).toEqual([
      "Use ``` to fence.\n\n```js\nf()\n\ng()\n```",
      "end",
      false,
    ]);
  });
  it("closes a fence only with as many of the same marks", () => {
    expect(cut("````\n```\n\nx\n````\n\nend")).toEqual([
      "````\n```\n\nx\n````",
      "end",
      false,
    ]);
  });
  it("never cuts a list or an indented part of an item", () => {
    expect(cut("- a\n\n- b")).toEqual(["", "- a\n\n- b", false]);
    expect(cut("1. item\n\n    more")).toEqual([
      "",
      "1. item\n\n    more",
      false,
    ]);
  });
});
