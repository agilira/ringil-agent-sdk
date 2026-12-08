import { describe, expect, it } from "vitest";
import { safeName } from "../src/NewProjectDialog";

// A dropped file's name is one the server takes on every system.
describe("safeName", () => {
  it("keeps a good name", () =>
    expect(safeName("menu 2026.png")).toBe("menu 2026.png"));
  it("replaces what Windows refuses", () =>
    expect(safeName('a:b<c>"d|e?f*.png')).toBe("a_b_c__d_e_f_.png"));
  it("drops dots and spaces at the end", () =>
    expect(safeName("note. . ")).toBe("note"));
  it("never leaves a device name", () => {
    expect(safeName("CON.txt")).toBe("_CON.txt");
    expect(safeName("lpt1")).toBe("_lpt1");
  });
  it("never leaves nothing", () => expect(safeName("...")).toBe("_"));
});
