import { describe, expect, it } from "vitest";
import { sizeOf } from "../src/GalleryRows";
import type { GalleryItem } from "../src/types";

const item = (x: Partial<GalleryItem>) =>
  ({ id: "a", title: "t", tags: [], kind: "image", ...x }) as GalleryItem;

// 12/12: a row of the gallery's list says a picture's pixels, a video's
// or a sound's length
describe("sizeOf", () => {
  it("says a picture's pixels, nothing where they are not known", () => {
    expect(sizeOf(item({ width: 2048, height: 1024 }))).toBe("2048 × 1024");
    expect(sizeOf(item({}))).toBe("");
  });
  it("says a video's and a sound's length", () => {
    expect(sizeOf(item({ kind: "video", duration: 65 }))).toBe("1:05");
    expect(sizeOf(item({ kind: "audio", duration: 5 }))).toBe("0:05");
  });
});
