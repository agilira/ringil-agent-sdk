import { describe, expect, it } from "vitest";
import { shownBeside } from "../src/Attach";
import { categoryOf } from "../src/category";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { OfficeSkeleton, saidOf } from "../src/OfficeView";

describe("an Office file's page", () => {
  it("is heard only in what is of its kind", () => {
    for (const x of [null, 1, "a", {}, { ringilOffice: 1 }])
      expect(saidOf(x)).toBeNull();
    expect(
      saidOf({
        ringilOffice: {
          sheets: [{ name: "A", at: 0 }, { name: 1, at: 1 }, null],
          sheet: "0",
          scale: -1,
          ready: "yes",
          failed: true,
          other: 1,
        },
      }),
    ).toEqual({ sheets: [{ name: "A", at: 0 }], failed: true });
  });
  it("gives a link to open out of the app, no other", () => {
    const link = (l: unknown) => saidOf({ ringilOffice: { link: l } })?.link;
    expect(link("https://agilira.com")).toBe("https://agilira.com");
    for (const l of ["javascript:alert(1)", "file:///etc/passwd", "/x", 1])
      expect(link(l)).toBeUndefined();
  });
  it("never lists sheets without end, nor a name of a page's length", () => {
    const said = saidOf({
      ringilOffice: {
        sheets: Array.from({ length: 9999 }, (_, at) => ({
          name: "x".repeat(5000),
          at,
        })),
      },
    });
    expect(said?.sheets).toHaveLength(500);
    expect(said?.sheets?.[0].name).toHaveLength(100);
  });
});

describe("until it is drawn", () => {
  it("shows the shape of its kind, and says it is loading", () => {
    for (const [name, shape] of [
      ["a.docx", "page"],
      ["B.XLSM", "grid"],
      ["c.pptx", "slide"],
      ["PDF", "page"],
    ]) {
      const html = renderToString(createElement(OfficeSkeleton, { name }));
      expect(html).toContain("office-skeleton-" + shape);
      expect(html).toContain('role="status"');
    }
  });
});

describe("a file sent", () => {
  it("opens beside the chat when it is a PDF or an Office file", () => {
    expect(shownBeside({ type: "document" })).toBe(true);
    for (const name of ["a.pdf", "a.DOCX", "a.xlsx", "a.pptm"])
      expect(shownBeside({ type: "file", name })).toBe(true);
    for (const name of ["a.doc", "a.zip", "docx", ""])
      expect(shownBeside({ type: "file", name })).toBe(false);
    expect(shownBeside({ type: "folder", name: "a.docx" })).toBe(false);
  });
  it("is sorted as its kind", () => {
    expect(categoryOf({ kind: "office", path: "a.xlsm" })).toBe("data");
    expect(categoryOf({ kind: "office", path: "a.docm" })).toBe("document");
    expect(categoryOf({ kind: "office", path: "a.pptm" })).toBe("document");
  });
});
