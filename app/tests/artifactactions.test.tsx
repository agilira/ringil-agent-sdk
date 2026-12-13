import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  artifactActions,
  focusBack,
  renamedWith,
} from "../src/artifactActions";
import { ArtifactCard } from "../src/Artifacts";
import type { Artifact } from "../src/types";

const art = (x: Partial<Artifact>) =>
  ({
    id: "a",
    kind: "markdown",
    path: "/w/a.md",
    title: "A",
    ...x,
  }) as Artifact;

// 12/12: an artifact's ⋯, in the chat's card, the panel's bar and the
// artifacts' page.
describe("an artifact's menu", () => {
  it("puts its name first, then a reference, then its file", () => {
    expect(
      artifactActions({
        rename: true,
        reference: true,
        open: true,
        missing: false,
      }),
    ).toEqual(["rename", "reference", "open", "folder"]);
  });
  it("brings the file down from a server, never opens it there", () => {
    expect(
      artifactActions({
        rename: true,
        reference: true,
        open: false,
        missing: false,
      }),
    ).toEqual(["rename", "reference", "download"]);
  });
  it("offers a file gone only its name", () => {
    expect(
      artifactActions({
        rename: true,
        reference: true,
        open: true,
        missing: true,
      }),
    ).toEqual(["rename"]);
  });
  it("leaves out what its place does not do", () => {
    expect(
      artifactActions({
        rename: false,
        reference: false,
        open: true,
        missing: false,
      }),
    ).toEqual(["open", "folder"]);
  });
});

describe("a rename", () => {
  it("renames the same file in another chat, never a document of the same bytes", () => {
    const a = art({ sha256: "s" });
    expect(renamedWith(a, art({ id: "b", path: "/w/a.md" }))).toBe(true);
    expect(renamedWith(a, art({ id: "c", path: "/w/b.md", sha256: "s" }))).toBe(
      false,
    );
  });
  it("renames a media of the same content, as the gallery's", () => {
    const img = art({ kind: "image", path: "/w/a.png", sha256: "s" });
    expect(
      renamedWith(
        img,
        art({ id: "c", kind: "image", path: "/w/b.png", sha256: "s" }),
      ),
    ).toBe(true);
  });
  it("gives the focus back only where nobody went on elsewhere", () => {
    const body = { contains: () => false } as unknown as Element;
    const row = {
      contains: (e: Element) => e === inside,
    } as unknown as Element;
    const inside = {} as Element;
    const composer = {} as Element;
    expect(focusBack(null, row, body)).toBe(true);
    expect(focusBack(body, row, body)).toBe(true);
    expect(focusBack(inside, row, body)).toBe(true);
    expect(focusBack(composer, row, body)).toBe(false);
  });
});

describe("an artifact's card in the chat", () => {
  it("names its menu by its title, for a screen reader", () => {
    const html = renderToStaticMarkup(
      <ArtifactCard
        a={art({ title: "Newsletter Natale" })}
        onOpen={() => {}}
        onChanged={() => {}}
        onReference={() => {}}
      />,
    );
    expect(html).toContain("Newsletter Natale");
    expect(html).toMatch(/aria-label="[^"]*: Newsletter Natale"/);
  });
});
