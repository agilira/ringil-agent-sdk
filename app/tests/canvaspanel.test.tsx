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

  it("as a Canvas keeps its way out: Close", () => {
    expect(panel({ canvas: true })).toContain('aria-label="Close"');
  });

  it("outside a Canvas, the panel keeps its arrows", () => {
    expect(panel({ onPrev: noop })).toContain("bar-steps");
  });
});
