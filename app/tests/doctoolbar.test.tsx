import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  DocFooter,
  DocToolbar,
  ExportButton,
  ZoomMenu,
  exportFormats,
} from "../src/DocToolbar";

// 16/12, Antonio: a document's bar at the top, as Google Docs', in our
// look: the skeleton's tools, the style's for the whole document.
describe("a document's bar", () => {
  const html = renderToStaticMarkup(<DocToolbar />);

  it("is a toolbar, named", () => {
    expect(html).toContain('role="toolbar" aria-label="Formatting"');
  });

  it("has its tools in the order people know (Docs, Word; 17/12)", () => {
    const order = [
      "Undo",
      "Redo",
      // the paragraph's style, then the typeface by its name (18/12,
      // Antonio: the one in use seen on the bar, as Docs')
      "Styles",
      "Font",
      "Bold",
      "Italic",
      "Underline",
      // its kin in a menu beside it (18/12, Antonio: as Docs')
      "More text formats",
      // the inline code its own tool, no ⋯ for it alone (18/12, Antonio)
      "Inline code",
      "Text colour",
      // the highlight its own tool, beside the colour (18/12, Antonio)
      "Highlight",
      "Insert link",
      // the four alignments at hand (18/12, Antonio)
      "Align left",
      "Centre",
      "Align right",
      "Justify",
      "Line &amp; paragraph spacing", // its & as HTML writes it
      "Lists",
      "More",
    ];
    const at = order.map((l) => html.indexOf(`aria-label="${l}"`));
    expect(at.every((i) => i >= 0)).toBe(true);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
  });

  it("signs the paragraph's style (¶, H1…: 17/12) and names the typeface at the cursor (18/12)", () => {
    expect(html).not.toContain(">Normal text<");
    expect(html).toContain('<span class="doc-face-font">Google Sans</span>');
    expect(html).toContain('<span class="doc-face-size">12</span>');
    for (const l of ["Decrease font size", "Increase font size"])
      expect(html).not.toContain(`aria-label="${l}"`);
  });

  it("leaves what goes into the page to the bar under it (18/12)", () => {
    for (const l of ["Insert image", "Insert table", "Insert", "Ask Ringil"])
      expect(html).not.toContain(`aria-label="${l}"`);
  });

  it("leaves Print to the Canvas's bar, beside Export (17/12)", () => {
    expect(html).not.toContain('data-tip="Print"');
  });

  it("says each tool and its keys in our tooltip, as Docs (17/12)", () => {
    const tip = (label: string, keys?: string) =>
      `data-tip="${label}"` + (keys ? ` data-tip-keys="${keys}"` : "");
    expect(html).toContain(tip("Undo", "Ctrl+Z"));
    expect(html).toContain(tip("Redo", "Ctrl+Shift+Z"));
    expect(html).toContain(tip("Bold", "Ctrl+B"));
    expect(html).toContain(tip("Italic", "Ctrl+I"));
    expect(html).toContain(tip("Underline", "Ctrl+U"));
    // Ctrl+K is the app's search: the link has no keys
    expect(html).toContain(tip("Insert link"));
    expect(html).not.toContain(tip("Insert link", "Ctrl+K"));
    expect(html).toContain('data-tip="Font"');
    expect(html).toContain('data-tip="Text colour"');
    expect(html).not.toContain("title=");
  });
});

// 18/12, Antonio: a bar under the sheet for what goes into the page and
// Ask Ringil, the words counted; the zoom by Print, at the top.
describe("a document's bar under its sheet", () => {
  const html = renderToStaticMarkup(<DocFooter />);

  it("is a toolbar, named apart from its Insert menu", () => {
    expect(html).toContain('role="toolbar" aria-label="Insert and ask"');
  });

  it("has what goes into the page, then Ask Ringil, then the words", () => {
    const order = [
      "Insert image",
      "Insert table",
      "Insert",
      "More",
      "Ask Ringil",
    ].map((l) => html.indexOf(`aria-label="${l}"`));
    expect(order.every((i) => i >= 0)).toBe(true);
    expect([...order].sort((a, b) => a - b)).toEqual(order);
    expect(html.indexOf("0 words")).toBeGreaterThan(order[4]);
  });

  it("says Ask Ringil in words, its form closed", () => {
    expect(html).toMatch(/aria-expanded="false"[^>]*>.*Ask Ringil<\/span>/);
    expect(html).not.toContain("ask-bar");
  });
});

describe("a document's zoom", () => {
  it("says its size with a chevron, no tooltip", () => {
    const html = renderToStaticMarkup(<ZoomMenu />);
    expect(html).toMatch(
      /<summary aria-label="Zoom"><span class="export-face">100%<\/span>/,
    );
    expect(html).not.toContain("data-tip");
  });
});

// 17/12, Antonio: the export «Export» and a chevron; the formats in
// its menu, PDF first.
describe("a document's export", () => {
  it("offers the formats people use, in that order", () => {
    expect([...exportFormats]).toEqual(["PDF", "DOCX", "Markdown"]);
  });

  it("says Export with a chevron: no select, no tooltip", () => {
    const html = renderToStaticMarkup(<ExportButton />);
    expect(html).toMatch(
      /<summary aria-label="Export"><span class="export-face">Export<\/span>/,
    );
    expect(html).not.toContain("data-tip");
    expect(html).not.toContain("<select");
  });
});
