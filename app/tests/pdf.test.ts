import { describe, expect, it } from "vitest";
import { ApiError } from "../src/api";
import {
  edge,
  gap,
  layOut,
  placeAt,
  scrollOf,
  sharp,
  trueSize,
  whyNotPdf,
} from "../src/pdf";
import { paper, paperScale } from "../src/pdfprint";
import { nearest } from "../src/pdftext";
import { linkOf } from "../src/PdfView";

const a4 = { width: 595, height: 842 };
const a5 = { width: 420, height: 595 };
const wide = { width: 842, height: 595 };

describe("a PDF's pages", () => {
  it("are as wide as the room, never larger than they are", () => {
    const narrow = layOut([a4, a5], 400 + 2 * edge);
    for (const [i, size] of [a4, a5].entries())
      expect(narrow.scales[i] * size.width).toBeCloseTo(400);
    expect(layOut([a4], 5000).scales).toEqual([trueSize]);
  });

  it("follow one another in whole pixels", () => {
    const l = layOut([a4, wide, a5], 700);
    expect(l.tops[0]).toBe(edge);
    expect(l.tops[1]).toBe(edge + l.heights[0] + gap);
    expect(l.tops[2]).toBe(l.tops[1] + l.heights[1] + gap);
    expect(l.heights.every(Number.isInteger)).toBe(true);
  });

  it("keep the person's place as the room changes", () => {
    const sizes = Array.from({ length: 2000 }, (_, i) => (i % 3 ? a4 : wide));
    const small = layOut(sizes, 480);
    const large = layOut(sizes, 1400);
    const place = placeAt(small, small.tops[1234] + small.heights[1234] / 2);
    expect(place.page).toBe(1234);
    expect(placeAt(large, scrollOf(large, place))).toMatchObject({
      page: 1234,
      part: expect.closeTo(0.5, 2),
    });
    // the top stays the top; a file now shorter, its last page
    expect(scrollOf(large, placeAt(small, 0))).toBeLessThanOrEqual(0);
    const short = layOut([a4, a4], 480);
    expect(scrollOf(short, place)).toBeGreaterThan(short.tops[1]);
  });

  it("are drawn for the screen's density, within a bound", () => {
    expect(sharp(a4, 1, 2)).toBe(2);
    expect(sharp(a4, 1, 0.5)).toBe(1);
    const poster = { width: 7000, height: 10000 };
    const s = sharp(poster, 1, 3);
    expect(s * s * poster.width * poster.height).toBeLessThanOrEqual(
      16_700_001,
    );
    const strip = { width: 100, height: 14400 };
    expect(sharp(strip, 4, 3) * strip.height).toBeLessThanOrEqual(16_001);
  });
});

describe("a PDF not shown", () => {
  it("says why in the app's words", () => {
    const named = (name: string) => Object.assign(new Error("x"), { name });
    expect(whyNotPdf(named("PasswordException"))).toBe("pdfPassword");
    expect(whyNotPdf(named("InvalidPDFException"))).toBe("pdfBroken");
    expect(whyNotPdf(new ApiError(404, "X", ""))).toBe("artifactGone");
    expect(whyNotPdf(new ApiError(400, "ARTIFACT_INPUT", ""))).toBe(
      "tooLargeToShow",
    );
    // an engine that does not start: an old window, a file not loaded
    expect(whyNotPdf(new SyntaxError("x"))).toBe("officeFailed");
    expect(whyNotPdf(undefined)).toBe("officeFailed");
  });
});

describe("a PDF printed", () => {
  it("has a sheet of each of its sizes, none of the app's margins", () => {
    const css = paper([a5, wide, a5]);
    expect(css.match(/@page/g)).toHaveLength(3); // the first, then each size
    expect(css).toContain("size: 420pt 595pt; margin: 0;");
    expect(css).toContain("size: 842pt 595pt; margin: 0;");
  });

  it("is drawn at 300 to the inch, a long one less", () => {
    expect([1, 100, 2000].map((n) => paperScale(n) * 72)).toEqual([
      300, 200, 150,
    ]);
  });
});

describe("a PDF's text", () => {
  it("is the nearest to the pointer, its line before the next", () => {
    const box = (left: number, top: number, width: number) => ({
      left,
      top,
      right: left + width,
      bottom: top + 10,
    });
    // a short line, a long one under it, another column beside
    const boxes = [box(0, 0, 50), box(0, 14, 200), box(300, 0, 200)];
    expect(nearest(boxes, { x: 70, y: 5 })).toBe(0);
    expect(nearest(boxes, { x: 90, y: 13 })).toBe(1);
    expect(nearest(boxes, { x: 290, y: 5 })).toBe(2);
    // between two paragraphs, never the column beside
    const gap = [box(0, 0, 200), box(0, 22, 200), box(230, 11, 200)];
    expect(nearest(gap, { x: 190, y: 16 })).toBeLessThan(2);
    expect(nearest([], { x: 0, y: 0 })).toBe(-1);
  });
});

describe("a PDF's links", () => {
  const view = {
    width: 200,
    height: 100,
    convertToViewportPoint: (x: number, y: number) => [x, 100 - y],
  };
  const rect = [20, 60, 120, 80];

  it("lie over their words", () => {
    expect(
      linkOf({ subtype: "Link", rect, url: "https://a.it/" }, view)?.style,
    ).toEqual({ left: "10%", top: "20%", width: "50%", height: "20%" });
  });

  it("lead to a site, a mail or a page, never to a script or a file", () => {
    const link = (a: object) => linkOf({ subtype: "Link", rect, ...a }, view);
    expect(link({ url: "mailto:a@b.it" })).toHaveProperty("url");
    expect(link({ dest: "capitolo" })).toHaveProperty("dest", "capitolo");
    expect(link({ url: "javascript:alert(1)" })).toBeUndefined();
    expect(link({ url: "file:///etc/passwd" })).toBeUndefined();
    expect(link({ action: "Print" })).toBeUndefined();
    // a form's button: to a site alone
    expect(link({ subtype: "Widget", url: "https://a.it" })).toBeDefined();
    expect(link({ subtype: "Widget", dest: "capitolo" })).toBeUndefined();
  });

  it("handles degenerate page sizes and empty print sizes safely", () => {
    expect(Number.isFinite(sharp({ width: 0, height: 0 }, 1, 2))).toBe(true);
    expect(paper([])).toBe("");
    const l = layOut([a4, wide], 700);
    expect(scrollOf(l, { page: -2, part: 0 })).toBe(l.tops[0]);
    expect(scrollOf(l, { page: 1.7, part: 0 })).toBe(l.tops[1]);
    expect(
      scrollOf({ tops: [], heights: [], scales: [] }, { page: 0, part: 0 }),
    ).toBe(0);
  });
});
