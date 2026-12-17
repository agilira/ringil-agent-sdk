import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { DocToolbar, ExportButton, exportFormats } from "../src/DocToolbar";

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
      "Styles",
      "Font",
      "Decrease font size",
      "Increase font size",
      "Bold",
      "Italic",
      "Underline",
      "Text colour",
      "Insert link",
      "Insert image",
      "Alignment",
      "Lists",
      "Insert",
      "More",
    ];
    const at = order.map((l) => html.indexOf(`aria-label="${l}"`));
    expect(at.every((i) => i >= 0)).toBe(true);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
  });

  it("signs the paragraph's style (¶, H1…: 17/12), says the font in words", () => {
    expect(html).not.toContain(">Normal text<");
    expect(html).toContain("Google Sans");
  });

  it("leaves Print to the Canvas's bar, beside Export (17/12)", () => {
    expect(html).not.toContain('data-tip="Print"');
  });

  it("says each tool and its keys in our tooltip, as Docs (17/12)", () => {
    const tip = (label: string, keys?: string) =>
      `data-tip="${label}"` + (keys ? ` data-tip-keys="${keys}"` : "");
    expect(html).toContain(tip("Undo", "Ctrl+Z"));
    expect(html).toContain(tip("Redo", "Ctrl+Shift+Z"));
    expect(html).toContain(tip("Decrease font size", "Ctrl+Shift ,"));
    expect(html).toContain(tip("Increase font size", "Ctrl+Shift ."));
    expect(html).toContain(tip("Bold", "Ctrl+B"));
    expect(html).toContain(tip("Italic", "Ctrl+I"));
    expect(html).toContain(tip("Underline", "Ctrl+U"));
    // Ctrl+K is the app's search: the link has no keys
    expect(html).toContain(tip("Insert link"));
    expect(html).not.toContain(tip("Insert link", "Ctrl+K"));
    expect(html).toContain(tip("Insert image"));
    expect(html).toContain('data-tip="Styles"');
    expect(html).toContain('data-tip="Font"');
    expect(html).toContain('data-tip="Text colour"');
    expect(html).not.toContain("title=");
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
