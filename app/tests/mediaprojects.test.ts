import { describe, expect, it } from "vitest";
import { choosable, toggled } from "../src/ConversationMenu";
import { coverClass } from "../src/cover";
import { dateOf, lastSeen } from "../src/opened";
import type { Project } from "../src/types";

const p = (id: string, archived = false) =>
  ({ id, name: id, archived }) as Project;

// 12/12: a media in as many projects as wanted; 14/12: chosen in the
// chats' menu, a click at a time
describe("a media's projects", () => {
  it("offers those not archived, and an archived one it is in", () => {
    const all = [p("a"), p("b", true), p("c", true)];
    expect(choosable(all, ["b"]).map((x) => x.id)).toEqual(["a", "b"]);
  });
  it("offers a chat none archived", () => {
    expect(choosable([p("a"), p("b", true)]).map((x) => x.id)).toEqual(["a"]);
  });
  it("links a project it is not in, last", () => {
    expect(toggled(["a"], "b")).toEqual(["a", "b"]);
  });
  it("unlinks one it is in, the others kept", () => {
    expect(toggled(["a", "b", "c"], "b")).toEqual(["a", "c"]);
  });
  it("keeps the links to projects it does not show (archived)", () => {
    expect(toggled(["old"], "a")).toEqual(["old", "a"]);
    expect(toggled(["old", "a"], "a")).toEqual(["old"]);
  });
});

describe("coverClass", () => {
  it("is the colour given, else the id's own", () => {
    expect(coverClass("x", "red")).toBe("mc-red");
    expect(coverClass("x")).toMatch(/^kind-/);
  });
});

// 12/12: the last opened first; never opened, its change (made at least)
describe("the last opened", () => {
  const f = { created: "2026-12-01", updated: "2026-12-05" };
  it("is the later of opened and changed", () => {
    expect(lastSeen(f)).toBe("2026-12-05");
    expect(lastSeen({ ...f, opened: "2026-12-09" })).toBe("2026-12-09");
    expect(lastSeen({ ...f, opened: "2026-12-02" })).toBe("2026-12-05");
    // as dates: the server trims a time's zeros ("…:00Z" after "…:00.1Z")
    const g = { updated: "2026-12-05T10:00:00.1Z" };
    expect(lastSeen({ ...g, opened: "2026-12-05T10:00:00Z" })).toBe(g.updated);
  });
  it("is what a row says sorted by it", () => {
    expect(dateOf(f, "created")).toBe("2026-12-01");
    expect(dateOf(f, "changed")).toBe("2026-12-05");
  });
});
