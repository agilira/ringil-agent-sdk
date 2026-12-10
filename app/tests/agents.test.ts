import { describe, it, expect } from "vitest";
import { agentID, agentTitle, ownAgents } from "../src/state";
describe("agent names", () => {
  it("makes the id from the title, without accents, never default or taken", () => {
    expect(agentID("Assistente Vendite", [])).toBe("assistente-vendite");
    expect(agentID("Più è già", [])).toBe("piu-e-gia");
    expect(agentID("Default", [])).toBe("default-2");
    expect(agentID("Scrittore", ["Scrittore", "scrittore-2"])).toBe(
      "scrittore-3",
    );
    expect(agentID("日本語", [])).toBe("agent");
    const long = agentID("x".repeat(200), []);
    expect(long.length).toBeLessThanOrEqual(64);
    for (const s of ["a b", "--x--", "ﬁle", "Ⅻ", "a".repeat(64) + " b"])
      expect(agentID(s, ["agent"])).toMatch(/^[a-z0-9-]{1,64}$/);
  });
  it("names the main agent Ringil, the others by their title, else id", () => {
    expect(agentTitle({ name: "default" })).toBe("Ringil");
    expect(agentTitle({ name: "default", title: "Vendite" })).toBe("Ringil");
    expect(agentTitle({ name: "writer", title: "Scrittore" })).toBe(
      "Scrittore",
    );
    expect(agentTitle({ name: "writer" })).toBe("writer");
  });
  it("lists the person's own agents, never Ringil", () => {
    const all = [
      { name: "default", main: true },
      { name: "writer" },
      { name: "default" },
    ];
    expect(ownAgents(all).map((p) => p.name)).toEqual(["writer"]);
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
