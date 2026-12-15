import { describe, expect, it } from "vitest";
import {
  defaultShape,
  shapedName,
  shapedURL,
  sizesFor,
  webpOffered,
} from "../src/gallerySizes";
import type { GalleryItem } from "../src/types";

const item = (over: Partial<GalleryItem>): GalleryItem =>
  ({
    id: "g1",
    title: "Post",
    tags: [],
    kind: "image",
    media_type: "image/jpeg",
    name: "post.jpg",
    size: 1,
    sha256: "",
    created: "",
    updated: "",
    width: 3200,
    height: 1800,
    ...over,
  }) as GalleryItem;

describe("a picture's sizes (15/12, Antonio)", () => {
  it("offers those smaller than it, by its long side, in proportion", () => {
    expect(sizesFor(item({})).map((s) => [s.size, s.width, s.height])).toEqual([
      ["small", 800, 450],
      ["medium", 1600, 900],
      ["large", 2560, 1440],
      ["original", 3200, 1800],
    ]);
    // a story, upright: its height is its long side
    expect(
      sizesFor(item({ width: 1080, height: 1920 })).map((s) => s.size),
    ).toEqual(["small", "medium", "original"]);
  });
  it("offers none for what is not a picture made smaller here", () => {
    expect(sizesFor(item({ kind: "video", media_type: "video/mp4" }))).toEqual(
      [],
    );
    expect(sizesFor(item({ media_type: "image/gif", name: "a.gif" }))).toEqual(
      [],
    );
    expect(
      sizesFor(item({ kind: "svg", media_type: "image/svg+xml" })),
    ).toEqual([]);
    expect(sizesFor(item({ width: 10000, height: 8000 }))).toEqual([]);
  });
  it("starts as it is: its own size, never as a WebP", () => {
    expect(defaultShape(item({}))).toEqual({ size: "original", webp: false });
    expect(defaultShape(item({ width: 1200, height: 800 }))).toEqual({
      size: "original",
      webp: false,
    });
  });
  it("offers a WebP only to one not a WebP yet", () => {
    expect(webpOffered(item({}))).toBe(true);
    expect(webpOffered(item({ media_type: "image/webp" }))).toBe(false);
  });
  it("is asked at its size, as a WebP; its own file at its own", () => {
    const it0 = item({});
    expect(shapedURL(it0, { size: "small", webp: true })).toBe(
      "/v1/gallery/g1/content?size=small&webp",
    );
    expect(shapedURL(it0, { size: "medium", webp: false })).toBe(
      "/v1/gallery/g1/content?size=medium",
    );
    expect(shapedURL(it0, { size: "original", webp: false })).toBe(
      "/v1/gallery/g1/content",
    );
  });
  it("is named by its long side and its format", () => {
    const it0 = item({});
    expect(shapedName(it0, { size: "medium", webp: true })).toBe(
      "post-1600.webp",
    );
    expect(shapedName(it0, { size: "small", webp: false })).toBe(
      "post-800.jpg",
    );
    expect(shapedName(it0, { size: "original", webp: true })).toBe("post.webp");
    expect(shapedName(it0, { size: "original", webp: false })).toBe("post.jpg");
  });
});
