import { describe, expect, it } from "vitest";
import { menuModels } from "../src/MediaMenus";

const models = [
  { ref: "google:nano", model: "nano", logo: "google" },
  { ref: "google:pro", model: "pro", logo: "google" },
];

describe("menuModels", () => {
  it("shows the first when the chat chose none", () => {
    const m = menuModels(models);
    expect(m.using.ref).toBe("google:nano");
    expect(m.gone).toBe(false);
    expect(m.offered).toEqual(models);
  });
  it("shows the chat's choice", () => {
    expect(menuModels(models, "google:pro").using.ref).toBe("google:pro");
  });
  it("shows a choice no longer offered as gone, never another model", () => {
    const m = menuModels(models, "openai:gpt-image");
    expect(m.gone).toBe(true);
    expect(m.using).toEqual({ ref: "openai:gpt-image", model: "gpt-image" });
    expect(m.offered.map((x) => x.ref)).toEqual([
      "openai:gpt-image",
      "google:nano",
      "google:pro",
    ]);
  });
});
