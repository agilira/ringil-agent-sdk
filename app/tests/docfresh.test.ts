import { describe, expect, it } from "vitest";
import { leftFor, placeholdersOf, stillShown } from "../src/docfresh";

const h = (empty = true) => ({ kind: "heading" as const, empty });
const p = (empty = true) => ({ kind: "paragraph" as const, empty });

// T3 (Antonio 19/12): a document new or empty says what goes where, as a
// form's placeholders: "Title" on its empty title at the top, "Start
// writing" on its empty first line under it; they are no text, gone as
// soon as something is written, back when it is emptied.
describe("placeholdersOf", () => {
  it("a new document: Title, then Start writing", () => {
    expect(placeholdersOf([h(), p()])).toEqual(["title", "start"]);
  });
  it("its title written: Start writing alone", () => {
    expect(placeholdersOf([h(false), p()])).toEqual([undefined, "start"]);
  });
  it("its text begun: Title alone, if still empty", () => {
    expect(placeholdersOf([h(), p(false)])).toEqual(["title", undefined]);
  });
  it("more lines under it: none under its title", () => {
    expect(placeholdersOf([h(false), p(), p()])).toEqual([
      undefined,
      undefined,
      undefined,
    ]);
  });
  it("an empty document of one line: Start writing", () => {
    expect(placeholdersOf([p()])).toEqual(["start"]);
  });
  it("a document written: none", () => {
    expect(placeholdersOf([p(false), h()])).toEqual([undefined, undefined]);
  });
});

// a page gone stands for the next while it loads: only just gone
describe("stillShown", () => {
  it("only just gone", () => {
    expect(stillShown(100, 100)).toBe(true);
    expect(stillShown(100, 100 + leftFor - 1)).toBe(true);
    expect(stillShown(100, 100 + leftFor)).toBe(false);
    expect(stillShown(100, 99)).toBe(false);
  });
});
