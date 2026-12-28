import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { MadeImages } from "../src/Artifacts";
import type { Artifact } from "../src/types";

const image = (id: string) =>
  ({ id, title: id, kind: "image", path: id + ".png" }) as Artifact;
type To = { r?: number; still?: boolean };
const render = (images: Artifact[], coming: To[], before: To[] = []) => {
  const to = (x: To, i: number) => ({ key: `p${x.r}-${i}`, r: 1, ...x });
  return renderToStaticMarkup(
    <MadeImages
      places={[
        ...before.map((x, i) => to({ ...x, r: x.r ?? 1 }, 100 + i)),
        ...images.map((image) => ({ key: image.id, r: 1, image })),
        ...coming.map(to),
      ]}
      open={false}
      onView={() => {}}
      onReference={() => {}}
      onSaved={() => {}}
      onChanged={() => {}}
    />,
  );
};
const grids = (html: string) => html.match(/class="made-images/g)?.length;

describe("images of a turn", () => {
  it("holds the places of two being made in one grid of two", () => {
    const html = render([], [{}, {}]);
    expect(grids(html)).toBe(1);
    expect(html).toContain("made-rows");
    expect(html).not.toContain("made-one");
    expect(html.match(/image-coming/g)?.length).toBe(2);
  });
  it("keeps one made and one coming in the grid they end in", () => {
    const html = render([image("x")], [{}]);
    expect(grids(html)).toBe(1);
    expect(html).toContain("made-rows");
    expect(html.match(/image-coming/g)?.length).toBe(1);
  });
  it("keeps the place of one still coming before those ready", () => {
    // three asked at once, the second ready first
    const html = render([image("x")], [{}], [{}]);
    const kinds = [...html.matchAll(/image-coming|aria-label="x"/g)];
    expect(kinds.map((m) => m[0])).toEqual([
      "image-coming",
      'aria-label="x"',
      "image-coming",
    ]);
  });
  it("gives one alone the made image's width, in its shape", () => {
    const html = render([], [{ r: 16 / 9 }]);
    expect(html).toContain("made-one");
    expect(html).toContain("calc((100vh - 200px) * 1.7777");
  });
});

describe("images of a turn, read out", () => {
  it("puts one live region, on the place of one being made", () => {
    const html = render([image("x")], [{ still: true }, {}, {}]);
    expect(html.match(/role="status"/g)?.length).toBe(1);
    expect(html.match(/image-coming still"/g)?.length).toBe(1);
    expect(html).not.toMatch(/image-coming still"[^>]*role="status"/);
    expect(html).not.toMatch(/made-images[^>]*role="status"/);
    expect(html).not.toMatch(/role="status"[^>]*>\s*<button/);
  });
  it("has no live region once every image is made", () => {
    expect(render([image("x")], [])).not.toContain('role="status"');
  });
});
