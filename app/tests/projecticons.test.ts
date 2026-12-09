import { describe, expect, it } from "vitest";
import { projectIconNames, projectIcons } from "../src/projectIcons";
import { found } from "../src/IconSearch";

describe("project icons", () => {
  it("fill the picker's rows of 9", () => {
    expect(projectIconNames.length % 9).toBe(0);
  });
  it("have the social networks in a row of their own", () => {
    const at = projectIconNames.indexOf("instagram");
    expect(at % 9).toBe(0);
    expect(projectIconNames.slice(at, at + 9)).toEqual([
      "instagram",
      "tiktok",
      "youtube",
      "facebook",
      "x-twitter",
      "linkedin",
      "whatsapp",
      "pinterest",
      "threads",
    ]);
    for (const n of projectIconNames)
      expect(projectIcons[n].length).toBeGreaterThan(0);
  });
});

describe("icon search", () => {
  it("shows every icon with no query", () => {
    expect(found("  ", [])).toEqual(projectIconNames);
  });
  it("puts the names first, then what the meaning found, once", () => {
    expect(found("Insta", ["instagram", "camera", "nope"])).toEqual([
      "instagram",
      "camera",
    ]);
  });
});
