import { describe, expect, it } from "vitest";
import { fitGroups } from "../src/docbar";

// 16/12, Antonio: the bar as Google Docs'; what does not fit goes into
// its ⋯, from the last group, never cut at the edge.
describe("the document's bar: what fits", () => {
  const groups = [60, 120, 100, 150, 200];

  it("keeps every group when there is room", () => {
    expect(fitGroups(groups, 1000, 10, 3)).toBe(5);
  });

  it("counts the gaps between the groups", () => {
    // 630 + 4 gaps of 10 = 670
    expect(fitGroups(groups, 670, 10, 3)).toBe(5);
    expect(fitGroups(groups, 669, 10, 3)).toBe(4);
  });

  it("lets the last groups go first", () => {
    expect(fitGroups(groups, 460, 10, 3)).toBe(4);
    expect(fitGroups(groups, 459, 10, 3)).toBe(3);
  });

  it("never goes under the least, however narrow", () => {
    expect(fitGroups(groups, 100, 10, 3)).toBe(3);
    expect(fitGroups(groups, 0, 10, 3)).toBe(3);
  });

  it("with fewer groups than the least, keeps them all", () => {
    expect(fitGroups([50, 50], 10, 10, 3)).toBe(2);
  });
});
