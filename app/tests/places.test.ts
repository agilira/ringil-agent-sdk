import { describe, it, expect } from "vitest";
import { recentPlaces } from "../src/PlacePicker";

describe("recent places", () => {
  const places = [
    { id: "p1", name: "Shop" },
    { id: "w1", name: "repo", workspace: true },
    { id: "p2", name: "Blog" },
    { id: "p3", name: "Menu" },
  ];
  it("are the latest chats' places, newest first, once each, at most n", () => {
    const chats = [
      { project: "p1", updated: "2026-12-10T10:00:00Z" },
      { project: "w1", updated: "2026-12-14T10:00:00Z" },
      { updated: "2026-12-14T11:00:00Z" },
      { project: "w1", updated: "2026-12-13T10:00:00Z" },
      { project: "gone", updated: "2026-12-14T12:00:00Z" },
      { project: "p2", updated: "2026-12-12T10:00:00Z" },
      { project: "p3", updated: "2026-12-01T10:00:00Z" },
    ];
    expect(recentPlaces(chats, places, 3).map((p) => p.id)).toEqual([
      "w1",
      "p2",
      "p1",
    ]);
  });
  it("are none with no chat in a place", () => {
    expect(recentPlaces([{ updated: "x" }], places, 3)).toEqual([]);
  });
});
