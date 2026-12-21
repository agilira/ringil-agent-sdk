import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { MadeImages } from "../src/Artifacts";
import type { Artifact } from "../src/types";

const image = (id: string) =>
  ({ id, title: id, kind: "image", path: id + ".png" }) as Artifact;
const render = (
  images: Artifact[],
  coming: { id: string; aspect?: string; count: number }[],
) =>
  renderToStaticMarkup(
    <MadeImages
      images={images}
      coming={coming}
      open={false}
      onView={() => {}}
      onReference={() => {}}
      onSaved={() => {}}
      onChanged={() => {}}
    />,
  );
const grids = (html: string) => html.match(/class="made-images/g)?.length;

describe("images of a turn", () => {
  it("holds the places of two being made in one grid of two", () => {
    const html = render(
      [],
      [
        { id: "a", count: 1 },
        { id: "b", count: 1 },
      ],
    );
    expect(grids(html)).toBe(1);
    expect(html).toContain("--columns:2");
    expect(html).not.toContain("made-one");
    expect(html.match(/image-coming/g)?.length).toBe(2);
  });
  it("keeps one made and one coming in the grid they end in", () => {
    const html = render([image("x")], [{ id: "b", count: 1 }]);
    expect(grids(html)).toBe(1);
    expect(html).toContain("--columns:2");
    expect(html.match(/image-coming/g)?.length).toBe(1);
  });
  it("gives one alone the made image's width, in its shape", () => {
    const html = render([], [{ id: "a", aspect: "16:9", count: 1 }]);
    expect(html).toContain("made-one");
    expect(html).toContain("calc((100vh - 200px) * 1.7777");
  });
});

describe("images of a turn, read out", () => {
  it("puts the live region on the places alone, one for each ask", () => {
    const html = render(
      [image("x")],
      [
        { id: "a", count: 2 },
        { id: "b", count: 1 },
      ],
    );
    expect(html.match(/role="status"/g)?.length).toBe(2);
    expect(html).not.toMatch(/made-images[^>]*role="status"/);
    expect(html).not.toMatch(/role="status"[^>]*>\s*<button/);
  });
  it("has no live region once every image is made", () => {
    expect(render([image("x")], [])).not.toContain('role="status"');
  });
});
