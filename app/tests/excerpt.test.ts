import { describe, expect, it } from "vitest";
import { excerpt } from "../src/ui";

describe("excerpt", () => {
  it("keeps a short text, its spaces made one", () => {
    expect(excerpt("a  brief\n\nfor the bar", 240)).toBe("a brief for the bar");
  });
  it("cuts a long one at a word, within the bound", () => {
    const long = "word ".repeat(100);
    const out = excerpt(long, 240);
    expect(out.length).toBeLessThanOrEqual(241);
    expect(out.endsWith("word…")).toBe(true);
  });
  it("cuts a text without spaces where the bound is", () => {
    expect(excerpt("x".repeat(300), 240)).toBe("x".repeat(240) + "…");
  });
});
