import { describe, expect, it } from "vitest";
import {
  keptSaid,
  copyChanged,
  copyIn,
  movedIDs,
  movedTo,
  type KeptWork,
} from "../src/chatmove";
import type { Artifact } from "../src/types";

const t = (k: string) =>
  ({
    keptExists: "{title}: exists.",
    keptBusy: "{title}: busy.",
    keptNoFolder: "{title}: no folder.",
    keptFailed: "{title}: failed.",
  })[k] ?? k;

// 16/12: a chat moved, the works that stayed are said by their title
describe("a chat moved", () => {
  it("says each work that stayed, and why", () => {
    const kept: KeptWork[] = [
      { title: "Café", folder: "/a", reason: "exists" },
      { title: "Post", folder: "/b", reason: "busy" },
    ];
    expect(keptSaid(kept, t)).toBe("Café: exists. Post: busy.");
    expect(keptSaid([], t)).toBe("");
  });
  it("finds the file shown at its new place, by where it was", () => {
    const was = { id: "old", path: "/w/cafe/index.html" } as Artifact;
    const list = [
      { id: "x", path: "/p/x.md" },
      { id: "new", path: "/p/cafe/index.html", before: [was.path] },
    ] as Artifact[];
    expect(movedTo(list, was)).toBe("new");
    expect(movedTo(list, undefined)).toBe("");
    expect(movedTo([list[0]], was)).toBe("");
  });
});

describe("files moved by a command", () => {
  const at = (id: string, path: string, before?: string[]) =>
    ({ id, path, before }) as Artifact;
  it("gives the new ID of each that moved, and of no other", () => {
    const was = [at("1", "/w/a"), at("2", "/w/b"), at("3", "/w/c")];
    const now = [at("9", "/w/d/a", ["/w/a"]), at("2", "/w/b", ["/w/a"])];
    expect(movedIDs(was, now)).toEqual({ "1": "9" });
    expect(movedIDs([], now)).toEqual({});
  });
});

describe("copyIn", () => {
  const at = (id: string, copy_of?: string, state?: Artifact["state"]) =>
    ({ id, copy_of, state, path: "/w/" + id }) as Artifact;
  it("is the copy of the file sent, unless it was taken away", () => {
    const list = [at("o"), at("c", "/sent/a.pdf", "present")];
    expect(copyIn(list, "/sent/a.pdf")).toBe("c");
    expect(copyIn(list, "/sent/b.pdf")).toBe("");
    expect(copyIn([at("c", "/sent/a.pdf", "missing")], "/sent/a.pdf")).toBe("");
  });
});

describe("copyChanged", () => {
  const at = (id: string, updated: string, copy_of?: string) =>
    ({ id, updated, copy_of, path: "/w/" + id }) as Artifact;
  it("is the copy new or changed of the file sent, and no other", () => {
    const copy = at("c", "1", "/sent/a.xlsx");
    const other = at("o", "1");
    expect(copyChanged([], [other, copy], "/sent/a.xlsx")).toBe("c");
    expect(copyChanged([copy], [copy], "/sent/a.xlsx")).toBe("");
    expect(
      copyChanged([copy], [{ ...copy, updated: "2" }], "/sent/a.xlsx"),
    ).toBe("c");
    expect(copyChanged([], [other, copy], "/sent/b.xlsx")).toBe("");
  });
});
