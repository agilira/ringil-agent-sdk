import { describe, it, expect } from "vitest";
import { crumbs } from "../src/state";
const label = (k: string) => `[${k}]`;
const named = (screen: string, id: string) => `${screen}:${id}`;
const text = (screen: string, sub: string[]) =>
  crumbs(screen, sub, label, named)
    .map((c) => (c.to ? `${c.label}→${c.to.join("/") || "list"}` : c.label))
    .join(" › ");
describe("breadcrumb", () => {
  it("is empty in a screen's own list", () => {
    expect(crumbs("agents", [], label, named)).toEqual([]);
  });
  it("goes from the list to the item, the last being where one is", () => {
    expect(text("agents", ["sales"])).toBe("[agents]→list › agents:sales");
    expect(text("agents", ["~new"])).toBe("[agents]→list › [newAgent]");
    expect(text("workflows", ["~run", "r1"])).toBe(
      "[workflows]→list › [run] r1",
    );
  });
  it("in a project, its tab and its note", () => {
    expect(text("projects", ["p1"])).toBe("[projects]→list › projects:p1");
    expect(text("projects", ["p1", "timeline"])).toBe(
      "[projects]→list › projects:p1→p1 › [timeline]",
    );
    expect(text("projects", ["p1", "notes", "dir", "a.md"])).toBe(
      "[projects]→list › projects:p1→p1 › [notes]→p1/notes › dir/a.md",
    );
  });
  it("in artifacts, the artifact", () => {
    expect(text("artifacts", ["a1"])).toBe("[artifacts]→list › artifacts:a1");
  });
  it("in settings, the section's provider and its choice of one to add", () => {
    expect(text("providers", ["anthropic"])).toBe(
      "[providers]→list › providers:anthropic",
    );
    expect(text("providers", ["~new"])).toBe(
      "[providers]→list › [manageProviders]",
    );
    expect(text("webSearch", ["~new"])).toBe(
      "[webSearch]→list › [manageSearchProviders]",
    );
  });
});
