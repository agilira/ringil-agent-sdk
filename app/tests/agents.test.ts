import { describe, it, expect } from "vitest";
import { agentTitle } from "../src/state";
describe("agent names", () => {
  it("names the main agent Ringil, the others by their title, else id", () => {
    expect(agentTitle({ name: "default" })).toBe("Ringil");
    expect(agentTitle({ name: "default", title: "Vendite" })).toBe("Ringil");
    expect(agentTitle({ name: "writer", title: "Scrittore" })).toBe(
      "Scrittore",
    );
    expect(agentTitle({ name: "writer" })).toBe("writer");
  });
});

describe("instructions' weight", () => {
  it("is about 4 characters a token, rounded up", async () => {
    const { tokensAbout } = await import("../src/InstructionsField");
    expect(tokensAbout("")).toBe(0);
    expect(tokensAbout("abcd")).toBe(1);
    expect(tokensAbout("abcde")).toBe(2);
    expect(tokensAbout("x".repeat(4000))).toBe(1000);
  });
});
