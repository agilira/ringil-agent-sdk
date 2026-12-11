import { describe, expect, it } from "vitest";
import { when } from "../src/Chats";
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
  it("dates a chat: the time today, the year only when another", () => {
    const now = new Date(2026, 11, 5, 18, 0);
    expect(when(new Date(2026, 11, 5, 9, 30).toISOString(), "en", now)).toMatch(
      /9:30|09:30/,
    );
    expect(when(new Date(2026, 10, 2).toISOString(), "en", now)).toBe("Nov 2");
    expect(when(new Date(2025, 10, 2).toISOString(), "en", now)).toBe(
      "Nov 2, 2025",
    );
    expect(when("bad", "en", now)).toBe("");
  });
});
