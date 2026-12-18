import { describe, expect, it } from "vitest";
import { hexIn, hexOf, hsvOf, palette } from "../src/docpalette";

describe("a custom colour", () => {
  it("goes to hue, saturation and brightness and back unchanged", () => {
    for (const c of [
      "#000000",
      "#ffffff",
      "#338ced",
      ...palette.flatMap((p) => [p.text, p.highlight]),
    ])
      expect(hexOf(hsvOf(c))).toBe(c);
  });

  it("reads a code as written: with its # or not, three digits or six", () => {
    expect(hexIn("#338CED")).toBe("#338ced");
    expect(hexIn("338ced")).toBe("#338ced");
    expect(hexIn(" #abc ")).toBe("#aabbcc");
    expect(hexIn("#12345")).toBeNull();
    expect(hexIn("blue")).toBeNull();
  });
});
