import { describe, expect, it } from "vitest";
import { modeAuto, modePlan, otherMode } from "../src/AgentPicker";
import { modeKeys } from "../src/AppMenu";

describe("Shift+Tab turns the chat's mode", () => {
  it("goes from Auto to Plan", () => {
    expect(otherMode(modeAuto)).toBe(modePlan);
  });
  it("goes from Plan back to Auto", () => {
    expect(otherMode(modePlan)).toBe(modeAuto);
  });
  it("takes an unknown mode as Auto, so it goes to Plan", () => {
    expect(otherMode("")).toBe(modePlan);
  });
  it("writes the shortcut in the platform's way", () => {
    expect(modeKeys(true)).toBe("⇧⇥");
    expect(modeKeys(false)).toBe("Shift+Tab");
  });
});
