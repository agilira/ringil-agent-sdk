import { describe, expect, it } from "vitest";
import { safeName, nameFor, folderName } from "../src/NewProjectDialog";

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

// 10/12: the name written by hand wins; none, the folder's.
describe("nameFor", () => {
  it("takes the folder's name when none is written", () => {
    expect(nameFor("", "", "/home/a/Menu estate/")).toBe("Menu estate");
    expect(folderName("C:\\Users\\a\\Logo")).toBe("Logo");
  });
  it("keeps a name written by hand", () =>
    expect(nameFor("Campagna", "", "/x/Menu")).toBe("Campagna"));
  it("keeps the name for a folder with none (/)", () =>
    expect(nameFor("Menu", "Menu", "/")).toBe("Menu"));
  it("follows the folder while the name is the folder's", () =>
    expect(nameFor("Menu", "Menu", "/x/Logo")).toBe("Logo"));
});
