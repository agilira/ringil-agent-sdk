import { describe, expect, it } from "vitest";
import { listURL, picked, toggled } from "../src/GalleryChooser";
import type { GalleryItem } from "../src/types";

const base = {
  order: "opened" as const,
  kind: "all" as const,
  q: "",
  offset: 0,
  limit: 60,
};

describe("listURL", () => {
  it("asks the whole gallery with no filter", () => {
    expect(listURL(base)).toBe("/v1/gallery?sort=opened&offset=0&limit=60");
  });
  it("asks the kind, the words, the words trimmed", () => {
    expect(
      listURL({
        ...base,
        kind: "video",
        q: "  torrone nocciole ",
        offset: 60,
      }),
    ).toBe(
      "/v1/gallery?sort=opened&offset=60&limit=60&type=video" +
        "&q=torrone%20nocciole",
    );
  });
});

describe("toggled", () => {
  const a = { id: "a" } as GalleryItem;
  const b = { id: "b" } as GalleryItem;
  it("adds one not chosen at the end, in the order clicked, when many", () => {
    expect(toggled([b], a, true).map((x) => x.id)).toEqual(["b", "a"]);
  });
  it("takes away one chosen", () => {
    expect(toggled([a, b], a, true).map((x) => x.id)).toEqual(["b"]);
    expect(toggled([a], a, false)).toEqual([]);
  });
  it("holds one alone when not many (15/12, Antonio)", () => {
    expect(toggled([b], a, false).map((x) => x.id)).toEqual(["a"]);
  });
});

describe("picked (15/12, Antonio)", () => {
  const a = { id: "a" } as GalleryItem;
  const b = { id: "b" } as GalleryItem;
  const c = { id: "c" } as GalleryItem;
  const ids = (p: ReturnType<typeof picked>) => [
    p.chosen.map((x) => x.id),
    p.looked?.id ?? null,
  ];
  it("among many, looks at one chosen first, then takes it away", () => {
    expect(ids(picked([a, b], b, a, true))).toEqual([["a", "b"], "a"]);
    expect(ids(picked([a, b], a, a, true))).toEqual([["b"], "b"]);
  });
  it("among many, chooses one not chosen and looks at it", () => {
    expect(ids(picked([a, b], b, c, true))).toEqual([["a", "b", "c"], "c"]);
  });
  it("one at a time: chooses it alone, or takes it away", () => {
    expect(ids(picked([a], a, b, false))).toEqual([["b"], "b"]);
    expect(ids(picked([a], a, a, false))).toEqual([[], null]);
  });
});
