import { describe, expect, it } from "vitest";
import { mediaActions } from "../src/MediaMenu";

// 11/12: a media's ⋯ holds all one does with it, in one place; what it
// offers depends on its kind and on where the app runs.
describe("mediaActions", () => {
  it("offers its words first (12/12), then as a reference, then keeps and opens it", () => {
    expect(mediaActions("image", true)).toEqual([
      "edit",
      "reference",
      "save",
      "open",
      "folder",
    ]);
  });
  it("brings an image down from a server, never opens it there", () => {
    expect(mediaActions("image", false)).toEqual([
      "edit",
      "reference",
      "save",
      "download",
    ]);
  });
  it("starts from any media, keeps any in the gallery", () => {
    expect(mediaActions("video", true)).toEqual([
      "edit",
      "reference",
      "save",
      "open",
      "folder",
    ]);
    expect(mediaActions("audio", true)).toEqual([
      "edit",
      "reference",
      "save",
      "open",
      "folder",
    ]);
    expect(mediaActions("video", false)).toEqual([
      "edit",
      "reference",
      "save",
      "download",
    ]);
  });
  it("offers nothing for what is not a media", () => {
    expect(mediaActions("html", true)).toEqual([]);
    expect(mediaActions("pdf", false)).toEqual([]);
  });
});
