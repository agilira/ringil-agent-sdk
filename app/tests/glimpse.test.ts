import { describe, expect, it } from "vitest";
import { dark, pageColours } from "../src/Glimpse";

// 14/12: a page loading is drawn in its colours; one with none, white
// and dark
describe("a page's colours drawn", () => {
  it("are its own", () => {
    expect(pageColours({ paper: "#1f3d2b", ink: "#fff8e7" })).toEqual({
      paper: "#1f3d2b",
      ink: "#fff8e7",
    });
  });
  it("are white and dark when it says none", () => {
    expect(pageColours(undefined)).toEqual({
      paper: "#ffffff",
      ink: "#1f1f1f",
    });
  });
  it("have a light ink on a dark paper", () => {
    expect(dark("#0b1d3a")).toBe(true);
    expect(dark("#f5ebdd")).toBe(false);
    expect(pageColours({ paper: "#0b1d3a" }).ink).toBe("#f5f5f5");
  });
});
