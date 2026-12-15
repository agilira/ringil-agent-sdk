import { describe, expect, it, vi } from "vitest";
import { placed } from "../src/Tips";

const rect = (top: number, left: number, w = 28, h = 28) =>
  ({
    top,
    left,
    width: w,
    height: h,
    bottom: top + h,
    right: left + w,
  }) as DOMRect;

describe("placed", () => {
  vi.stubGlobal("window", { innerHeight: 800, innerWidth: 1200 });
  it("goes under the control, centred on it", () => {
    expect(placed(rect(10, 100), 60, 26)).toEqual({ left: 84, top: 44 });
  });
  it("goes above it where there is no room under", () => {
    expect(placed(rect(760, 100), 60, 26)).toEqual({ left: 84, top: 728 });
  });
  it("goes above when asked, under where there is no room above", () => {
    expect(placed(rect(400, 100), 60, 44, "above")).toEqual({
      left: 84,
      top: 350,
    });
    expect(placed(rect(20, 100), 60, 44, "above")).toEqual({
      left: 84,
      top: 54,
    });
  });
  it("goes at the right, centred on its height; under where it does not fit", () => {
    expect(placed(rect(300, 10, 200, 32), 150, 26, "right")).toEqual({
      left: 218,
      top: 303,
    });
    expect(placed(rect(300, 1000, 150, 32), 150, 26, "right")).toEqual({
      left: 1000,
      top: 338,
    });
  });
  it("stays in the window", () => {
    expect(placed(rect(10, 1180, 16), 100, 26).left).toBe(1092);
    expect(placed(rect(10, 0, 16), 100, 26).left).toBe(8);
  });
});
