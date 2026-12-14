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
    expect(crumbs("automations", [], label, named)).toEqual([]);
  });
  it("goes from the list to the item, the last being where one is", () => {
    expect(text("automations", ["daily"])).toBe(
      "[automations]→list › automations:daily",
    );
    expect(text("automations", ["~new"])).toBe(
      "[automations]→list › [newAutomation]",
    );
    expect(text("workflows", ["~run", "r1"])).toBe(
      "[workflows]→list › [run] r1",
    );
  });
  it("in a project, the project", () => {
    expect(text("projects", ["p1"])).toBe("[projects]→list › projects:p1");
  });
  it("a project's media shown whole, after the project", () => {
    expect(text("projects", ["p1", "m1"])).toBe(
      "[projects]→list › projects:p1→p1 › projects:m1",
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
