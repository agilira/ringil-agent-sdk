import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ArtifactPanel } from "../src/Artifacts";
import type { Artifact } from "../src/types";

const doc = {
  id: "d",
  kind: "markdown",
  path: "/w/nota.md",
  title: "Nota",
  updated: "1",
} as Artifact;
const noop = () => {};
const panel = (p: Partial<Parameters<typeof ArtifactPanel>[0]>) =>
  renderToStaticMarkup(
    <ArtifactPanel
      a={doc}
      open={false}
      onClose={noop}
      onForget={noop}
      onChanged={noop}
      onReference={noop}
      {...p}
    />,
  );

// 16/12, Antonio: a document opens in the chat's panel; its Edit opens
// it as a Canvas, its own place: no way from it to another work.
describe("a document's panel and its Canvas", () => {
  it("has an Edit when it may open as a Canvas", () => {
    expect(panel({ onCanvas: noop })).toContain('aria-label="Edit"');
  });

  it("has no Edit when it may not (not a document)", () => {
    expect(panel({})).not.toContain('aria-label="Edit"');
  });

  it("as a Canvas: marked, no Edit, no arrows, no works' menu", () => {
    const html = panel({
      canvas: true,
      onCanvas: noop,
      onPrev: noop,
      onNext: noop,
      works: [doc, { ...doc, id: "e", title: "Altro" }],
      onWork: noop,
    });
    expect(html).toContain('class="artifacts canvas"');
    expect(html).not.toContain('aria-label="Edit"');
    expect(html).not.toContain("bar-steps");
    expect(html).not.toContain("work-switch");
  });

  it("as a Canvas has no view/code pill: its page (16/12, Antonio)", () => {
    expect(panel({ canvas: true })).not.toContain('aria-label="View"');
    expect(panel({})).toContain('aria-label="View"');
  });

  it("as a Canvas: its title a tab, the kind's icon in it, never in words", () => {
    const html = panel({ canvas: true });
    expect(html).toContain("artifact-tab active");
    expect(html).toContain("artifact-tab-icon kind-document");
    expect(html).not.toContain("· Document");
    expect(panel({})).toContain("· Document");
  });

  it("as a Canvas: a tab for each document, each its ⋯, no + (17/12; 19/12)", () => {
    const other = {
      ...doc,
      id: "e",
      path: "/w/appendice.md",
      title: "Appendice",
    };
    const html = panel({ canvas: true, docs: [doc, other] });
    expect(html.match(/class="artifact-tab[ "]/g)?.length).toBe(2);
    expect(html.match(/aria-label="Menu"/g)?.length).toBe(2);
    const nota = html.indexOf(">Nota<");
    const menu = html.indexOf('aria-label="Menu"');
    const appendix = html.indexOf(">Appendice<");
    const menu2 = html.indexOf('aria-label="Menu"', appendix);
    expect(nota).toBeGreaterThan(0);
    expect(menu).toBeGreaterThan(nota);
    expect(appendix).toBeGreaterThan(menu);
    expect(menu2).toBeGreaterThan(appendix);
    // 19/12, Antonio: no + for now (one document of many pages done well
    // first); back once the views are one (docs/documenti/reintegrare)
    expect(html).not.toContain('aria-label="Add new"');
    expect(html.indexOf('class="bar-tools"')).toBeGreaterThan(menu2);
  });

  it("names each document's tab by its own title, not its work's (audit 17/12)", () => {
    const work = {
      id: "/w",
      dir: "/w",
      title: "Lancio",
      files: 2,
    } as Artifact["work"];
    const a = { ...doc, work };
    const b = {
      ...doc,
      id: "e",
      path: "/w/appendice.md",
      title: "Appendice",
      work,
    };
    const html = panel({ a, canvas: true, docs: [a, b] });
    expect(html).toContain(">Nota<");
    expect(html).toContain(">Appendice<");
    expect(html).not.toContain(">Lancio<");
    // one tab left, of a work of more or of that one file alone: its
    // file's title, always (19/12: each file its own name, as its card in
    // the chat; audit: one left said "Libro")
    expect(panel({ a, canvas: true })).toContain(">Nota<");
    const alone = { ...a, work: { ...work!, files: 1 } };
    expect(panel({ a: alone, canvas: true })).toContain(">Nota<");
    expect(panel({ a: alone, canvas: true })).not.toContain(">Lancio<");
  });

  // T3 (Antonio 19/12): every tab its ⋯ and its X after it, always
  // (without the ⋯ a tab looks empty); the X said, never a tooltip
  it("gives every tab its ⋯, then its X", () => {
    const other = {
      ...doc,
      id: "e",
      path: "/w/appendice.md",
      title: "Appendice",
    };
    const html = panel({ canvas: true, docs: [doc, other], onCloseDoc: noop });
    expect(html.match(/aria-label="Close tab"/g)?.length).toBe(2);
    const appendix = html.indexOf(">Appendice<");
    const menu2 = html.indexOf('aria-label="Menu"', appendix);
    const x2 = html.indexOf('aria-label="Close tab"', appendix);
    expect(x2).toBeGreaterThan(menu2);
    expect(html).not.toContain("artifact-tab-room");
  });

  it("says its title whole in our tooltip, only when cut (17/12)", () => {
    expect(panel({ canvas: true })).toMatch(/data-tip="Nota" data-tip-cut=""/);
    expect(panel({})).toMatch(
      /class="artifact-name" data-tip="Nota" data-tip-cut="true"/,
    );
    for (const html of [panel({ canvas: true }), panel({})])
      expect(html).not.toContain("title=");
  });

  it("as a Canvas is left in words: no X under the window's (17/12)", () => {
    const html = panel({ canvas: true });
    expect(html).toContain("Exit Canvas");
    expect(html).toContain("canvas-close");
    expect(html).not.toContain('aria-label="Close"');
  });

  it("as a Canvas leaves print, Export and full screen to the top bar (17/12)", () => {
    const html = panel({ canvas: true });
    for (const x of ["Print", "Export", "Full screen"])
      expect(html).not.toContain(`aria-label="${x}"`);
  });

  it("as a Canvas does not repeat the file name after the work title", () => {
    const multi = {
      ...doc,
      work: { id: "/w/report", dir: "/w/report", title: "Report", files: 2 },
    } as Artifact;
    expect(panel({ a: multi, canvas: true })).not.toContain(
      'class="artifact-what"',
    );
    expect(panel({ a: multi })).toContain('class="artifact-what"');
  });

  it("outside a Canvas, the panel keeps its arrows", () => {
    expect(panel({ onPrev: noop })).toContain("bar-steps");
  });
});
