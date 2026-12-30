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

const other = {
  ...doc,
  id: "e",
  path: "/w/appendice.md",
  title: "Appendice",
};
const tabsOf = (html: string) =>
  html.slice(html.indexOf("artifact-tabs"), html.indexOf('class="bar-tools"'));

// S (19/12 night, Antonio): one screen. The panel beside the chat is
// read (its pen at the right) or edited (its full screen there): the same
// tabs, an icon, a name and an X each, and one ⋯ in its bar.
describe("the panel, read or edited", () => {
  it("read: its pen, where the Canvas's way out was", () => {
    const html = panel({ onCanvas: noop });
    expect(html).toContain('aria-label="Edit in Canvas"');
    expect(html).not.toContain('class="artifacts canvas"');
    expect(html).not.toContain('aria-label="Full screen"');
  });

  it("has no pen where it may not be edited", () => {
    expect(panel({})).not.toContain('aria-label="Edit in Canvas"');
  });

  it("edited: marked, its full screen in the pen's place", () => {
    const html = panel({ canvas: true, onCanvas: noop, onWhole: noop });
    expect(html).toContain('class="artifacts canvas"');
    expect(html).not.toContain('aria-label="Edit in Canvas"');
    expect(html).toMatch(/aria-label="Full screen" aria-pressed="false"/);
    expect(panel({ canvas: true, onWhole: noop, whole: true })).toMatch(
      /aria-label="Exit full screen" aria-pressed="true"/,
    );
  });

  it("has no way out, no X under the window's: nothing to leave", () => {
    for (const html of [panel({ onCanvas: noop }), panel({ canvas: true })]) {
      expect(html).not.toContain("Exit Canvas");
      expect(html).not.toContain("canvas-close");
      expect(html).not.toContain('aria-label="Close"');
    }
  });

  it("has no view/code pill, no arrows, no works' menu", () => {
    for (const html of [panel({}), panel({ canvas: true })]) {
      expect(html).not.toContain('aria-label="View"');
      expect(html).not.toContain("bar-steps");
      expect(html).not.toContain("work-switch");
    }
  });

  it("shows the same tabs read and edited", () => {
    const read = panel({ docs: [doc, other], onCloseDoc: noop });
    const edited = panel({
      canvas: true,
      docs: [doc, other],
      onCloseDoc: noop,
    });
    expect(tabsOf(read)).toBe(tabsOf(edited));
    expect(read.match(/class="artifact-tab[ "]/g)?.length).toBe(2);
  });

  it("its title a tab, the kind's icon in it, never in words", () => {
    const html = panel({});
    expect(html).toContain("artifact-tab active");
    expect(html).toContain("artifact-tab-icon kind-document");
    expect(html).not.toContain("· Document");
  });

  it("gives every tab its ⋯, then its X; none in the bar (S, 20/12)", () => {
    const html = panel({ docs: [doc, other], onCloseDoc: noop });
    expect(html.match(/aria-label="Close tab"/g)?.length).toBe(2);
    expect(tabsOf(html).match(/aria-label="Menu"/g)?.length).toBe(2);
    expect(html.match(/aria-label="Menu"/g)?.length).toBe(2);
    const appendix = html.indexOf(">Appendice<");
    const menu2 = html.indexOf('aria-label="Menu"', appendix);
    expect(html.indexOf('aria-label="Close tab"', appendix)).toBeGreaterThan(
      menu2,
    );
    // 19/12, Antonio: no + yet (S first, then the +: docs/documenti/PIANO.md)
    expect(html).not.toContain('aria-label="Add new"');
  });

  it("its pen says what it does, in our tooltip (20/12, Antonio)", () => {
    expect(panel({ onCanvas: noop })).toMatch(
      /aria-label="Edit in Canvas" data-tip="Edit in Canvas"/,
    );
  });

  it("names each document's tab by its own title, not its work's (audit 17/12)", () => {
    const work = {
      id: "/w",
      dir: "/w",
      title: "Lancio",
      files: 2,
    } as Artifact["work"];
    const a = { ...doc, work };
    const b = { ...other, work };
    const html = panel({ a, docs: [a, b] });
    expect(html).toContain(">Nota<");
    expect(html).toContain(">Appendice<");
    expect(html).not.toContain(">Lancio<");
    // one tab left, of a work of more or of that one file alone: its
    // file's title, always (19/12; audit: one left said "Libro")
    expect(panel({ a })).toContain(">Nota<");
    const alone = { ...a, work: { ...work!, files: 1 } };
    expect(panel({ a: alone })).toContain(">Nota<");
    expect(panel({ a: alone })).not.toContain(">Lancio<");
  });

  it("says a tab's title whole in our tooltip, only when cut (17/12)", () => {
    for (const html of [panel({}), panel({ canvas: true })]) {
      expect(html).toMatch(/data-tip="Nota" data-tip-cut=""/);
      expect(html).not.toContain("title=");
    }
  });

  it("edited, another kind keeps its bars' places, empty (S)", () => {
    const site = { ...doc, kind: "html", path: "/w/index.html" } as Artifact;
    const html = panel({ a: site, canvas: true });
    expect(html.match(/class="doc-toolbar[ "]/g)?.length).toBe(2);
    expect(html).toContain('class="doc-toolbar doc-footer" aria-hidden="true"');
    expect(panel({ a: site })).not.toContain("doc-toolbar");
  });

  // Regression: a web work's README.md edited with document=false stays in
  // Preview with empty toolbar placeholders instead of mounting DocEditor.
  it("keeps a web work's markdown out of DocEditor when document is false", () => {
    const readme = {
      ...doc,
      path: "/w/README.md",
      title: "README",
    } as Artifact;
    const html = panel({ a: readme, canvas: true, document: false });
    expect(html.match(/class="doc-toolbar[ "]/g)?.length).toBe(2);
    expect(html).toContain('class="doc-toolbar doc-footer" aria-hidden="true"');
    expect(html).not.toContain("doc-page");
    expect(html).not.toContain("doc-sheet");
    expect(html).toContain("Loading");
  });

  it("names a work's other files by their names, not as a document", () => {
    const w = {
      id: "/w",
      dir: "/w",
      title: "Sito Web",
      files: 2,
      main: "/w/index.html",
    } as Artifact["work"];
    const page = {
      ...doc,
      kind: "html",
      path: "/w/index.html",
      title: "Sito",
      work: w,
    } as Artifact;
    const css = {
      ...doc,
      id: "c",
      kind: "code",
      path: "/w/css/style.css",
      title: "Stile",
      work: w,
    } as Artifact;
    const html = panel({
      a: page,
      docs: [page, css],
      document: false,
      canvas: true,
    });
    expect(html).toContain(">Sito Web<");
    expect(html).not.toContain(">index.html<");
    expect(html).toContain(">css/style.css<");
    // its page's ⋯ alone, never Delete: a style renamed or deleted alone
    // breaks the site (19/12, Antonio)
    expect(html.match(/aria-label="Menu"/g)?.length).toBe(1);
    expect(html.indexOf('aria-label="Menu"')).toBeLessThan(
      html.indexOf(">css/style.css<"),
    );
    expect(html).not.toContain("doc-tools");
  });

  it("names a page of no work by its title, as its card (audit 20/12)", () => {
    const page = {
      ...doc,
      kind: "html",
      path: "/w/Pagina.html",
      title: "Pagina sola",
    } as Artifact;
    const html = panel({ a: page, document: false });
    expect(html).toContain(">Pagina sola<");
    expect(html).not.toContain(">Pagina.html<");
  });

  it("on the Artifacts page: Show chat in words, beside its pen (S2)", () => {
    const html = panel({ onShowChat: noop, onCanvas: noop });
    expect(html).toContain('class="bar-button bar-words"');
    expect(html).toContain("<span>Show chat</span>");
    expect(html.indexOf("Show chat")).toBeLessThan(
      html.indexOf('aria-label="Edit in Canvas"'),
    );
    // edited there: no full screen (no chat to hide), Show chat still
    const edited = panel({ onShowChat: noop, canvas: true });
    expect(edited).toContain("Show chat");
    expect(edited).not.toContain("Full screen");
  });

  it("edited, leaves print and Export to the top bar (17/12)", () => {
    const html = panel({ canvas: true, onWhole: noop });
    for (const x of ["Print", "Export"])
      expect(html).not.toContain(`aria-label="${x}"`);
  });
});

// 20/12, Antonio: full screen, pen, share; read or edited beside the
// chat, still the chat (the Artifacts page lost which chat it was).
describe("the panel's full screen, read or edited", () => {
  const at = (html: string, label: string) =>
    html.indexOf(`aria-label="${label}"`);

  it("comes first, then the pen, then Share", () => {
    const html = panel({ onCanvas: noop, onWhole: noop });
    const full = at(html, "Full screen");
    expect(full).toBeGreaterThan(-1);
    expect(full).toBeLessThan(at(html, "Edit in Canvas"));
    expect(at(html, "Edit in Canvas")).toBeLessThan(at(html, "Share"));
  });

  it("read beside the chat: a toggle, pressed when alone", () => {
    expect(panel({ onWhole: noop })).toMatch(
      /aria-label="Full screen" aria-pressed="false"/,
    );
    expect(panel({ onWhole: noop, whole: true })).toMatch(
      /aria-label="Exit full screen" aria-pressed="true"/,
    );
  });

  it("has none on the Artifacts page, alone already", () => {
    expect(panel({ onShowChat: noop })).not.toMatch(/ull screen/);
  });
});

// 20/12, Antonio: read and edit, one panel's two modes beside the chat:
// edited, the pen's place takes the way back to chat mode.
describe("the way back from editing", () => {
  it("beside the chat: its chat mode, between full screen and Share", () => {
    const html = panel({ canvas: true, onWhole: noop, onRead: noop });
    const back = html.indexOf('aria-label="Chat mode"');
    expect(back).toBeGreaterThan(html.indexOf('aria-label="Full screen"'));
    expect(back).toBeLessThan(html.indexOf('aria-label="Share"'));
    expect(html).not.toContain('aria-label="Edit in Canvas"');
  });

  it("read: the pen, never the way back", () => {
    const html = panel({ onCanvas: noop, onRead: noop });
    expect(html).toContain('aria-label="Edit in Canvas"');
    expect(html).not.toContain('aria-label="Chat mode"');
  });
});

describe("a sent artifact in ArtifactPanel", () => {
  it("hides Remove from list and Move actions", () => {
    const sentMissing = { ...doc, sent: true, state: "missing" as const };
    const html = panel({
      a: sentMissing,
      projects: [
        { id: "p1", name: "Proj", icon: "folder", color: "blue", created: "" },
      ],
      onMove: noop,
    });
    expect(html).not.toContain("Remove from list");
    expect(html).not.toContain("Move to project");
    expect(html).not.toContain("Edit details");
    expect(html).not.toContain("Mention");
  });
});
