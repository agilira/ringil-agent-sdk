import { describe, expect, it } from "vitest";
import { tagsOf } from "../src/MediaEdit";

// 12/12: a gallery's item's tags, written in one field
describe("tagsOf", () => {
  it("splits at commas, trims, drops the empty ones", () => {
    expect(tagsOf(" natale, panettone ,, blog ")).toEqual([
      "natale",
      "panettone",
      "blog",
    ]);
  });
  it("keeps one of the same, whatever its case", () => {
    expect(tagsOf("Natale, natale, NATALE, post")).toEqual(["Natale", "post"]);
  });
  it("is none for an empty field", () => {
    expect(tagsOf("  ")).toEqual([]);
  });
});
