import { describe, expect, it } from "vitest";
import {
  afterClose,
  dropAt,
  moveTab,
  openDocs,
  tabNames,
} from "../src/canvastabs";
import type { Artifact } from "../src/types";

const doc = (id: string, path: string, title = "") =>
  ({
    id,
    path,
    title: title || path.split("/").pop()!.replace(/\.md$/, ""),
  }) as Artifact;

// T3 #6-#9 (Antonio 19/12: an X on each tab; closing is not deleting):
// the tabs a Canvas shows are its work's documents but those closed,
// the one it shows always among them
describe("openDocs", () => {
  const docs = [doc("a", "/l/a.md"), doc("b", "/l/b.md"), doc("c", "/l/c.md")];
  it("leaves out the closed", () => {
    expect(openDocs(docs, new Set(["b"]), "a").map((d) => d.id)).toEqual([
      "a",
      "c",
    ]);
  });
  it("keeps the one shown, closed or not (opened again: #8)", () => {
    expect(openDocs(docs, new Set(["b"]), "b").map((d) => d.id)).toEqual([
      "a",
      "b",
      "c",
    ]);
  });
  it("with none closed, all", () => {
    expect(openDocs(docs, new Set(), "c")).toHaveLength(3);
  });
});

// #5, #7: what follows a tab closed
describe("afterClose", () => {
  it("the only tab: the Canvas closes", () => {
    expect(afterClose(["a"], "a", "a")).toEqual({ exit: true });
  });
  it("one not shown: the one shown stays", () => {
    expect(afterClose(["a", "b", "c"], "a", "b")).toEqual({ show: "b" });
    expect(afterClose(["a", "b", "c"], "c", "a")).toEqual({ show: "a" });
  });
  it("the one shown: its right neighbour", () => {
    expect(afterClose(["a", "b", "c"], "b", "b")).toEqual({ show: "c" });
  });
  it("the one shown, last: its left neighbour", () => {
    expect(afterClose(["a", "b", "c"], "c", "c")).toEqual({ show: "b" });
  });
  it("one no longer there: nothing but the one shown", () => {
    expect(afterClose(["a", "b"], "x", "a")).toEqual({ show: "a" });
  });
});

// #14: two tabs of one name told apart by their folders
describe("tabNames", () => {
  it("is each one's title", () => {
    const n = tabNames([doc("a", "/l/Uno.md"), doc("b", "/l/Due.md")]);
    expect([n.get("a"), n.get("b")]).toEqual(["Uno", "Due"]);
  });
  it("two of one title: each with its folder", () => {
    const n = tabNames([
      doc("a", "/w/bozze/note.md"),
      doc("b", "/w/finali/note.md"),
      doc("c", "/w/finali/altro.md"),
    ]);
    expect([n.get("a"), n.get("b"), n.get("c")]).toEqual([
      "note · bozze",
      "note · finali",
      "altro",
    ]);
  });
  it("by case alone too, Windows paths too", () => {
    const n = tabNames([
      doc("a", "C:\\w\\x\\Note.md", "Note"),
      doc("b", "C:\\w\\y\\note.md", "note"),
    ]);
    expect([n.get("a"), n.get("b")]).toEqual(["Note · x", "note · y"]);
  });
});

// T3 #20 (Antonio 19/12: tabs are dragged): where a tab dragged lands,
// by the others' middles, and the order it makes
describe("dropAt", () => {
  // three tabs 100 wide, side by side: middles at 50, 150, 250
  const mids = [50, 150, 250];
  it("is the place the pointer is before the middle of", () => {
    expect(dropAt(mids, 0, 10)).toBe(0);
    expect(dropAt(mids, 0, 160)).toBe(1);
    expect(dropAt(mids, 0, 260)).toBe(2);
    expect(dropAt(mids, 2, 40)).toBe(0);
    expect(dropAt(mids, 2, 140)).toBe(1);
    expect(dropAt(mids, 1, 150)).toBe(1);
  });
});

describe("moveTab", () => {
  it("puts the tab at its new place, the others in order", () => {
    expect(moveTab(["a", "b", "c"], "a", 2)).toEqual(["b", "c", "a"]);
    expect(moveTab(["a", "b", "c"], "c", 0)).toEqual(["c", "a", "b"]);
    expect(moveTab(["a", "b", "c"], "b", 1)).toEqual(["a", "b", "c"]);
  });
  it("past the ends stays at them; one unknown changes nothing", () => {
    expect(moveTab(["a", "b"], "a", 5)).toEqual(["b", "a"]);
    expect(moveTab(["a", "b"], "b", -1)).toEqual(["b", "a"]);
    expect(moveTab(["a", "b", "c", "d"], "d", -1)).toEqual([
      "d",
      "a",
      "b",
      "c",
    ]);
    expect(moveTab(["a", "b"], "x", 0)).toEqual(["a", "b"]);
  });
});
