import { describe, it, expect } from "vitest";
import { monthsShown } from "../src/SpendByMonth";

describe("spend by month", () => {
  it("shows the last twelve months, the empty ones as nothing", () => {
    const m = monthsShown(
      [
        { month: "2026-12", total: 3 },
        { month: "2025-01", total: 9 }, // older than a year: not shown
      ],
      "2026-12",
    );
    expect(m).toHaveLength(12);
    expect(m[0]).toEqual({ month: "2026-01", total: 0 });
    expect(m[11]).toEqual({ month: "2026-12", total: 3 });
  });
});
