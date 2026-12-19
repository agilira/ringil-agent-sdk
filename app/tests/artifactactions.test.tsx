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
  it("moves a work after its name, never one gone (13/12)", () => {
    const o = { rename: true, move: true, reference: true, open: true };
    expect(artifactActions({ ...o, missing: false }).slice(0, 3)).toEqual([
      "rename",
      "move",
      "reference",
    ]);
    expect(artifactActions({ ...o, missing: true })).not.toContain("move");
  });
  // T3 #12: a Canvas's tab deletes its file alone, last (what cannot be
  // undone at the end); a file gone has none
  it("deletes a Canvas's file last", () => {
    const o = { rename: true, reference: true, open: true, remove: true };
    expect(artifactActions({ ...o, missing: false })).toEqual([
      "rename",
      "reference",
      "open",
      "folder",
      "delete",
    ]);
    expect(artifactActions({ ...o, missing: true })).not.toContain("delete");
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
  // 13/12, Antonio: "open in chat" in the ⋯ of the page, after the
  // reference (both go to a chat); a file gone still has its chat
  it("puts its chat after the reference, a file gone too", () => {
    const o = { rename: true, reference: true, chat: true, open: true };
    expect(artifactActions({ ...o, missing: false })).toEqual([
      "rename",
      "reference",
      "chat",
      "open",
      "folder",
    ]);
    expect(artifactActions({ ...o, missing: true })).toEqual([
      "rename",
      "chat",
    ]);
  });
  // 13/12, Antonio: the page's Copy in its ⋯, after the chats; a file
  // gone has no text to copy
  it("puts its Copy after the chats, before its file", () => {
    const o = {
      rename: true,
      reference: true,
      chat: true,
      copy: true,
      open: true,
    };
    expect(artifactActions({ ...o, missing: false })).toEqual([
      "rename",
      "reference",
      "chat",
      "copy",
      "open",
      "folder",
    ]);
    expect(artifactActions({ ...o, missing: true })).toEqual([
      "rename",
      "chat",
    ]);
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
  // 13/12, Antonio: a tooltip says one word, never a sentence
  it("calls its menu Menu, no more", () => {
    const html = renderToStaticMarkup(
      <ArtifactCard
        a={art({ title: "Newsletter Natale" })}
        onOpen={() => {}}
        onChanged={() => {}}
        onReference={() => {}}
      />,
    );
    expect(html).toContain("Newsletter Natale");
    expect(html).toContain('aria-label="Menu"');
    expect(html).not.toContain('data-tip="Menu"');
  });
  // 19/12, Antonio: no heading over a work's cards (the chat jumped as a
  // Canvas's tab made a file a work); each card its own file's name,
  // the same whatever its work has
  it("says its own file's name, never its work's", () => {
    const html = renderToStaticMarkup(
      <ArtifactCard
        a={art({
          title: "Capitolo 1",
          work: { id: "d-1", dir: "/w", title: "Libro", files: 3 },
        })}
        onOpen={() => {}}
        onChanged={() => {}}
        onReference={() => {}}
      />,
    );
    expect(html).toContain("Capitolo 1");
    expect(html).not.toContain("Libro");
    expect(html).not.toContain("work-heading");
  });
  it("says the name it is given (two of one title told apart)", () => {
    const html = renderToStaticMarkup(
      <ArtifactCard
        a={art({ title: "note" })}
        name="note · bozze"
        onOpen={() => {}}
        onChanged={() => {}}
        onReference={() => {}}
      />,
    );
    expect(html).toContain("note · bozze");
  });
});

// 19/12, Antonio: a file deleted keeps its place in the chat
describe("a file deleted, in the chat", () => {
  it("says its name and that it was deleted, nothing to open", () => {
    const html = renderToStaticMarkup(
      <ArtifactCard
        a={art({ path: "/w/nota.md", title: "Nota lancio" })}
        gone
        onOpen={() => {}}
        onChanged={() => {}}
        onReference={() => {}}
      />,
    );
    expect(html).toContain("Nota lancio");
    expect(html).toContain("This file was deleted");
    // the same button as before, never another element in its place
    expect(html).toContain('<button class="artifact-card gone" disabled=""');
    expect(html).not.toContain('aria-label="Menu"');
  });
});
