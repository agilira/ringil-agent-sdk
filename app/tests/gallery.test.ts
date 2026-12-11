import { describe, expect, it } from "vitest";
import { length, ratio } from "../src/Gallery";
import type { GalleryItem } from "../src/types";

const item = (x: Partial<GalleryItem>) =>
  ({ kind: "image", ...x }) as GalleryItem;

// 11/12: the gallery lays each media out before it loads.
describe("gallery tiles", () => {
  it("are each in the shape the server read", () => {
    expect(ratio(item({ width: 1080, height: 1350 }))).toBe(0.8);
  });
  it("are 16:9 for a video not read, square for the rest", () => {
    expect(ratio(item({ kind: "video" }))).toBe(16 / 9);
    expect(ratio(item({ kind: "audio" }))).toBe(1);
    expect(ratio(item({ width: 10 }))).toBe(1);
  });
  it("say a length as a player does", () => {
    expect(length(65)).toBe("1:05");
    expect(length(3723)).toBe("1:02:03");
    expect(length(0)).toBe("");
    expect(length(undefined)).toBe("");
  });
});
