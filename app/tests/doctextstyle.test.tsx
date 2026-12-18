import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  FontBox,
  StyleList,
  sectionsOf,
  styleKeys,
  targetOf,
} from "../src/DocTextStyle";
import type { FontList } from "../src/docfonts";

// 18/12, Antonio: the styles each as it looks, their keys beside them
describe("the styles' box", () => {
  const html = renderToStaticMarkup(
    <StyleList now="h1" canStyle onStyle={() => {}} />,
  );

  it("lists normal text and three headings, each with its keys, the one at the cursor checked", () => {
    for (const [i, l] of [
      "Normal text",
      "Heading 1",
      "Heading 2",
      "Heading 3",
    ].entries()) {
      expect(html).toContain(`>${l}</span>`);
      expect(html).toContain(`>${styleKeys(i)}</span>`);
    }
    expect(styleKeys(2)).toBe("Ctrl+Alt+2");
    expect(html).toMatch(/aria-checked="true"[^>]*>.*Heading 1/);
  });
});

// 18/12, Antonio: the typeface's box, the body's, the headings' and
// code's, each its typeface and its size; opened where the cursor is
describe("the typeface's box", () => {
  it("opens on the tab of the text at the cursor", () => {
    expect(targetOf({ style: "normal", code: false, codeBlock: false })).toBe(
      "body",
    );
    expect(targetOf({ style: "h2", code: false, codeBlock: false })).toBe(
      "headings",
    );
    expect(targetOf({ style: "normal", code: true, codeBlock: false })).toBe(
      "code",
    );
    expect(targetOf({ style: "normal", code: false, codeBlock: true })).toBe(
      "code",
    );
    const html = renderToStaticMarkup(<FontBox first="headings" />);
    expect(html).toMatch(/aria-selected="true"[^>]*>Headings</);
    expect(html).toContain(">Heading 1 size<");
    expect(html).toContain(">20 pt<"); // 5/3 of the body's 12
  });

  it("has the body's typeface and size", () => {
    const html = renderToStaticMarkup(<FontBox first="body" />);
    for (const l of ["Body", "Headings", "Code"])
      expect(html).toMatch(new RegExp(`role="tab"[^>]*>${l}<`));
    expect(html).toContain(">Google Sans</span>");
    expect(html).toContain(">12 pt<");
  });
});

describe("the typefaces' list", () => {
  const list: FontList = {
    system: [
      { name: "Google Sans", kind: "sans", source: "app" },
      { name: "Google Sans Code", kind: "mono", source: "app" },
      { name: "DejaVu Sans Mono", kind: "mono", source: "system" },
    ],
    google: [
      { name: "Roboto", kind: "sans", source: "google" },
      { name: "Lora", kind: "serif", source: "google" },
      { name: "Fira Code", kind: "mono", source: "google" },
      { name: "Source Serif 4", kind: "serif", source: "google" },
    ],
  };
  const fonts = { body: "Lora", headings: "Lora", code: "Fira Code" };

  it("puts the document's first, with where each is used", () => {
    const s = sectionsOf(list, fonts, "body", "", "");
    expect(s.map((x) => x.heading)).toEqual([
      "docFontInDocument",
      "docFontPopular",
      "docFontComputer",
      "docFontAllGoogle",
    ]);
    expect(s[0].rows.map((r) => r.f.name)).toEqual(["Lora", "Fira Code"]);
    expect(s[0].rows.every((r) => r.inDoc)).toBe(true);
    // the known ones in their order, Roboto among them; Source Serif 4
    // not one of them: Google's, by name
    expect(s[1].rows.map((r) => r.f.name)).toEqual([
      "Roboto",
      "Lora",
      "Fira Code",
    ]);
    expect(s[3].rows.map((r) => r.f.name)).toEqual(["Source Serif 4"]);
  });

  it("offers code monospaced typefaces only", () => {
    const names = sectionsOf(list, fonts, "code", "", "").flatMap((s) =>
      s.rows.map((r) => r.f.name),
    );
    expect(new Set(names)).toEqual(
      new Set(["Fira Code", "Google Sans Code", "DejaVu Sans Mono"]),
    );
  });

  it("finds by a part of the name, its start first, its accents and case aside", () => {
    const s = sectionsOf(list, fonts, "body", "SÉRIF", "");
    expect(s[0].rows.map((r) => r.f.name)).toEqual(["Source Serif 4"]);
    expect(sectionsOf(list, fonts, "body", "lo", "")[0].rows[0].f.name).toBe(
      "Lora",
    );
  });

  it("filters by kind", () => {
    const names = sectionsOf(list, fonts, "body", "", "serif").flatMap((s) =>
      s.rows.map((r) => r.f.name),
    );
    expect(new Set(names)).toEqual(new Set(["Lora", "Source Serif 4"]));
  });
});
