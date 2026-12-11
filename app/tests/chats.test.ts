import { describe, expect, it } from "vitest";
import { numbers } from "../src/ui";
import { parseRoute, routePath } from "../src/state";

describe("every chat's page", () => {
  it("has its address", () => {
    expect(routePath({ screen: "chats" })).toBe("/chats");
    expect(parseRoute("/chats", [])).toEqual({ screen: "chats" });
  });
  it("numbers its pages, with gaps past seven", () => {
    expect(numbers(1, 3)).toEqual([1, 2, 3]);
    expect(numbers(1, 12)).toEqual([1, 2, 3, 4, 5, 0, 12]);
    expect(numbers(6, 12)).toEqual([1, 0, 5, 6, 7, 0, 12]);
    expect(numbers(12, 12)).toEqual([1, 0, 8, 9, 10, 11, 12]);
  });
});
