import { describe, expect, it } from "vitest";
import { mediaActions } from "../src/MediaMenu";

// 11/12: a media's ⋯ holds all one does with it, in one place; what it
// offers depends on its kind and on where the app runs.
describe("mediaActions", () => {
  it("offers an image as a reference first, then keeps and opens it", () => {
    expect(mediaActions("image", true)).toEqual([
      "reference",
      "save",
      "open",
      "folder",
    ]);
  });
  it("brings an image down from a server, never opens it there", () => {
    expect(mediaActions("image", false)).toEqual([
      "reference",
      "save",
      "download",
    ]);
  });
  it("keeps any media in the gallery, a reference only an image", () => {
    expect(mediaActions("video", true)).toEqual(["save", "open", "folder"]);
    expect(mediaActions("audio", true)).toEqual(["save", "open", "folder"]);
    expect(mediaActions("video", false)).toEqual(["save", "download"]);
  });
  it("offers nothing for what is not a media", () => {
    expect(mediaActions("html", true)).toEqual([]);
    expect(mediaActions("pdf", false)).toEqual([]);
  });
});
