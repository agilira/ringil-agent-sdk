import { describe, expect, it } from "vitest";
import { listURL, toggled } from "../src/GalleryChooser";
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
  it("adds one not chosen at the end, in the order clicked", () => {
    expect(toggled([b], a).map((x) => x.id)).toEqual(["b", "a"]);
  });
  it("takes away one chosen", () => {
    expect(toggled([a, b], a).map((x) => x.id)).toEqual(["b"]);
  });
});
