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

  it("as a Canvas: the kind's icon before the title, never in words", () => {
    const html = panel({ canvas: true });
    expect(html).toContain("kind-icon kind-document");
    expect(html).not.toContain("· Document");
    expect(panel({})).toContain("· Document");
  });

  it("as a Canvas: its ⋯ right after its title, then its +", () => {
    const html = panel({ canvas: true });
    const title = html.indexOf('class="artifact-file"');
    const menu = html.indexOf('aria-label="Menu"');
    const add = html.indexOf('aria-label="Add new"');
    const tools = html.indexOf('class="bar-tools"');
    expect(title).toBeGreaterThan(0);
    expect(menu).toBeGreaterThan(title);
    expect(add).toBeGreaterThan(menu);
    expect(tools).toBeGreaterThan(add);
  });

  it("says its title whole in our tooltip, only when cut (17/12)", () => {
    for (const html of [panel({ canvas: true }), panel({})]) {
      expect(html).toMatch(
        /class="artifact-name" data-tip="Nota" data-tip-cut="true"/,
      );
      expect(html).not.toContain("title=");
    }
  });

  it("as a Canvas keeps its way out: Exit Canvas, not Close (17/12)", () => {
    const html = panel({ canvas: true });
    expect(html).toContain('aria-label="Exit Canvas"');
    expect(html).not.toContain('aria-label="Close"');
  });

  it("as a Canvas: Save as, Full screen, then its way out (17/12)", () => {
    const html = panel({ canvas: true });
    const at = (x: string) => html.indexOf(x);
    expect(at('aria-label="Save as"')).toBeGreaterThan(0);
    expect(at('aria-label="Full screen"')).toBeGreaterThan(
      at('aria-label="Save as"'),
    );
    expect(at('aria-label="Exit Canvas"')).toBeGreaterThan(
      at('aria-label="Full screen"'),
    );
    expect(panel({})).not.toContain("Full screen");
  });

  it("as a Canvas does not repeat the file name after the work title", () => {
    const multi = {
      ...doc,
      work: { dir: "/w/report", title: "Report", files: 2 },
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
